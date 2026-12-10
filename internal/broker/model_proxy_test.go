package broker

import (
	"bytes"
	"context"
	"encoding/json"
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

	srv := httptest.NewServer(b.Handler())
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
	go func() {
		defer close(hostDone)
		for {
			req, _ := http.NewRequestWithContext(hostCtx, http.MethodPost, srv.URL+modelHostPollPath, nil)
			req.Header.Set("Authorization", "Bearer "+hostKey)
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
			sReq, _ := http.NewRequestWithContext(hostCtx, http.MethodPost, srv.URL+modelHostStreamPref+job.RequestID, strings.NewReader(sse))
			sReq.Header.Set("Authorization", "Bearer "+hostKey)
			sReq.Header.Set("Content-Type", "text/event-stream")
			sReq.Header.Set("X-Model-Status", "200")
			sResp, err := http.DefaultClient.Do(sReq)
			if err == nil {
				sResp.Body.Close()
			}
		}
	}()

	// 1. Caller streams a chat completion through the broker to GPU-PC.
	payload := bytes.NewBufferString(`{"model":"qwen4","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	cReq, _ := http.NewRequest(http.MethodPost, srv.URL+modelProxyPrefix+hostID+"/ep-gpu/v1/chat/completions", payload)
	cReq.Header.Set("Authorization", "Bearer "+callerKey)
	cReq.Header.Set("Content-Type", "application/json")
	cResp, err := http.DefaultClient.Do(cReq)
	if err != nil {
		t.Fatalf("proxy request failed: %v", err)
	}
	body, _ := io.ReadAll(cResp.Body)
	cResp.Body.Close()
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
