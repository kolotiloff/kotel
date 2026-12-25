package broker

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestServerTransferResponseDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, phase, reason string
	}{
		{"stall", "ожидание ответа", "не ответил вовремя"},
		{"early-hints", "ожидание ответа", "не ответил вовремя"},
		{"truncated", "получение ответа", "соединение прервалось"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			release := make(chan struct{})
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				if tc.name == "early-hints" {
					w.WriteHeader(http.StatusEarlyHints)
				}
				if tc.name == "stall" || tc.name == "early-hints" {
					// Returning on request cancellation can race the client deadline
					// with an implicit empty 200. Withhold the final response until
					// the client has observed its timeout, then abort the handler.
					<-release
					panic(http.ErrAbortHandler)
				}
				w.Header().Set("Content-Length", "100")
				_, _ = io.WriteString(w, "{")
			}))
			defer srv.Close()
			defer close(release)
			c := Connection{
				Address:     strings.TrimPrefix(srv.URL, "https://"),
				Fingerprint: fmt.Sprintf("%x", sha256.Sum256(srv.Certificate().Raw)),
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			_, err := callTransfer(ctx, c, transferRequest{Action: "snapshot", TransferID: "test"})
			if err == nil || !strings.Contains(err.Error(), tc.phase) ||
				!strings.Contains(err.Error(), " мс") || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("missing phase, elapsed time or reason: %v", err)
			}
			if calls.Load() != 1 {
				t.Fatalf("expected one attempt, got %d", calls.Load())
			}
		})
	}
}

func TestServerTransferLostFailureReport(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	handler := b.Handler()
	var calls atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == networkTransferPath {
			// Lose both the snapshot and the subsequent failure report.
			calls.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			panic(http.ErrAbortHandler)
		}
		handler.ServeHTTP(w, r)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{b.cert}, MinVersion: tls.VersionTLS13}
	srv.StartTLS()
	defer srv.Close()
	inv, err := b.Invite(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	target := NewService(t.Context(), t.TempDir())
	defer target.Close()
	target.settings.Port = freeTCPPort(t)
	target.SetPresence(func() (Presence, error) { return Presence{Name: "Target"}, nil })
	if err := target.Connect(t.Context(), inv.Code, "Target"); err != nil {
		t.Fatal(err)
	}
	tr, err := b.StartServerTransfer(target.Status().Member.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		target.ReportPresence(t.Context())
		st := target.Status()
		if st.Host.Running || !st.Member.Connected || st.Transfer == nil || st.Transfer.ID != tr.ID ||
			st.Transfer.State != transferStateUncertain || !strings.Contains(st.Transfer.Error, "до начала ответа") ||
			!strings.Contains(st.Transfer.Error, "Не удалось сообщить") || calls.Load() != 2 {
			t.Fatalf("lost local diagnosis or repeated transfer: %+v, requests %d", st.Transfer, calls.Load())
		}
	}
	if err := b.CancelServerTransfer(); err != nil {
		t.Fatal(err)
	}
	target.ReportPresence(t.Context())
	if tr := target.Status().Transfer; tr == nil || tr.State != transferStateCancelled {
		t.Fatalf("source cancellation did not resolve uncertainty: %+v", tr)
	}
}
