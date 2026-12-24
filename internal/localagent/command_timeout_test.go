package localagent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInteractiveCommandTimeout(t *testing.T) {
	box := NewToolbox(t.TempDir(), false, true, false, nil, 120*time.Second)
	if _, err := box.commandTimeout(300); err == nil {
		t.Fatal("extended explicit limit")
	}
	if got, err := box.commandTimeout(0); got != 120*time.Second || err != nil {
		t.Fatal(got, err)
	}
	out := box.execRunCommand(t.Context(), `{"command":"echo ran > forbidden","timeout_seconds":300}`)
	if _, err := os.Stat(filepath.Join(box.Workspace, "forbidden")); !os.IsNotExist(err) || !out.IsError {
		t.Fatal("command started above cap")
	}
	box.commandLimit = 0
	for _, seconds := range []int{0, 5, 300, 600, 601, 1440, 3600, 7200} {
		if got, err := box.commandTimeout(seconds); got != time.Duration(seconds)*time.Second || err != nil {
			t.Fatal(seconds, got, err)
		}
	}
	if _, err := box.commandTimeout(-1); err == nil {
		t.Fatal("negative deadline")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, raw := range []string{`{"command":"echo ran"}`, `{"command":"echo ran","timeout_seconds":1440}`} {
		if got := box.execRunCommand(ctx, raw); !got.IsError || got.Detail != "local:stopped" {
			t.Fatal(got)
		}
	}
}

func TestModelAndExecutionBudgets(t *testing.T) {
	opts := RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Mode: EndpointModeNetworkProxy, ID: FormatNetworkEndpointID("self", OpenAIEndpoint+"test"), Engine: "openai", EffortPresets: DefaultEffortPresets()}}}
	if c := opts.modelClient(); !opts.standardTimeouts() || c.StartTimeout != 10*time.Minute || c.IdleTimeout != 2*time.Minute {
		t.Fatal(c)
	}
	opts.Snapshot.Agent.StepTimeoutS = 15
	if c := opts.modelClient(); opts.standardTimeouts() || c.StartTimeout != 0 || c.IdleTimeout != 15*time.Second {
		t.Fatal(c)
	}
	opts.Snapshot.Agent.StepTimeoutS = 0
	opts.Benchmark = true
	if opts.standardTimeouts() {
		t.Fatal("benchmark lost its cap")
	}
	opts.Benchmark = false
	opts.Snapshot.Endpoint.EffortPresets[1].StepTimeoutS = 9
	if opts.standardTimeouts() {
		t.Fatal("custom preset lost its cap")
	}
}

func TestResponseStartAndIdleAreIndependent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		time.Sleep(220 * time.Millisecond)
		_, _ = w.Write([]byte(": heartbeat\n\n"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := OpenAIClient{BaseURL: srv.URL, IdleTimeout: 100 * time.Millisecond, StartTimeout: 2 * time.Second}
	start := time.Now()
	_, err := c.StreamChat(t.Context(), ChatRequest{}, StreamCallbacks{})
	if err == nil || err.Error() != "Нет данных от модели в течение 0.1 с" || time.Since(start) < 220*time.Millisecond {
		t.Fatalf("incorrect idle budget %v", err)
	}
}
