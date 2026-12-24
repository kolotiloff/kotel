package supervisor

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/zalando/go-keyring"
)

func TestOpenAIResponsesToolAndReply(t *testing.T) {
	for _, spec := range []struct{ model, effort string }{{"gpt-6-luna", "high"}, {"gpt-6.1-terra", "medium"}, {"gpt-6.2-sol", "medium"}, {"gpt-6.3-astra", "medium"}} {
		t.Run(spec.model, func(t *testing.T) { checkResponsesToolAndReply(t, spec.model, spec.effort) })
	}
}
func checkResponsesToolAndReply(t *testing.T, model, effort string) {
	keyring.MockInit()
	s, _ := netComputer(t, t.Context(), "local")
	calls := 0
	s.openAI.transport = openAITransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"` + model + `"}]}`))}, nil
		}
		calls++
		var req struct {
			Input []struct {
				Type, Role, Output string
				ID                 string `json:"call_id"`
			}
			Tools     []struct{ Type, Name string }
			Model     string
			Reasoning struct{ Effort string }
			Store     *bool
			Stream    bool
		}
		if r.URL.Path != "/v1/responses" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model || req.Reasoning.Effort != effort || req.Store == nil || *req.Store || !req.Stream || len(req.Tools) != 1 || req.Tools[0].Name != "read_file" || req.Tools[0].Type != "function" {
			t.Error("invalid Responses request")
		}
		stream := `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","call_id":"reader","name":"read_file","arguments":"{}"}],"usage":{"input_tokens":16,"output_tokens":6,"input_tokens_details":{"cached_tokens":8},"output_tokens_details":{"reasoning_tokens":4}}}}` + "\n\n"
		if calls == 2 {
			if len(req.Input) != 3 || req.Input[1].Type != "function_call" || req.Input[2].Type != "function_call_output" || req.Input[2].ID != "reader" || req.Input[2].Output != "contents" {
				t.Error("lost tool history")
			}
			stream = `data: {"type":"response.output_text.delta","delta":"answer"}

data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":24,"output_tokens":2}}}
`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(stream))}, nil
	})
	_, err := s.ConfigureOpenAI(t.Context(), json.RawMessage(`{"action":"save","key":"sk-example","devices":["local"],"enabled":true}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := s.store.OpenAISettings()
	if err != nil {
		t.Fatal(err)
	}
	proxy, token, err := s.EnsureModelProxyLoopback()
	if err != nil {
		t.Fatal(err)
	}
	defer s.closeModelProxy()
	ep := localagent.OpenAIEndpoint + cfg.Route
	c := localagent.NewOpenAIClient(localagent.EndpointConfig{APIKey: token, BaseURL: proxy + "/proxy/" + localagent.OpenAISelf + "/" + ep})
	req := localagent.ChatRequest{Model: model, ReasoningEffort: effort, Messages: []localagent.Message{{Role: "user", Content: "read"}}, Tools: []localagent.ToolDef{{Type: "function", Function: localagent.ToolFunctionDef{Name: "read_file", Parameters: json.RawMessage(`{"type":"object"}`)}}}}
	result, e := c.StreamChat(t.Context(), req, localagent.StreamCallbacks{})
	if e != nil || result.Model != model || len(result.ToolCalls) != 1 || result.ToolCalls[0].ID != "reader" || result.Usage.PromptTokens != 16 || result.Usage.CachedTokens != 8 || result.Usage.CompletionTokens != 6 || result.Usage.ReasoningTokens != 4 {
		t.Fatal(result, e)
	}
	req.Messages = append(req.Messages, localagent.Message{Role: "assistant", ToolCalls: result.ToolCalls}, localagent.Message{Role: "tool", Content: "contents", ToolCallID: "reader"})
	result, e = c.StreamChat(t.Context(), req, localagent.StreamCallbacks{})
	if e != nil || result.Model != model || result.Text != "answer" || calls != 2 {
		t.Fatal(result, e, calls)
	}
	if _, err := s.openAIChat(t.Context(), broker.Network{}, "local", ep, "/chat/completions", []byte(`{"model":"`+model+`","reasoning_effort":"`+effort+`","tools":[{"type":"web_search"}]}`)); err == nil || calls != 2 {
		t.Fatal("unexpected hosted tool")
	}
}

func TestOpenAIResponsesInterruptedStream(t *testing.T) {
	for _, failure := range []string{"", `data: {"type":"response.failed"}`, `data: {"type":"response.incomplete"}`} {
		var out bytes.Buffer
		err := responsesStream(strings.NewReader("data: "+`{"type":"response.output_text.delta","delta":"partial"}`+"\n"+failure), &out, "gpt-6.3-astra")
		if err == nil || strings.Contains(out.String(), "[DONE]") {
			t.Fatal("false completion")
		}
	}
}

// Exercise the real network proxy and harness, substituting only the API.
func pairedReasoningResponse(t *testing.T, r *http.Request, model string) (*http.Response, error) {
	t.Helper()
	var req struct {
		Input []struct {
			Role, Type, Output string
			Content            any
			ID                 string `json:"call_id"`
		}
		Stream    bool
		Model     string
		Reasoning struct{ Effort string }
		Tools     []struct{ Type, Name string }
		Store     *bool
	}
	if r.URL.Path != "/v1/responses" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model || req.Reasoning.Effort != "medium" || len(req.Tools) == 0 || len(req.Input) == 0 || !req.Stream || req.Store == nil || *req.Store {
		t.Error("expected a streaming Medium request with tools and storage disabled")
		return nil, io.ErrUnexpectedEOF
	}
	last := req.Input[len(req.Input)-1]
	var item string
	switch {
	case last.Role == "user" && last.Content == "reject-test":
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("private error body"))}, nil
	case last.Role == "user":
		item = `{"type":"function_call","call_id":"read1","name":"read_file","arguments":"{\"path\":\"sample.txt\"}"}`
	case last.Type == "function_call_output" && last.ID == "read1" && strings.Contains(last.Output, "workspace-confirmed"):
		item = `{"type":"message","content":[{"type":"output_text","text":"paired answer"}]}`
	default:
		t.Error("expected the executor's tool output with the original call ID")
		return nil, io.ErrUnexpectedEOF
	}
	stream := `data: {"type":"response.completed","response":{"status":"completed","output":[` + item + `]}}` + "\n\n"
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
}
