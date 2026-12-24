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
	"syscall"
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
		{"responses", 1, 2, 1, 200},
		{"native-turn", 1, 2, 1, 200},
		{"native-lost-reply", 0, 1, 1, 0},
		{"responses-lost-reply", 0, 1, 1, 0},
		{"other-response-route", 1, 1, 0, 0},
		{"discovery", 1, 2, 1, 200},
		{"two-drops", 2, 3, 1, 200},
		{"all-closed", 4, 4, 0, 0},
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
			case "native-turn", "native-lost-reply":
				route = "/agent/turn"
			case "responses", "responses-lost-reply":
				route = "/v1/responses"
			case "other-response-route":
				route = "/v1/responses/cancel"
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
				if tc.name == "native-lost-reply" || tc.name == "lost-reply" || tc.name == "responses-lost-reply" {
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
			want := map[string]error{"untrusted": ErrUntrusted, "cancelled": context.Canceled, "member-changed": ErrNetworkChanged, "all-closed": io.EOF}[tc.name]
			if want != nil && !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}

type modelResetTransport struct {
	calls    int
	acquired bool
}

func (tr *modelResetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.calls++
	req.Body.Close()
	if trace := httptrace.ContextClientTrace(req.Context()); trace != nil {
		if tr.acquired {
			trace.GotConn(httptrace.GotConnInfo{})
		} else {
			trace.TLSHandshakeDone(tls.ConnectionState{}, &net.OpError{Op: "read", Err: syscall.ECONNRESET})
		}
	}
	return nil, &net.OpError{Op: "read", Err: syscall.ECONNRESET}
}

func TestModelResetBeforeHTTPOnly(t *testing.T) {
	for _, tc := range []struct {
		name               string
		acquired, noReplay bool
		attempts           int
	}{
		{"handshake", false, false, 4},
		{"after-acquisition", true, false, 1},
		{"single-use-body", false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &modelResetTransport{acquired: tc.acquired}
			svc := &Service{member: &Connection{}}
			req, err := http.NewRequest(http.MethodPost, "https://model.invalid/v1/chat/completions", strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.noReplay {
				req.GetBody = nil
			}
			_, err = svc.sendModelRequest(&http.Client{Transport: tr}, *svc.member, req)
			if !errors.Is(err, syscall.ECONNRESET) || tr.calls != tc.attempts {
				t.Fatalf("attempts %d, error %v", tr.calls, err)
			}
		})
	}
}

// A caller has already executed its project tool when the agent sends the
// final JSON. Losing the TLS greeting must not strand that caller. Losing an
// acknowledgement after HTTP delivery must not replay the response.
func TestAgentReplyHandshake(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		drops, attempts, deliveries int32
	}{
		{"before-send", 1, 2, 1},
		{"two-drops", 2, 3, 1},
		{"all-closed", 4, 4, 0},
		{"lost-ack", 0, 1, 1},
		{"stream", 1, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const reply = `{"final":"read completed"}`
			var deliveries atomic.Int32
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				deliveries.Add(1)
				raw, err := io.ReadAll(r.Body)
				if err != nil || string(raw) != reply || r.URL.Path != modelHostStreamPref+"turn" || r.Header.Get("X-Model-Status") != "200" || r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected reply")
				}
				if tc.name == "lost-ack" {
					c, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					c.Close()
				}
			}))
			l := &dropModelGreetings{Listener: srv.Listener, drops: tc.drops}
			srv.Listener = l
			srv.StartTLS()
			defer srv.Close()
			digest := sha256.Sum256(srv.Certificate().Raw)
			svc := &Service{member: &Connection{Address: srv.Listener.Addr().String(), DeviceKey: "fixture", DeviceID: "a", BrokerID: "b", Fingerprint: hex.EncodeToString(digest[:])}}
			n, _ := svc.Network()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var body io.Reader = strings.NewReader(reply)
			if tc.name == "stream" {
				body = io.LimitReader(body, 1024)
			}
			err := svc.StreamModelProxyReply(ctx, n, "turn", 200, "application/json", body)
			if (err == nil) != (tc.name == "before-send" || tc.name == "two-drops") || l.attempts.Load() != tc.attempts || deliveries.Load() != tc.deliveries {
				t.Fatalf("connections %d, deliveries %d, error %v", l.attempts.Load(), deliveries.Load(), err)
			}
		})
	}
}
