package localagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

const dustTestID = "dust-research-v1-9b.BF16"

func TestDustIdentity(t *testing.T) {
	for _, id := range []string{dustTestID, "Sandflow/dust-research-v1-4b", `C:\models\DUST-research-V1-2B-Q4_K_M.gguf`, "dust-research-v1-9b-GGUF:IQ4_XS"} {
		if !IsDustModel(id) {
			t.Errorf("not detected: %q", id)
		}
	}
	for _, id := range []string{"Dust", "stardust-research-v1-9b", "dust-research-v1-9b-chat", "dust-research-v2-9b", "dust-research-v1-90b", "qwen"} {
		if IsDustModel(id) {
			t.Errorf("unexpected match: %q", id)
		}
	}
}

func TestDustWireAndProbe(t *testing.T) {
	const body = "Простой куб 50 мм"
	var calls []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"dust-research-v1-9b.BF16"}]}`))
		case "/v1/chat/completions":
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			calls = append(calls, req)
			w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"import sand3d as s3d"},"finish_reason":"stop"}],"usage":{"prompt_tokens":40,"completion_tokens":5}}`))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ep := EndpointConfig{BaseURL: srv.URL + "/v1", Model: dustTestID, Engine: "llama.cpp", Mode: EndpointModeNetworkProxy}
	snap := NewTaskSnapshot(AgentConfig{Harness: "kotel", Instructions: "private", ReasoningEffort: "high"}, ep)
	sink := &fakeSink{taskText: `{"task":"Простой куб 50 мм","rules":"private","folder":"/private","run":1}`}
	result, err := Run(t.Context(), RunOptions{OwnerChat: true, Snapshot: snap, Sink: sink, FullAccess: true})
	if err != nil || !result.Completed || result.Steps != 1 || result.Usage.CompletionTokens != 5 || !strings.Contains(result.FinalText, "import sand3d") || sink.reported != "" {
		t.Fatalf("owner result %+v %v", result, err)
	}
	ep.Model = ""
	if probe := ProbeEndpoint(t.Context(), ep); !probe.OK || probe.ToolCallingOK {
		t.Fatalf("probe %+v", probe)
	}
	srv.Close()
	if len(calls) != 2 {
		t.Fatalf("got %d calls", len(calls))
	}
	for i, req := range calls {
		if len(req) != 5 || req["model"] != dustTestID || req["stream"] != true || req["stream_options"] == nil || req["temperature"] != float64(0) {
			t.Fatalf("wire %v", req)
		}
		msgs := req["messages"].([]any)
		if len(msgs) != 2 || msgs[0].(map[string]any)["content"] != "You are a Sandflow 3D model." || msgs[0].(map[string]any)["role"] != "system" || msgs[1].(map[string]any)["role"] != "user" {
			t.Fatalf("messages %v", msgs)
		}
		want := []string{body, "A solid cube with 50 mm sides."}[i]
		if got := msgs[1].(map[string]any)["content"]; got != `{"task":"generate","lang":"sand3d","version":"1.x.x","form":"parts","joints":false}`+"\n\n"+want {
			t.Fatalf("prompt %q", got)
		}
	}
}

func TestDustFreshDescriptionAndReport(t *testing.T) {
	c := &scriptedClient{turns: []ChatResult{{Text: "import sand3d as s3d"}, {Text: "import sand3d"}}}
	sink := &fakeSink{taskText: `{"task":"что ты умеешь?"}`}
	opts := RunOptions{Client: c, Sink: sink, Snapshot: NewTaskSnapshot(AgentConfig{Model: dustTestID}, EndpointConfig{Model: "alias"}), JournalPath: filepath.Join(t.TempDir(), "session")}
	if r, err := Run(t.Context(), opts); err != nil || !strings.Contains(r.FinalText, "50 мм") || len(c.calls) != 0 {
		t.Fatalf("help %+v %v", r, err)
	}
	for _, desc := range []string{"cube", "disk"} {
		sink.taskText = `{"task":"old","follow_up":"` + desc + `","held_report":"private"}`
		r, err := Run(t.Context(), opts)
		if err != nil || !r.Completed || sink.reported != r.FinalText || !strings.HasPrefix(r.FinalText, "```python") {
			t.Fatalf("report %+v %v", r, err)
		}
		msgs := c.calls[len(c.calls)-1].Messages
		if len(msgs) != 2 || !strings.HasSuffix(msgs[1].Content, "\n\n"+desc) || strings.Contains(msgs[1].Content, "old") {
			t.Fatalf("history leak %v", msgs)
		}
	}
	j, _ := OpenJournal(opts.JournalPath)
	_, steps, unresolved, err := j.restore()
	if err != nil || unresolved != nil || len(steps) != 2 {
		t.Fatalf("telemetry %v %v", steps, err)
	}
	if err := j.RecordIntent("pending", "edit", "{}"); err != nil {
		t.Fatal(err)
	}
	if r, err := Run(t.Context(), opts); err == nil || r.Failure != "uncertain_tool_outcome" || len(c.calls) != 2 {
		t.Fatalf("pending intent %+v %v", r, err)
	}
}

func TestDustNoExecutionOrRetry(t *testing.T) {
	for _, turn := range []ChatResult{{}, {Text: "untrusted", ToolCalls: []ToolCall{{Function: ToolFunction{Name: "report", Arguments: `{"text":"bad"}`}}}}} {
		c := &scriptedClient{turns: []ChatResult{turn}}
		sink := &fakeSink{}
		opts := RunOptions{Client: c, Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: dustTestID, AllowTextToolCalls: true}), InitialUser: "cube", Sink: sink}
		if r, err := Run(t.Context(), opts); err == nil || r.Completed || len(c.calls) != 1 || sink.reported != "" {
			t.Fatalf("unsafe result %+v %v", r, err)
		}
		opts.Snapshot.Agent.Harness = "pi"
		if r, err := Run(t.Context(), opts); err == nil || r.Failure != "unsupported_harness" || len(c.calls) != 1 {
			t.Fatalf("external %+v %v", r, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		opts.Snapshot.Agent.Harness = ""
		if r, err := Run(ctx, opts); err == nil || r.Failure != "cancelled" || len(c.calls) != 1 {
			t.Fatalf("cancelled %+v %v", r, err)
		}
	}
}
