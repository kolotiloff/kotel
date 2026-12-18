package broker

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMailboxReuseOrderAndRevocation(t *testing.T) {
	host, a, b := joined(t)
	an, _ := a.Network()
	bn, _ := b.Network()
	var got, used atomic.Int32
	send := func(to string, ids []string, n int, err error, reuse bool) {
		t.Helper()
		prev := used.Load()
		before := got.Load()
		var data []OutgoingMessage
		for _, id := range ids {
			data = append(data, OutgoingMessage{id, []byte("{}")})
		}
		c := httptrace.WithClientTrace(ctx(t), &httptrace.ClientTrace{GotConn: func(v httptrace.GotConnInfo) {
			got.Add(1)
			if v.Reused {
				used.Add(1)
			}
		}})
		num, e := a.SendQueued(c, an, to, data)
		if num != n || !errors.Is(e, err) || got.Load() != before+1 || (used.Load() > prev) != reuse {
			t.Fatalf("%v count %d error %v reuse %d", ids, num, e, used.Load()-prev)
		}
	}
	send(bn.Self, []string{"one"}, 1, nil, false)
	send(bn.Self, []string{"two", "three"}, 2, nil, true)
	modelTurn(t, host, a, "/v1/responses", true, false)
	send(bn.Self, []string{"four", "-bad"}, 1, ErrBadMessage, true)
	send(bn.Self, []string{"four", "five"}, 2, nil, false)
	send(bn.Self, []string{"six"}, 1, nil, true)
	gotAll, e := b.Inbox(ctx(t), bn, 0)
	if e != nil || len(gotAll) != 6 {
		t.Fatalf("received %d messages, error %v", len(gotAll), e)
	}
	for i, name := range []string{"one", "two", "three", "four", "five", "six"} {
		if gotAll[i].OpID != name {
			t.Fatalf("message %d out of order", i)
		}
	}
	if e := host.Revoke(an.Self); e != nil {
		t.Fatal(e)
	}
	send(bn.Self, []string{"seven"}, 0, ErrRevoked, true)
	send(bn.Self, []string{"seven", "eight"}, 0, ErrRevoked, false)
}

func TestMailboxReuseDisconnect(t *testing.T) {
	_, a, b := joined(t)
	an, _ := a.Network()
	bn, _ := b.Network()
	if err := a.Send(ctx(t), an, bn.Self, "one", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if a.modelClient == nil {
		t.Fatal("no transport")
	}
	if err := a.Disconnect(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if a.modelClient != nil {
		t.Fatal("stale client")
	}
	if err := a.Send(ctx(t), an, bn.Self, "two", []byte("{}")); !errors.Is(err, ErrNetworkChanged) {
		t.Fatal(err)
	}
}

func TestMailboxReuseResponseDeadlineAndLoss(t *testing.T) {
	for _, mode := range []string{"drop", "headers", "body"} {
		t.Run(mode, func(t *testing.T) {
			var seen atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, e := io.ReadAll(r.Body)
				if e != nil || r.Header.Get(mailReuseHeader) != "1" {
					t.Error("bad request")
				}
				if seen.Add(1) == 2 {
					switch mode {
					case "drop":
						c, _, e := w.(http.Hijacker).Hijack()
						if e != nil {
							t.Error(e)
							return
						}
						c.Close()
						return
					case "headers":
						<-r.Context().Done()
						return
					case "body":
						w.WriteHeader(200)
						w.(http.Flusher).Flush()
						time.Sleep(500 * time.Millisecond)
					}
				}
				fmt.Fprint(w, "{}")
			}))
			defer srv.Close()
			pin := fmt.Sprintf("%x", sha256.Sum256(srv.Certificate().Raw))
			tr := pinnedStreamClient(pin).Transport.(*http.Transport)
			tr.DisableKeepAlives = false
			defer tr.CloseIdleConnections()
			m := &http.Client{Transport: mailTransport{tr, 250 * time.Millisecond}, Timeout: 5 * time.Second, CheckRedirect: noRedirects}
			c := Connection{Address: strings.TrimPrefix(srv.URL, "https://"), Fingerprint: pin}
			for i := 0; i < 2; i++ {
				var reused atomic.Bool
				cc := httptrace.WithClientTrace(ctx(t), &httptrace.ClientTrace{GotConn: func(v httptrace.GotConnInfo) { reused.Store(v.Reused) }})
				start := time.Now()
				err := sendMessageWith(cc, m, c, "target", "op", []byte("{}"))
				if reused.Load() != (i == 1) || (err != nil) != (i == 1 && mode != "body") || time.Since(start) > 3*time.Second {
					t.Fatal("delivery", i, err)
				}
			}
			if seen.Load() != 2 {
				t.Fatalf("received %d requests, want exactly two", seen.Load())
			}
		})
	}
}

