package supervisor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

type testStreamInput struct {
	bytes.Buffer
	deadlineErr    error
	writes, closes int
	short          bool
}

func (p *testStreamInput) SetWriteDeadline(time.Time) error { return p.deadlineErr }
func (p *testStreamInput) Close() error                     { p.closes++; return nil }
func (p *testStreamInput) Write(b []byte) (int, error) {
	p.writes++
	if p.short {
		b = b[:1]
	}
	return p.Buffer.Write(b)
}

func TestStreamFrameSingleWrite(t *testing.T) {
	frame := []byte("one\n")
	for _, tc := range []struct {
		name          string
		deadlineErr   error
		short, cancel bool
		want          error
		written       string
	}{
		{"native", nil, false, false, nil, "one\n"},
		{"no-deadline", os.ErrNoDeadline, false, false, nil, "one\n"},
		{"short", os.ErrNoDeadline, true, false, io.ErrShortWrite, "o"},
		{"closed", os.ErrClosed, false, false, os.ErrClosed, ""},
		{"cancelled", os.ErrNoDeadline, false, true, context.Canceled, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				cancel()
			}
			dst := &testStreamInput{deadlineErr: tc.deadlineErr, short: tc.short}
			err := writeStreamFrame(ctx, dst, frame, time.Second)
			if !errors.Is(err, tc.want) || dst.String() != tc.written || dst.writes > 1 || dst.closes != 0 {
				t.Fatalf("error=%v, writes=%d, closes=%d, bytes=%q", err, dst.writes, dst.closes, dst.String())
			}
		})
	}
}

type unsupportedDeadline struct{ *os.File }

func (unsupportedDeadline) SetWriteDeadline(time.Time) error { return os.ErrNoDeadline }

func TestStreamFrameBlockedPipe(t *testing.T) {
	for _, mode := range []string{"native", "timeout", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			defer w.Close()
			var dst streamInput = w
			if mode != "native" {
				dst = unsupportedDeadline{w}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			timeout := 250 * time.Millisecond
			if mode == "cancel" {
				timeout = 10 * time.Second
			}
			done := make(chan error, 1)
			go func() { done <- writeStreamFrame(ctx, dst, bytes.Repeat([]byte("x"), 8<<20), timeout) }()
			if mode == "cancel" {
				// One byte proves the single write has started and its tail is pending.
				go func() {
					var first [1]byte
					if _, err := io.ReadFull(r, first[:]); err == nil {
						cancel()
					}
				}()
			}
			select {
			case err := <-done:
				if mode == "cancel" {
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("cancel: %v", err)
					}
				} else if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, os.ErrDeadlineExceeded) {
					t.Fatalf("deadline: %v", err)
				}
			case <-time.After(3 * time.Second):
				r.Close()
				t.Fatal("blocked write outlived the dispatch deadline")
			}
		})
	}
}
