package localagent

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A completed read followed by reasoning alone is not an edit or an answer.
// Keep both calls' usage without guessing a token limit or trying again.
func TestRunReasoningOnlyAfterRead(t *testing.T) {
	const read = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"read","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"app.txt\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":4}}` + "\n\ndata: [DONE]\n\n"
	const reasoning = `data: {"choices":[{"delta":{"reasoning_content":"private"}}]}` + "\n\n"
	const usage = `data: {"choices":[],"usage":{"prompt_tokens":20,"completion_tokens":8,"completion_tokens_details":{"reasoning_tokens":8}}}` + "\n\n"
	const done = "data: [DONE]\n\n"
	for _, tc := range []struct{ name, tail, want string }{
		{"stop", `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n" + usage, "без ответа и вызова инструмента"},
		{"sentinel", usage + done, "без ответа и вызова инструмента"},
		{"length", `data: {"choices":[{"delta":{},"finish_reason":"length"}]}` + "\n\n" + usage + done, "лимита токенов"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				switch requests.Add(1) {
				case 1:
					io.WriteString(w, read)
				case 2:
					io.WriteString(w, reasoning+tc.tail)
				default:
					http.Error(w, "unexpected retry", http.StatusBadRequest)
				}
			}))
			defer server.Close()

			root := t.TempDir()
			path := filepath.Join(root, "app.txt")
			if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
				t.Fatal(err)
			}
			ep := EndpointConfig{BaseURL: server.URL, Model: "test"}
			var telemetry *TaskTelemetry
			res, err := Run(t.Context(), RunOptions{
				Workspace: root, SkillRoots: []string{root}, OwnerChat: true, InitialUser: "Update app.txt",
				Client: NewOpenAIClient(ep), Snapshot: NewTaskSnapshot(AgentConfig{}, ep),
				Emit: func(e Event) {
					if e.Telemetry != nil {
						telemetry = e.Telemetry
					}
					if e.Type == "completed" || e.Type == "self_review" || e.Type == "command_start" && e.Title != "read" {
						t.Errorf("unexpected event %s %s", e.Type, e.Title)
					}
				},
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) || res.Failure != "provider_error" || res.Completed || res.FinalText != "" || requests.Load() != 2 {
				t.Fatalf("requests=%d result=%+v error=%v", requests.Load(), res, err)
			}
			if res.Usage.PromptTokens != 30 || res.Usage.CompletionTokens != 12 || res.Usage.ReasoningTokens != 8 {
				t.Fatalf("wrong total usage: %+v", res.Usage)
			}
			if telemetry == nil || len(telemetry.Steps) != 2 || telemetry.Steps[1].Action != interruptedRequest || telemetry.Steps[1].ReasoningTokens != 8 {
				t.Fatalf("missing interrupted usage: %+v", telemetry)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "before" {
				t.Fatalf("unexpected file after empty reply: %q %v", data, err)
			}
		})
	}
}

func TestReasoningOnlyDiagnostic(t *testing.T) {
	const reasoning = `{"reasoning_content":"private","content":" "}`
	const counted = `,"usage":{"completion_tokens":8,"completion_tokens_details":{"reasoning_tokens":7}}`
	const diagnostic = "без ответа и вызова инструмента"
	for _, tc := range []struct{ name, message, reason, extra, want string }{
		{"reasoning", reasoning, "stop", "", diagnostic},
		{"count only", "{}", "", counted, diagnostic},
		{"empty", "{}", "stop", "", "пустой ответ"},
		{"whitespace", `{"reasoning_content":"  "}`, "stop", "", "пустой ответ"},
		{"invalid count", "{}", "stop", strings.Replace(counted, ":7", ":9", 1), "пустой ответ"},
		{"length", reasoning, "length", counted, "лимита токенов"},
		{"missing tool", reasoning, "tool_calls", counted, "ожидаемый вызов инструмента"},
		{"provider error", reasoning, "stop", `,"error":{"message":"failed"}`, "failed"},
		{"tool", `{"reasoning_content":"private","tool_calls":[{"id":"r","function":{"name":"read_file","arguments":"{}"}}]}`, "tool_calls", counted, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"choices":[{"message":` + tc.message + `,"delta":` + tc.message + `,"finish_reason":"` + tc.reason + `"}]` + tc.extra + `}`
			check := func(res ChatResult, err error) {
				t.Helper()
				if tc.want == "" {
					if err != nil || len(res.ToolCalls) != 1 {
						t.Fatalf("lost valid tool call: %v", err)
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") || res.Text != "" || res.Reasoning != "" || len(res.ToolCalls) != 0 {
					t.Fatalf("wrong diagnostic or partial output: %v", err)
				}
				if tc.extra == counted && res.Usage.ReasoningTokens != 7 {
					t.Fatal("lost reported reasoning usage")
				}
			}
			check(decodeNonStreamingResponse(strings.NewReader(body), time.Now(), StreamCallbacks{}))
			check(decodeSSEStream(strings.NewReader("data: "+body+"\n\ndata: [DONE]\n\n"), time.Now(), StreamCallbacks{}))
		})
	}
	truncated := "data: " + `{"choices":[{"delta":` + reasoning + `}]}` + "\n\n"
	if res, err := decodeSSEStream(strings.NewReader(truncated), time.Now(), StreamCallbacks{}); err == nil || !res.interruptedStream || !strings.Contains(err.Error(), "оборвался") {
		t.Fatalf("lost stream interruption: %v", err)
	}
}