func TestMailboxReuseRequiresOptInAndOneCompleteMessage(t *testing.T) {
	_, a, b := joined(t)
	member := *a.member
	bn, _ := b.Network()
	client := pinnedClient(member.Fingerprint)
	client.Transport.(*http.Transport).DisableKeepAlives = false
	defer client.CloseIdleConnections()
	for _, tc := range []struct {
		id, tail string
		status   int
	}{
		{"legacy", "", http.StatusOK},
		{"trailing", "{}", http.StatusBadRequest},
		{"oversize", strings.Repeat(" ", maxSendRequest), http.StatusBadRequest},
	} {
		data := fmt.Sprintf(`{"to":%q,"op_id":%q,"body":{}}`, bn.Self, tc.id) + tc.tail
		req, err := http.NewRequestWithContext(ctx(t), http.MethodPost, "https://"+member.Address+"/v1/send", strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+member.DeviceKey)
		req.Header.Set("Content-Type", "application/json")
		if tc.id != "legacy" {
			req.Header.Set(mailReuseHeader, "1")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status || !resp.Close {
			t.Fatalf("%s status %d, closed %v", tc.id, resp.StatusCode, resp.Close)
		}
	}
	got, err := b.Inbox(ctx(t), bn, 0)
	if err != nil || len(got) != 1 || got[0].OpID != "legacy" {
		t.Fatalf("inbox size %d, error %v", len(got), err)
	}
}

// Hold the model response until the same client has delivered a full inbox
// page. A serialized connection pool would stall before the first receipt.
func TestMailboxProgressDuringPendingInference(t *testing.T) {
	host, caller, receiver := joined(t)
	hn, _ := host.Network()
	cn, _ := caller.Network()
	rn, _ := receiver.Network()
	c := ctx(t)
	done := make(chan error, 1)
	go func() {
		resp, err := caller.DoModelProxy(c, cn, hn.Self, "ep", http.MethodPost, "/v1/responses", []byte("1"))
		if err == nil {
			defer resp.Body.Close()
			body, readErr := io.ReadAll(resp.Body)
			if readErr != nil || resp.StatusCode != http.StatusOK || string(body) != "data: [DONE]\n\n" {
				err = fmt.Errorf("model reply %d, %q, %v", resp.StatusCode, body, readErr)
			}
		}
		done <- err
	}()
	job, ok, err := host.PollModelProxyJob(c, hn)
	if err != nil || !ok || job.FromPeer != cn.Self {
		t.Fatalf("missing model request: %v", err)
	}
	begin := time.Now()
	for i := 0; i < InboxBatch; i++ {
		id := fmt.Sprintf("progress-%d", i)
		n, err := caller.SendQueued(c, cn, rn.Self, []OutgoingMessage{{id, []byte("{}")}})
		if err != nil || n != 1 {
			t.Fatalf("receipt %d: %d, %v", i, n, err)
		}
	}
	page, err := receiver.Inbox(c, rn, 0)
	if err != nil || len(page) != InboxBatch {
		t.Fatalf("got %d messages: %v", len(page), err)
	}
	for i, m := range page {
		if m.From != cn.Self || m.OpID != fmt.Sprintf("progress-%d", i) {
			t.Fatalf("unexpected message at %d: %s", i, m.OpID)
		}
	}
	if rest, err := receiver.Inbox(c, rn, page[len(page)-1].Seq); err != nil || len(rest) != 0 {
		t.Fatalf("pending after acknowledgement: %d, %v", len(rest), err)
	}
	t.Logf("%d receipts and acknowledgement during inference in %v", len(page), time.Since(begin))
	if err := host.StreamModelProxyReply(c, hn, job.RequestID, 200, "text/event-stream", strings.NewReader("data: [DONE]\n\n")); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
