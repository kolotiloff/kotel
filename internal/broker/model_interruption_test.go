package broker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// A host can stop sending bytes while still connected. The caller has
// already gone away and no longer needs the upload or its queue slot.
func TestModelReplyStopsIdleUploadWhenCallerLeaves(t *testing.T) {
	hub := newModelProxyHub()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	pending, ok := hub.enqueue("host", ModelProxyJob{RequestID: "r", EndpointID: "e"}, ctx)
	if !ok {
		t.Fatal("enqueue")
	}
	if job, ok := hub.dequeue(ctx, "host"); !ok || job != pending {
		t.Fatal("dispatch")
	}
	returned := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(returned)
		hub.serveReply(w, r, "host", "r")
	}))
	defer server.Close()
	reader, writer := io.Pipe()
	defer writer.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, reader)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		resp, err := server.Client().Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}()
	go func() { _, _ = io.WriteString(writer, "x") }()
	select {
	case p := <-pending.streamReady:
		var b [1]byte
		if _, err := io.ReadFull(p.reader, b[:]); err != nil || b[0] != 'x' {
			t.Errorf("first byte %q: %v", b, err)
		}
		p.reader.Close()
		close(p.done)
	case <-ctx.Done():
		t.Fatal("no reply")
	}
	select {
	case <-returned:
		if depth := hub.QueueDepth("host", "e"); depth != 0 {
			t.Fatalf("depth %d", depth)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upload still waiting on host after caller left")
	}
}

func TestModelResponsePreservesReadFailure(t *testing.T) {
	hub := newModelProxyHub()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.serveRequest(w, r, "host", ModelProxyJob{RequestID: "r", EndpointID: "e"})
	}))
	defer server.Close()
	upload := make(chan int, 1)
	go func() {
		if _, ok := hub.waitForJob(ctx, "host"); !ok {
			return
		}
		body := io.MultiReader(strings.NewReader("prefix"), iotest.ErrReader(io.ErrUnexpectedEOF))
		request := httptest.NewRequest(http.MethodPost, "/", body)
		reply := httptest.NewRecorder()
		hub.serveReply(reply, request, "host", "r")
		upload <- reply.Code
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if string(data) != "prefix" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated stream returned %q, %v", data, err)
	}
	select {
	case status := <-upload:
		if status != http.StatusBadRequest {
			t.Errorf("broken host upload returned %d", status)
		}
	case <-ctx.Done():
		t.Fatal("host upload still blocked")
	}
}

func TestModelLocalReplyReturnsSourceFailure(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	host := &Service{broker: b}
	n, _ := host.Network()
	c := ctx(t)
	sent := make(chan error, 1)
	go func() {
		job, ok, err := host.PollModelProxyJob(c, n)
		if err != nil || !ok {
			sent <- errors.New("missing request")
			return
		}
		body := io.MultiReader(strings.NewReader("prefix"), iotest.ErrReader(io.ErrUnexpectedEOF))
		sent <- host.StreamModelProxyReply(c, n, job.RequestID, 200, "text/plain", body)
	}()
	resp, err := host.DoModelProxy(c, n, n.Self, "endpoint", http.MethodPost, "/v1/chat/completions", []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(data) != "prefix" || !errors.Is(readErr, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated stream returned %q, %v", data, readErr)
	}
	if err := <-sent; !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("copy returned %v", err)
	}
}
