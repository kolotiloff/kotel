package localagent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIncompleteResponseUsage(t *testing.T) {
	const payload = `{"choices":[{"message":{"content":"draft"},"delta":{"content":"draft"},"finish_reason":"length"}],"usage":{"prompt_tokens":11,"completion_tokens":3}}`
	check := func(r ChatResult, err error) {
		t.Helper()
		if err == nil || r.Text != "" || r.Reasoning != "" || len(r.ToolCalls) != 0 || r.Usage.PromptTokens != 11 || r.Usage.CompletionTokens != 3 {
			t.Fatalf("%+v %v", r, err)
		}
	}
	check(decodeNonStreamingResponse(strings.NewReader(payload), time.Now(), StreamCallbacks{}))
	check(decodeSSEStream(strings.NewReader("data: "+payload+"\n"+"data: [DONE]\n"), time.Now(), StreamCallbacks{}))
	check(decodeSSEStream(strings.NewReader("data: "+payload+"\ndata: {broken\n"), time.Now(), StreamCallbacks{}))
	res, err := decodeHarnessResponses(strings.NewReader(`data: {"type":"response.incomplete","response":{"output":[{"type":"function_call","name":"shell"}],"usage":{"input_tokens":11,"output_tokens":3}}}`), time.Now())
	check(res, err)
	var events []Event
	m := harnessMonitor{calls: 1, metrics: newSessionMetrics(nil), window: 4096, emit: func(e Event) { events = append(events, e) }}
	m.observe(1, res, time.Second, "incomplete")
	if len(events) != 1 || events[0].Type != "usage" || events[0].Telemetry.ContextUsed != 0 || events[0].Telemetry.Steps[0].Action != interruptedRequest || m.lastReply || m.lastTool || m.problem == "" {
		t.Fatalf("unexpected completion: %+v", events)
	}
}

func TestRunKeepsInterruptedUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t","function":{"name":"read_file","arguments":"{}"}}]},"finish_reason":"length"}],"usage":{"prompt_tokens":11,"completion_tokens":3}}`+"\n")
	}))
	defer srv.Close()
	root := t.TempDir()
	ep := EndpointConfig{BaseURL: srv.URL, Model: "test", ContextWindow: 4096}
	var telemetry *TaskTelemetry
	opts := RunOptions{Workspace: root, OwnerChat: true, InitialUser: "verify", Client: NewOpenAIClient(ep), Snapshot: NewTaskSnapshot(AgentConfig{}, ep), SkillRoots: []string{root}, Emit: func(e Event) {
		if e.Telemetry != nil {
			telemetry = e.Telemetry
		}
		if strings.HasPrefix(e.Type, "tool") || e.Type == "completed" {
			t.Errorf("unexpected event %s", e.Type)
		}
	}}
	res, err := Run(context.Background(), opts)
	if err == nil || res.Completed || res.Failure != "provider_error" || res.Usage.PromptTokens != 11 || res.Usage.CompletionTokens != 3 || telemetry == nil || telemetry.Calls != 1 || telemetry.ContextUsed != 0 || telemetry.Breakdown != nil || telemetry.RunSteps != 1 {
		t.Fatalf("%+v %+v %v", res, telemetry, err)
	}
}
