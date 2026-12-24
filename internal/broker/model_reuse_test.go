package broker

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
)

func modelTurn(t *testing.T, host, caller *Service, route string, reused, closing bool) {
	t.Helper()
	hn, _ := host.Network()
	n, _ := caller.Network()
	var got, reuse atomic.Bool
	c := httptrace.WithClientTrace(ctx(t), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { got.Store(true); reuse.Store(info.Reused) }})
	done := make(chan error, 1)
	go func() {
		job, ok, err := host.PollModelProxyJob(c, hn)
		if err != nil || !ok || job.FromPeer != n.Self || job.Subpath != route || string(job.Body) != "1" {
			done <- fmt.Errorf("unexpected job on %s: ok=%v err=%v", route, ok, err)
			return
		}
		done <- host.StreamModelProxyReply(c, hn, job.RequestID, 200, "text/event-stream", strings.NewReader("data: [DONE]\n\n"))
	}()
	resp, err := caller.DoModelProxy(c, n, hn.Self, "ep", http.MethodPost, route, []byte("1"))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || string(body) != "data: [DONE]\n\n" {
		t.Fatalf("%s stream: status=%d err=%v", route, resp.StatusCode, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !got.Load() || reuse.Load() != reused || resp.Close != closing {
		t.Fatalf("%s reused=%t close=%t, want reused=%t close=%t", route, reuse.Load(), resp.Close, reused, closing)
	}
}

func TestModelConnectionScope(t *testing.T) {
	host, a, b := joined(t)
	modelTurn(t, host, a, "/v1/chat/completions", false, false)
	modelTurn(t, host, a, "/v1/responses", true, false)
	// A second caller behind the same address can still run, but cannot
	// retain another connection. Unrelated operations remain single-use.
	modelTurn(t, host, b, "/v1/responses", false, true)
	modelTurn(t, host, a, "/other", false, true)
	modelTurn(t, host, a, "/chat/completions", true, false)
	modelTurn(t, host, a, "/agent/turn", true, false)
}

func TestModelConnectionRechecksAuthorization(t *testing.T) {
	host, a, _ := joined(t)
	n, _ := a.Network()
	hn, _ := host.Network()
	modelTurn(t, host, a, "/v1/responses", false, false)
	if err := host.broker.Revoke(n.Self); err != nil {
		t.Fatal(err)
	}
	var reused atomic.Bool
	c := httptrace.WithClientTrace(ctx(t), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused.Store(info.Reused) }})
	resp, err := a.DoModelProxy(c, n, hn.Self, "ep", http.MethodPost, "/v1/responses", []byte("1"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !reused.Load() || resp.StatusCode != http.StatusUnauthorized || !resp.Close || host.broker.modelProxy.QueueDepth(hn.Self, "ep") != 0 {
		t.Fatalf("revoked on reused=%t status=%d closed=%t", reused.Load(), resp.StatusCode, resp.Close)
	}
}

func TestModelConnectionCompatibilityAndLoss(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			var seen atomic.Int32
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				i := seen.Add(1)
				body, e := io.ReadAll(r.Body)
				if e != nil || string(body) != fmt.Sprint(i) || r.Header.Get(modelReuseHeader) != "1" || r.Header.Get("Authorization") != "Bearer fixture" {
					t.Error("unexpected delivery")
					return
				}
				if !legacy && i == 2 {
					// The server received the full second POST on the reused connection.
					// Losing its reply must not lead to a third request.
					c, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					c.Close()
					return
				}
				w.WriteHeader(http.StatusOK)
			}))
			srv.Config.SetKeepAlivesEnabled(!legacy)
			srv.StartTLS()
			defer srv.Close()
			pin := sha256.Sum256(srv.Certificate().Raw)
			caller := &Service{member: &Connection{Address: srv.Listener.Addr().String(), Fingerprint: hex.EncodeToString(pin[:]), BrokerID: "b", DeviceID: "a", DeviceKey: "fixture"}}
			defer caller.Close()
			n, _ := caller.Network()
			for i := 1; i <= 2; i++ {
				var reused atomic.Bool
				c := httptrace.WithClientTrace(ctx(t), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused.Store(info.Reused) }})
				resp, err := caller.DoModelProxy(c, n, "host", "ep", http.MethodPost, "/v1/responses", []byte(fmt.Sprint(i)))
				loss := !legacy && i == 2
				if resp != nil {
					resp.Body.Close()
				}
				if reused.Load() != loss || loss != (err != nil) || seen.Load() != int32(i) {
					t.Fatalf("turn %d, reused=%t err=%v deliveries=%d", i, reused.Load(), err, seen.Load())
				}
			}
		})
	}
}

func TestModelConnectionLimitAndRelease(t *testing.T) {
	slots := modelConnections{held: make(map[string]net.Conn)}
	for i := 0; i < maxRetainedModelConnections; i++ {
		c := fakeFrom("192.168.1.1")
		source := fmt.Sprint(i)
		if !slots.retain(c, source) || !slots.retain(c, source) || slots.retain(fakeFrom("192.168.1.1"), source) {
			t.Fatal("per-source limit")
		}
	}
	extra := fakeFrom("192.168.1.2")
	if slots.retain(extra, "extra") {
		t.Fatal("exceeded total limit")
	}
	slots.release(slots.held["0"], http.StateClosed)
	if !slots.retain(extra, "extra") {
		t.Fatal("slot leaked")
	}
}

func TestModelConnectionChangeClearsTransport(t *testing.T) {
	host, a, _ := joined(t)
	modelTurn(t, host, a, "/v1/responses", false, false)
	if err := a.Disconnect(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if a.modelClient != nil {
		t.Fatal("idle model client survived disconnect")
	}
}

func TestModelConnectionRequiresOptIn(t *testing.T) {
	host, a, _ := joined(t)
	hn, _ := host.Network()
	c := ctx(t)
	member := *a.member
	// A client capable of HTTP keep-alive but unaware of the model header.
	client := pinnedStreamClient(member.Fingerprint)
	client.Transport.(*http.Transport).DisableKeepAlives = false
	defer client.CloseIdleConnections()
	done := make(chan error, 1)
	go func() {
		job, ok, err := host.PollModelProxyJob(c, hn)
		if err != nil || !ok {
			done <- fmt.Errorf("poll: ok=%v err=%v", ok, err)
			return
		}
		done <- host.StreamModelProxyReply(c, hn, job.RequestID, 200, "text/plain", strings.NewReader("ok"))
	}()
	req, err := http.NewRequestWithContext(c, http.MethodPost, "https://"+member.Address+modelProxyPrefix+hn.Self+"/ep/v1/responses", strings.NewReader("1"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+member.DeviceKey)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || string(body) != "ok" || !resp.Close {
		t.Fatalf("legacy caller: status=%d, close=%t err=%v", resp.StatusCode, resp.Close, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
