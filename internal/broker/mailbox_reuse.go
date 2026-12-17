package broker

import (
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"
)

const mailReuseHeader = "X-Kotel-Mail-Reuse"

// Share the current membership's pinned connection without imposing a
// response deadline on inference streams. The caller holds s.mu.
func (s *Service) mailClientLocked() *http.Client {
	return &http.Client{
		Transport:     mailTransport{s.modelClientLocked().Transport, 8 * time.Second},
		Timeout:       15 * time.Second,
		CheckRedirect: noRedirects,
	}
}

type mailTransport struct {
	http.RoundTripper
	headerTimeout time.Duration
}

func (m mailTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(r.Context())
	var start sync.Once
	var timer *time.Timer
	// Match the ordinary pinned client's header deadline. Upload time and
	// reading the receipt are covered by the overall client timeout.
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		if info.Err == nil {
			start.Do(func() {
				timer = time.AfterFunc(m.headerTimeout, func() { cancel(context.DeadlineExceeded) })
			})
		}
	}})
	req := r.Clone(ctx)
	req.Header.Set(mailReuseHeader, "1")
	resp, err := m.RoundTripper.RoundTrip(req)
	// Trace hooks may run after RoundTrip returns. Retire any late hook.
	start.Do(func() {})
	if timer != nil {
		timer.Stop()
	}
	if err != nil {
		cancel(nil)
		return nil, err
	}
	resp.Body = &mailReceiptBody{resp.Body, cancel}
	return resp, nil
}

type mailReceiptBody struct {
	io.ReadCloser
	cancel context.CancelCauseFunc
}

func (b *mailReceiptBody) Close() error {
	defer b.cancel(nil)
	return b.ReadCloser.Close()
}
