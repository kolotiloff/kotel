package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestLongPollLimitsAndRelease(t *testing.T) {
	if maxConnectionsPerPublicSource-publicPollLimit < 2*6 {
		t.Fatal("idle public waits leave too few slots for two overlapping waves of member requests")
	}
	var slots longPollSlots
	reserve := func(addr string) func() {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = addr
		return slots.reserve(r)
	}
	var releases []func()
	fill := func(addr string, n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			release := reserve(addr)
			if release == nil {
				t.Fatalf("early refusal on %s at %d", addr, i)
			}
			releases = append(releases, release)
		}
	}
	// The listener treats IPv6 addresses within the same /64 as one source.
	fill("[2001:db8::1]:8000", publicPollLimit)
	if reserve("[2001:db8::2]:9000") != nil {
		t.Fatal("shared IPv6 source exceeded its budget")
	}
	for i := 1; i < maxPublicConnections/(2*publicPollLimit); i++ {
		fill(fmt.Sprintf("203.0.113.%d:8000", i), publicPollLimit)
	}
	if reserve("203.0.113.200:8000") != nil {
		t.Fatal("public polls consumed reserved slots")
	}
	fill("192.168.0.1:8000", maxConnectionsPerSource/2)
	if reserve("192.168.0.1:9000") != nil {
		t.Fatal("private source exceeded its budget")
	}
	fill("192.168.0.2:8000", maxConnections/2-len(releases))
	if reserve("192.168.0.3:8000") != nil {
		t.Fatal("listener poll budget exceeded")
	}
	for _, release := range releases {
		release()
	}
	if slots.total != 0 || slots.public != 0 || len(slots.perSource) != 0 {
		t.Fatal("poll count leaked")
	}
}

func TestBusyWatchesStillDeliverReadyWork(t *testing.T) {
	host, a, c := joined(t)
	b := host.broker
	handler := b.Handler()
	const source = "203.0.113.5:8000"
	device := *a.member
	other := *c.member
	watch := func(ctx context.Context, method, path string, member Connection) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, method, path, nil)
		r.RemoteAddr = source
		r.Header.Set("Authorization", "Bearer "+member.DeviceKey)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	snap, err := b.updateSnapshot(device.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	otherSnap, err := b.updateSnapshot(other.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	const inbox = "/v1/inbox-watch?after=0&messages=1"
	update := "/v1/update-watch?after=" + snap.Cursor
	// Two devices behind one address wait for mail, update state and work.
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	var watches sync.WaitGroup
	defer func() {
		cancel()
		watches.Wait()
		if b.polls.total != 0 {
			t.Error("cancelled watches retained slots")
		}
	}()
	for _, req := range []struct {
		method, path string
		device       Connection
	}{
		{"GET", inbox, other},
		{"GET", update, device},
		{"POST", modelHostPollPath, other},
		{"GET", "/v1/update-watch?after=" + otherSnap.Cursor, other},
	} {
		watches.Go(func() { watch(ctx, req.method, req.path, req.device) })
	}
	for {
		b.polls.mu.Lock()
		count := b.polls.total
		b.polls.mu.Unlock()
		if count == publicPollLimit {
			break
		}
		select {
		case <-time.After(time.Millisecond):
		case <-ctx.Done():
			t.Fatal("subscriptions did not start")
		}
	}
	expect := func(method, path string, code int, out any) {
		t.Helper()
		w := watch(ctx, method, path, device)
		if w.Code != code {
			t.Fatalf("%s got %d want %d", path, w.Code, code)
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	expect("GET", inbox, 503, nil)
	expect("GET", update, 503, nil)
	expect("POST", modelHostPollPath, 503, nil)
	for _, action := range []string{"watch", "worker_watch", "agent_watch"} {
		body, _ := json.Marshal(ChatRequest{Action: action})
		req := httptest.NewRequest("POST", networkChatPath, bytes.NewReader(body))
		req.RemoteAddr = source
		req.Header.Set("Authorization", "Bearer "+device.DeviceKey)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		var result ChatView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.State != "busy" {
			t.Fatalf("unbudgeted %s at capacity: %d", action, w.Code)
		}
	}
	var status UpdateSnapshot
	expect("GET", "/v1/update-watch", 200, &status)
	if status.Cursor != snap.Cursor {
		t.Fatal("fresh update snapshot unavailable")
	}
	if err := b.Send(HostPeer, device.DeviceID, "cancel.fixture", []byte(`{"kind":"cancel"}`)); err != nil {
		t.Fatal(err)
	}
	var page inboxNotification
	expect("GET", inbox, 200, &page)
	if !page.Ready || len(page.Messages) != 1 || page.Messages[0].OpID != "cancel.fixture" {
		t.Fatal("watch lost cancellation")
	}
	if _, ok := b.modelProxy.enqueue(device.DeviceID, ModelProxyJob{RequestID: "fixture"}, ctx); !ok {
		t.Fatal("enqueue failed")
	}
	var job ModelProxyJob
	expect("POST", modelHostPollPath, 200, &job)
	if job.RequestID != "fixture" {
		t.Fatal("poll lost ready job")
	}
	expect("POST", modelHostPollPath, 503, nil)
}

func TestCancelledModelPollLeavesJobForNextHost(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("atCapacity=%t", full), func(t *testing.T) {
			b := &Broker{}
			h := newModelProxyHub()
			owner := t.Context()
			p, ok := h.enqueue("host", ModelProxyJob{RequestID: "fixture"}, owner)
			if !ok {
				t.Fatal("enqueue")
			}
			r := httptest.NewRequest("POST", "/", nil)
			r.RemoteAddr = "203.0.113.1:8000"
			if full {
				for i := 0; i < publicPollLimit; i++ {
					release := b.polls.reserve(r)
					if release == nil {
						t.Fatal("unexpected refusal")
					}
					defer release()
				}
			}
			ctx, cancel := context.WithCancel(owner)
			cancel()
			if got := b.pollJob(httptest.NewRecorder(), r.WithContext(ctx), h, "host"); got != nil {
				t.Fatal("canceled poll consumed the queued request")
			}
			live, stop := context.WithTimeout(owner, time.Second)
			defer stop()
			if got := b.pollJob(httptest.NewRecorder(), r.WithContext(live), h, "host"); got != p {
				t.Fatal("next live poll lost the original request")
			}
			if len(h.queues["host"]) != 0 || h.QueueDepth("host", "") != 1 {
				t.Fatal("expected one dispatched request without a queued copy")
			}
		})
	}
}
