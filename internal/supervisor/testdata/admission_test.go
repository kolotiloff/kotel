package supervisor

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

type probeSource533 struct {
	net.Conn
	source net.IP
}

func (c probeSource533) RemoteAddr() net.Addr { return &net.TCPAddr{IP: c.source, Port: 45678} }

type probeListener533 struct {
	net.Listener
	source net.IP
}

func (l probeListener533) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return probeSource533{c, l.source}, nil
}

func TestAdmission533(t *testing.T) {
	for _, public := range []bool{false, true} {
		name, ip := "private", "192.168.42.10"
		if public {
			name, ip = "public", "203.0.113.8"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			origin, _ := netComputer(t, ctx, "origin")
			b, err := broker.Open(t.TempDir())
			check(err)
			defer b.Close()
			h := b.Handler()
			var deliveries, inboxes atomic.Int32
			endpoint := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/v1/models/proxy/") {
					data, err := io.ReadAll(r.Body)
					if err != nil || (r.Method == "GET" && len(data) != 0) || (r.Method == "POST" && string(data) != "{}") {
						t.Error("bad body")
					}
					deliveries.Add(1)
					w.WriteHeader(200)
					return
				}
				if r.URL.Path == "/v1/inbox" {
					inboxes.Add(1)
				}
				h.ServeHTTP(w, r)
			}))
			endpoint.Config.ErrorLog = log.New(io.Discard, "", 0)
			ln, limit, open := broker.TestAdmission533(probeListener533{endpoint.Listener, net.ParseIP(ip)}, public)
			endpoint.Listener = ln
			endpoint.StartTLS()
			defer endpoint.Close()
			await := func(n int) {
				t.Helper()
				for open() != n {
					select {
					case <-ctx.Done():
						t.Fatalf("open=%d want=%d", open(), n)
					case <-time.After(time.Millisecond):
					}
				}
			}
			check(origin.server.Connect(ctx, timingInvitation(t, b, endpoint), "Origin"))
			n, ok := origin.server.Network()
			if !ok {
				t.Fatal("no membership")
			}
			await(0)
			hold := func() net.Conn {
				c, e := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
				check(e)
				return c
			}
			for i := 1; i < limit; i++ {
				defer hold().Close()
			}
			await(limit - 1)
			var last net.Conn
			probe := func(mode, method string, want int, failures int32) {
				t.Helper()
				var failed, acquired, writes, connected atomic.Int32
				baseline := deliveries.Load()
				trace := &httptrace.ClientTrace{
					ConnectDone: func(_, _ string, e error) {
						if e == nil {
							connected.Add(1)
						}
					},
					TLSHandshakeDone: func(_ tls.ConnectionState, e error) {
						if e != nil && failed.Add(1) == 1 && mode == "release" {
							last.Close()
						}
					},
					GotConn:      func(httptrace.GotConnInfo) { acquired.Add(1) },
					WroteRequest: func(httptrace.WroteRequestInfo) { writes.Add(1) },
				}
				route := "/v1/models"
				var body []byte
				if method == "POST" {
					route = "/v1/responses"
					body = []byte("{}")
				}
				res, e := origin.server.DoModelProxy(httptrace.WithClientTrace(ctx, trace), n, b.HostPeerID(), "fixture", method, route, body)
				rec := httptest.NewRecorder()
				writeModelProxyResponse(rec, res, e)
				src := rec.Header().Get(localagent.ModelGatewayHeader)
				reason := rec.Header().Get(localagent.ModelGatewayReasonHeader)
				actual := deliveries.Load() - baseline
				t.Logf("mode=%s %s %s tcp=%d tlsFailures=%d acquired=%d writes=%d deliveries=%d status=%d source=%s reason=%s", mode, method, route, connected.Load(), failed.Load(), acquired.Load(), writes.Load(), actual, rec.Code, src, reason)
				expected := int32(1)
				if want == 502 {
					expected = 0
					if src != "transport" || reason != "interrupted" {
						t.Error("gateway classification")
					}
				}
				if rec.Code != want || actual != expected || writes.Load() != expected || acquired.Load() != expected || failed.Load() != failures || connected.Load() != expected+failures {
					t.Error("unexpected admission")
				}
			}
			probe("spare", "GET", 200, 0)
			await(limit - 1)
			last = hold()
			defer last.Close()
			await(limit)
			probe("saturated", "GET", 502, 2)
			probe("saturated", "POST", 502, 2)
			prev := inboxes.Load()
			_, err = origin.server.Inbox(ctx, n, 0)
			if err == nil || inboxes.Load() != prev {
				t.Fatal("inbox reached full listener")
			}
			probe("release", "GET", 200, 1)
			await(limit - 1)
			_, err = origin.server.Inbox(ctx, n, 0)
			check(err)
			if inboxes.Load() != prev+1 {
				t.Fatal("fresh inbox missing")
			}
			t.Logf("limit=%d inbox delivered at limit=0 after release=1", limit)
		})
	}
}
