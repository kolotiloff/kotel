package broker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestModelProxyStreamingAndCancellation(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open broker: %v", err)
	}
	defer b.Close()

	// The production broker has shorter general deadlines than a poll or
	// generation. Use the same ratio with a short synthetic model.
	srv := httptest.NewUnstartedServer(b.Handler())
	srv.Config.WriteTimeout = 250 * time.Millisecond
	srv.Config.ReadTimeout = 250 * time.Millisecond
	srv.Start()
	defer srv.Close()

	// Register two paired devices: GPU-PC (host) and Laptop (caller).
	inv1, err := b.Invite(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("Invite 1: %v", err)
	}
	p1, err := ParseInvitation(inv1.Code)
	if err != nil {
		t.Fatalf("ParseInvitation 1: %v", err)
	}
	hostID, hostKey, err := b.register(p1.Secret, "GPU-PC")
	if err != nil {
		t.Fatalf("register host: %v", err)
	}
	inv2, err := b.Invite(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("Invite 2: %v", err)
	}
	p2, err := ParseInvitation(inv2.Code)
	if err != nil {
		t.Fatalf("ParseInvitation 2: %v", err)
	}
	_, callerKey, err := b.register(p2.Secret, "Laptop")
	if err != nil {
		t.Fatalf("register caller: %v", err)
	}

	// Start a mock host poller on GPU-PC that streams SSE chunks back.
	hostCtx, stopHost := context.WithCancel(context.Background())
	defer stopHost()
	hostDone := make(chan struct{})
	firstPoll := make(chan struct{})
	headersReceived := make(chan struct{})
	go func() {
		defer close(hostDone)
		for {
			req, _ := http.NewRequestWithContext(hostCtx, http.MethodPost, srv.URL+modelHostPollPath, nil)
			req.Header.Set("Authorization", "Bearer "+hostKey)
			select {
			case <-firstPoll:
			default:
				close(firstPoll)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			if resp.StatusCode == http.StatusNoContent {
				resp.Body.Close()
				continue
			}
			var job ModelProxyJob
			_ = json.NewDecoder(resp.Body).Decode(&job)
			resp.Body.Close()
			if job.RequestID == "" {
				continue
			}
			sse := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\ndata: [DONE]\n\n"
			reader, writer := io.Pipe()
			go func() {
				defer writer.Close()
				// Do not send a token until the caller has the status.
				select {
				case <-headersReceived:
				case <-hostCtx.Done():
					return
				}
				_, _ = io.WriteString(writer, sse[:6])
				time.Sleep(450 * time.Millisecond)
				_, _ = io.WriteString(writer, sse[6:])
			}()
			sReq, _ := http.NewRequestWithContext(hostCtx, http.MethodPost, srv.URL+modelHostStreamPref+job.RequestID, reader)
			sReq.Header.Set("Authorization", "Bearer "+hostKey)
			sReq.Header.Set("Content-Type", "text/event-stream")
			sReq.Header.Set("X-Model-Status", "200")
			sResp, err := http.DefaultClient.Do(sReq)
			if err == nil {
				sResp.Body.Close()
			}
		}
	}()

	<-firstPoll
	time.Sleep(450 * time.Millisecond)
	// 1. Caller streams a chat completion through the broker to GPU-PC.
	payload := bytes.NewBufferString(`{"model":"qwen4","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	cReq, _ := http.NewRequest(http.MethodPost, srv.URL+modelProxyPrefix+hostID+"/ep-gpu/v1/chat/completions", payload)
	cReq.Header.Set("Authorization", "Bearer "+callerKey)
	cReq.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	cResp, err := client.Do(cReq)
	if err != nil {
		t.Fatalf("proxy request failed: %v", err)
	}
	close(headersReceived)
	body, readErr := io.ReadAll(cResp.Body)
	cResp.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if cResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", cResp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "Hello") || !strings.Contains(string(body), "[DONE]") {
		t.Fatalf("unexpected streamed body: %s", string(body))
	}

	// 2. Stop host poller and verify caller cancellation removes job from queue.
	stopHost()
	<-hostDone

	cancelCtx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	qReq, _ := http.NewRequestWithContext(cancelCtx, http.MethodPost, srv.URL+modelProxyPrefix+hostID+"/ep-gpu/v1/chat/completions", strings.NewReader(`{}`))
	qReq.Header.Set("Authorization", "Bearer "+callerKey)
	_, err = http.DefaultClient.Do(qReq)
	if err == nil {
		t.Fatalf("expected cancelled request to fail")
	}
	time.Sleep(50 * time.Millisecond)
	if depth := b.modelProxy.QueueDepth(hostID, "ep-gpu"); depth != 0 {
		t.Fatalf("expected queue depth 0 after cancellation, got %d", depth)
	}
}

func TestAbandonedModelPollDoesNotAccumulateWaiters(t *testing.T) {
	hub := newModelProxyHub()
	for i := 0; i < 10; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, ok := hub.waitForJob(ctx, "peer"); ok {
			t.Fatal("unexpected job")
		}
	}
	if len(hub.waiters) != 0 {
		t.Fatal("idle polls retained")
	}
}

func TestHostPollRenewsBeforeLegacyWriteDeadline(t *testing.T) {
	// A broker predating the per-handler deadlines can hold an empty
	// poll past its write deadline. The host must release that idle poll.
	started := make(chan struct{})
	idle := make(chan struct{})
	legacy := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-started:
			_ = json.NewEncoder(w).Encode(ModelProxyJob{RequestID: "fresh"})
		default:
			close(started)
			<-r.Context().Done()
			close(idle)
		}
	}))
	defer legacy.Close()
	pin := sha256.Sum256(legacy.Certificate().Raw)
	s := &Service{member: &Connection{Address: strings.TrimPrefix(legacy.URL, "https://"), Fingerprint: hex.EncodeToString(pin[:]), BrokerID: "brk-0000000000000001", DeviceID: "dev-0000000000000001"}}
	n, _ := s.Network()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, found, err := s.PollModelProxyJob(ctx, n); err != nil || found {
		t.Fatalf("empty poll: %t, %v", found, err)
	}
	select {
	case <-idle:
	case <-ctx.Done():
		t.Fatal("stale poll still open")
	}
	job, found, err := s.PollModelProxyJob(ctx, n)
	if err != nil || !found || job.RequestID != "fresh" {
		t.Fatalf("fresh poll: %v %t %v", job, found, err)
	}
	cancel()
	if _, _, err = s.PollModelProxyJob(ctx, n); !errors.Is(err, context.Canceled) {
		t.Fatalf("caller cancellation masked: %v", err)
	}
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	if _, _, err := s.PollModelProxyJob(expired, n); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("caller deadline masked: %v", err)
	}
}

func TestHostPollKeepsConnectionErrors(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	s := &Service{member: &Connection{Address: strings.TrimPrefix(srv.URL, "https://"), Fingerprint: strings.Repeat("0", 64), BrokerID: "brk-0000000000000001", DeviceID: "dev-0000000000000001"}}
	n, _ := s.Network()
	if _, _, err := s.PollModelProxyJob(context.Background(), n); !errors.Is(err, ErrUntrusted) {
		t.Fatalf("certificate error masked: %v", err)
	}
}

func TestModelQueueCountsDispatchedAndStreaming(t *testing.T) {
	h := newModelProxyHub()
	c := ctx(t)
	job := func(ep string) ModelProxyJob { return ModelProxyJob{RequestID: randomProxyID(), EndpointID: ep} }
	var first *modelProxyPending
	for i := 0; i < modelProxyMaxQueue; i++ {
		p, ok := h.enqueue("host", job("ep"), c)
		if !ok {
			t.Fatal("unexpected rejection")
		}
		if i == 0 {
			first = p
		}
		if got, ok := h.dequeue(c, "host"); !ok || got != p {
			t.Fatal("missing job")
		}
	}
	checkFull := func() {
		if _, ok := h.enqueue("host", job("ep"), c); ok || h.QueueDepth("host", "ep") != modelProxyMaxQueue {
			t.Fatal("dispatched or streaming request lost its slot")
		}
	}
	checkFull()
	go h.attachStream("host", first.job.RequestID, &modelStreamPipe{})
	select {
	case pipe := <-first.streamReady:
		checkFull()
		if _, ok := h.enqueue("host", job("other"), c); !ok {
			t.Fatal("unrelated endpoint blocked")
		}
		if _, ok := h.enqueue("other", job("ep"), c); !ok {
			t.Fatal("unrelated host blocked")
		}
		pipe.release()
	case <-c.Done():
		t.Fatal(c.Err())
	}
	if h.QueueDepth("host", "ep") != modelProxyMaxQueue-1 || h.QueueDepth("host", "") != modelProxyMaxQueue {
		t.Fatal("incorrect depth after stream ended")
	}
	if _, ok := h.enqueue("host", job("ep"), c); !ok {
		t.Fatal("slot not released")
	}
}

// Closing a model connection between turns must not drop the next POST.
// In particular, do not replay a generation whose delivery is uncertain.
func TestModelProxyConnectionBetweenTurns(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	srv := httptest.NewTLSServer(b.Handler())
	defer srv.Close()
	addr := srv.Listener.Addr().String()
	code, err := b.Invite(addr)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := ParseInvitation(code.Code)
	if err != nil {
		t.Fatal(err)
	}
	id, key, err := b.register(inv.Secret, "Caller")
	if err != nil {
		t.Fatal(err)
	}
	pin := sha256.Sum256(srv.Certificate().Raw)
	client := &Service{member: &Connection{Address: addr, Fingerprint: hex.EncodeToString(pin[:]), BrokerID: b.ID(), DeviceID: id, DeviceKey: key}}
	host := &Service{broker: b}
	n, _ := client.Network()
	hn, _ := host.Network()
	for _, value := range []string{"1", "2", "3"} {
		srv.CloseClientConnections()
		c := ctx(t)
		done := make(chan error, 1)
		go func() {
			job, ok, err := host.PollModelProxyJob(c, hn)
			if err != nil || !ok || job.FromPeer != id || string(job.Body) != value {
				done <- errors.New("missing or incorrect model request")
				return
			}
			done <- host.StreamModelProxyReply(c, hn, job.RequestID, 200, "text/plain", strings.NewReader(value))
		}()
		resp, err := client.DoModelProxy(c, n, hn.Self, "ep", http.MethodPost, "/v1/chat/completions", []byte(value))
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || string(data) != value {
			t.Fatalf("turn %s status=%d read=%v", value, resp.StatusCode, err)
		}
		if !resp.Close {
			t.Fatal("a handler without connection tracking must close the stream connection")
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if b.modelProxy.QueueDepth(hn.Self, "ep") != 0 {
			t.Fatal("request still pending after reply")
		}
	}
}
