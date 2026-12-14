package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHarnessMonitorStream(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private" || r.URL.Path != "/v1/chat/completions" {
			t.Error("incorrect upstream route or credentials")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch hits.Add(1) {
		case 1:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"private","function":{"name":"read_file","arguments":"{\"file_path\":\"docs/test.txt\",\"body\":\"private\"}"}}]},"finish_reason":"tool_calls"}]}`)
		case 2:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"private"},"finish_reason":"stop"}]}`)
		default:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"incomplete"}}]}`)
			return
		}
		fmt.Fprintln(w, "data: {\"usage\":{\"prompt_tokens\":15,\"completion_tokens\":2},\"choices\":[]}\n\ndata: [DONE]")
	}))
	defer server.Close()
	var events []Event
	m := &harnessMonitor{window: 4096, metrics: newSessionMetrics(nil), emit: func(e Event) { events = append(events, e) }}
	ep := EndpointConfig{BaseURL: server.URL + "/v1", APIKey: "private"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stop, err := m.start(ctx, &ep)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	client := NewOpenAIClient(ep)
	if ep.APIKey == "private" {
		t.Fatal("upstream key exposed")
	}
	resp, err := http.Post(ep.BaseURL+"/chat/completions", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 || hits.Load() != 0 {
		t.Fatal("unauthorized request forwarded")
	}
	chat := func() (ChatResult, error) {
		return client.StreamChat(ctx, ChatRequest{Model: "fixture"}, StreamCallbacks{})
	}
	result, err := chat()
	if err != nil || len(result.ToolCalls) != 1 || !strings.Contains(result.ToolCalls[0].Function.Arguments, "private") {
		t.Fatal("tool response changed", err)
	}
	result, err = chat()
	if err != nil || result.Text != "private" {
		t.Fatal("text response changed", err)
	}
	if _, err = chat(); err == nil {
		t.Fatal("accepted interrupted stream")
	}
	stop()
	if m.problem == "" || hits.Load() != 3 || len(events) != 7 {
		t.Fatalf("missing failure or replay: %q, %d, %d", m.problem, hits.Load(), len(events))
	}
	raw, _ := json.Marshal(events)
	if strings.Contains(string(raw), "private") || !strings.Contains(string(raw), "docs/test.txt") {
		t.Fatal("unsafe or missing action")
	}
	tel := events[5].Telemetry
	if tel == nil || tel.Calls != 2 || len(tel.Steps) != 2 || tel.PromptTokens != 30 || tel.ContextUsed != 17 || tel.ContextCapacity != 4096 || events[5].Usage.PromptTokens != 15 {
		t.Fatal("wrong request/session usage", tel)
	}
}
func TestHarnessMonitorActions(t *testing.T) {
	for raw, want := range map[string]string{`{"command":"cm find changeset private"}`: "cm find", `{"command":"TOKEN=private cmd"}`: "", `{"command":"git show private"}`: "git show"} {
		if got := harnessTarget(".", "bash", raw); got != want {
			t.Fatal(got)
		}
	}
	if harnessTarget(".", "read", `{"filePath":"../private"}`) != "" {
		t.Fatal("outside target")
	}
	var diagnostics harnessDiagnostics
	_, _ = io.WriteString(&diagnostics, "ECONNRESET private")
	if diagnostics.problem == "" || strings.Contains(string(diagnostics.problem), "private") {
		t.Fatal(diagnostics.problem)
	}
	var elapsed time.Duration
	_, _ = readHarnessOutput(strings.NewReader(`{"type":"tool_use","part":{"tool":"bash","state":{"status":"completed","time":{"start":1000,"end":1350}}}}`), "opencode", func(_ int, _ string, d time.Duration) { elapsed = d })
	if elapsed != 350*time.Millisecond {
		t.Fatal(elapsed)
	}
}
