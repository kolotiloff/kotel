package broker

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Close after the TLS greeting, before accepting any HTTP request.
type dropModelGreetings struct {
	net.Listener
	drops    int32
	attempts atomic.Int32
}

func (l *dropModelGreetings) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if l.attempts.Add(1) > l.drops {
			return c, nil
		}
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		// Finish the write side and drain the greeting. Closing with
		// unread data would send a TCP reset instead of the tested EOF.
		_, _ = io.CopyN(io.Discard, c, 5)
		_ = c.(*net.TCPConn).CloseWrite()
		_, _ = io.Copy(io.Discard, c)
		c.Close()
	}
}

func TestModelHandshakeClosure(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		drops, attempts, deliveries int32
		status                      int
	}{
		{"normal", 0, 1, 1, 200},
		{"before-send", 1, 2, 1, 200},
		{"discovery", 1, 2, 1, 200},
		{"both-closed", 2, 2, 0, 0},
		{"lost-reply", 0, 1, 1, 0},
		{"rejected", 0, 1, 1, 403},
		{"gateway", 0, 1, 1, 502},
		{"untrusted", 0, 1, 0, 0},
		{"cancelled", 1, 1, 0, 0},
		{"member-changed", 1, 1, 0, 0},
		{"unrelated", 1, 1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			method, route, body := http.MethodPost, "/v1/chat/completions", "{}"
			switch tc.name {
			case "discovery":
				method, route, body = http.MethodGet, "/models", ""
			case "unrelated":
				route = "/capabilities"
			}
			var deliveries atomic.Int32
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				deliveries.Add(1)
				b, e := io.ReadAll(r.Body)
				if e != nil || string(b) != body || r.Method != method || r.URL.Path != modelProxyPrefix+"p/e"+route || r.Header.Get("Authorization") != "Bearer fixture" {
					t.Error("unexpected model request")
				}
				if tc.name == "lost-reply" {
					c, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					c.Close()
					return
				}
				if tc.status == 0 {
					t.Error("unexpected HTTP delivery")
					return
				}
				w.WriteHeader(tc.status)
			}))
			l := &dropModelGreetings{Listener: srv.Listener, drops: tc.drops}
			srv.Listener = l
			srv.StartTLS()
			defer srv.Close()
			digest := sha256.Sum256(srv.Certificate().Raw)
			fp := hex.EncodeToString(digest[:])
			if tc.name == "untrusted" {
				fp = strings.Repeat("0", 64)
			}
			svc := &Service{member: &Connection{Address: srv.Listener.Addr().String(), DeviceKey: "fixture", DeviceID: "a", BrokerID: "b", Fingerprint: fp}}
			n, _ := svc.Network()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{TLSHandshakeDone: func(tls.ConnectionState, error) {
				if tc.name == "cancelled" {
					cancel()
				}
				if tc.name == "member-changed" {
					svc.mu.Lock()
					svc.member.DeviceKey = "other"
					svc.mu.Unlock()
				}
			}})
			resp, err := svc.DoModelProxy(ctx, n, "p", "e", method, route, []byte(body))
			status := 0
			if resp != nil {
				status = resp.StatusCode
				resp.Body.Close()
			}
			if l.attempts.Load() != tc.attempts || deliveries.Load() != tc.deliveries || status != tc.status || (err == nil) != (tc.status != 0) {
				t.Fatalf("connections %d, deliveries %d, status %d, error %v", l.attempts.Load(), deliveries.Load(), status, err)
			}
			want := map[string]error{"untrusted": ErrUntrusted, "cancelled": context.Canceled, "member-changed": ErrNetworkChanged, "both-closed": io.EOF}[tc.name]
			if want != nil && !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}
