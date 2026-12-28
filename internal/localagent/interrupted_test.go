package localagent

import (
	"context"
	"errors"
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

func TestRunReportsDeadlineDuringModelOutput(t *testing.T) {
	const waiting = `{"choices":[{"delta":{"role":"assistant"}}],"usage":{"prompt_tokens":11,"completion_tokens":0}}`
	const started = `{"choices":[{"delta":{"content":"draft"}}],"usage":{"prompt_tokens":11,"completion_tokens":1}}`
	for _, tc := range []struct {
		name, chunk string
		cancel      bool
	}{
		{name: "before first token", chunk: waiting},
		{name: "after first token", chunk: started},
		{name: "cancelled after first token", chunk: started, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: "+tc.chunk+"\n\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			ep := EndpointConfig{BaseURL: server.URL, Model: "test"}
			var sawToken bool
			result, err := Run(ctx, RunOptions{
				Workspace: t.TempDir(), InitialUser: "Submit the file.", Benchmark: true, BenchmarkAnswerFile: true,
				Client: NewOpenAIClient(ep), Snapshot: NewTaskSnapshot(AgentConfig{}, ep),
				Emit: func(e Event) {
					if e.Type == "text_delta" {
						sawToken = true
						if tc.cancel {
							cancel()
						}
					}
				},
			})
			var stopErr error = context.DeadlineExceeded
			var outputTokens int64
			if tc.cancel {
				stopErr = context.Canceled
			}
			if tc.chunk == started {
				outputTokens = 1
			}
			if !errors.Is(err, stopErr) || result.Failure != "cancelled" || result.Completed || result.FinalText != "" ||
				result.Steps != 1 || result.Usage.PromptTokens != 11 || result.Usage.CompletionTokens != outputTokens ||
				sawToken != (tc.chunk == started) || result.StreamTimedOut != (tc.chunk == started && !tc.cancel) {
				t.Fatalf("unexpected result %+v, saw token %t, error %v", result, sawToken, err)
			}
		})
	}
}

func TestInterruptedStreamNeedsOutput(t *testing.T) {
	for _, tc := range []struct {
		responses bool
		event     string
		output    bool
	}{
		{true, `{"type":"response.created"}`, false},
		{true, `{"type":"response.output_text.delta","delta":"private"}`, true},
		{true, `{"type":"response.function_call_arguments.delta","delta":"private"}`, true},
		{false, `{"choices":[{"delta":{"role":"assistant"}}]}`, false},
		{false, `{"choices":[{"delta":{"content":"private"}}]}`, true},
		{false, `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"private"}}]}}]}`, true},
	} {
		src := strings.NewReader("data: " + tc.event + "\n\n")
		var result ChatResult
		var err error
		if tc.responses {
			result, err = decodeHarnessResponses(src, time.Now())
		} else {
			result, err = decodeSSEStream(src, time.Now(), StreamCallbacks{})
		}
		if err == nil || result.interruptedStream != tc.output || result.Text != "" || result.Reasoning != "" || len(result.ToolCalls) != 0 {
			t.Fatalf("unexpected truncated response: %+v %v", result, err)
		}
	}
}

func TestHarnessDeadlineDuringOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: "+`{"type":"response.output_text.delta","delta":"private"}`+"\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	for _, deadline := range []bool{false, true} {
		m := &harnessMonitor{adapter: HarnessPackages["codex-cli"], metrics: newSessionMetrics(nil), emit: func(Event) {}}
		ep := EndpointConfig{BaseURL: server.URL + "/v1"}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		stop, err := m.start(ctx, &ep)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, ep.BaseURL+"/responses", nil)
		if err != nil {
			cancel()
			stop()
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
		client := &http.Client{Timeout: 4 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			stop()
			t.Fatal(err)
		}
		if !deadline {
			cancel()
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		cancel()
		stop()
		m.mu.Lock()
		observed := m.interruptedStream
		m.mu.Unlock()
		if observed != deadline {
			t.Fatalf("deadline %v stream timed out %v", deadline, observed)
		}
	}
}
