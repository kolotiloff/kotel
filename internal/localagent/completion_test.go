package localagent

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStreamCompletionEvidence(t *testing.T) {
	const text = "data: " + `{"choices":[{"delta":{"content":"draft"}}]}` + "\n"
	const finish = "data: " + `{"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n"
	const done = "data: [DONE]\n"
	const usage = "data: " + `{"choices":[],"usage":{"prompt_tokens":11,"completion_tokens":3}}` + "\n"
	const tool = "data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t","function":{"name":"read_file","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n"
	for name, body := range map[string]string{
		"no terminal":       text,
		"empty":             done,
		"no content":        usage + done,
		"damaged":           text + "data: {broken\n" + done,
		"length":            text + strings.Replace(finish, "stop", "length", 1) + done,
		"filtered":          text + strings.Replace(finish, "stop", "content_filter", 1) + done,
		"unknown":           text + strings.Replace(finish, "stop", "unknown", 1) + done,
		"missing call":      text + strings.Replace(finish, "stop", "tool_calls", 1) + done,
		"data after finish": text + finish + text + done,
		"partial tool":      strings.Replace(tool, `"tool_calls"}]`, `"length"}]`, 1) + done,
	} {
		t.Run(name, func(t *testing.T) {
			if res, e := decodeSSEStream(strings.NewReader(body), time.Now(), StreamCallbacks{}); e == nil || len(res.ToolCalls) != 0 || res.Text != "" {
				t.Errorf("unconfirmed response: %+v %v", res, e)
			}
		})
	}
	for _, tail := range []string{usage + done, finish + usage, finish + usage + done} {
		res, e := decodeSSEStream(strings.NewReader(": heartbeat\n\n"+text+tail), time.Now(), StreamCallbacks{})
		if e != nil || res.Text != "draft" || res.Usage.PromptTokens != 11 || res.Usage.CompletionTokens != 3 {
			t.Fatalf("%+v %v", res, e)
		}
	}
	if res, e := decodeSSEStream(strings.NewReader(tool+usage+done), time.Now(), StreamCallbacks{}); e != nil || len(res.ToolCalls) != 1 {
		t.Fatalf("%+v %v", res, e)
	}
}

func TestStreamReturnsAtDone(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	result := make(chan error, 1)
	go func() { _, e := decodeSSEStream(r, time.Now(), StreamCallbacks{}); result <- e }()
	if _, e := io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n"); e != nil {
		t.Fatal(e)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("still waiting for EOF after completion")
	}
}

func TestNonStreamingCompletionEvidence(t *testing.T) {
	const valid = "{\"choices\":[{\"message\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}"
	for _, body := range []string{"{}", strings.Replace(valid, "stop", "length", 1), strings.Replace(valid, "stop", "tool_calls", 1), strings.Replace(valid, "ok", " ", 1)} {
		if _, err := decodeNonStreamingResponse(strings.NewReader(body), time.Now(), StreamCallbacks{}); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	got, e := decodeNonStreamingResponse(strings.NewReader(valid), time.Now().Add(-time.Second), StreamCallbacks{})
	if e != nil || got.Text != "ok" || got.Usage.TTFTMs != 0 {
		t.Errorf("whole response has no first-token timing: %+v %v", got, e)
	}
}

func TestBenchmarkNoFallbackOrPersonalSkills(t *testing.T) {
	profile := ProfileForEffort("low", 0, 0)
	opts := RunOptions{InitialUser: "check", Benchmark: true, Workspace: t.TempDir(), SkillRoots: []string{t.TempDir()}, Snapshot: TaskSnapshot{Agent: AgentConfig{ID: "a", Model: "mock-model", MaxSteps: 1, Effort: EffortLow}, Endpoint: EndpointConfig{ID: "e", Model: "mock-model"}}}
	call := ToolCall{ID: "a", Type: "function", Function: ToolFunction{Name: "read_file", Arguments: "{\"path\":\"x\"}"}}
	client := &scriptedClient{turns: []ChatResult{{Text: "draft", ToolCalls: []ToolCall{call}}, {Text: "summary"}}}
	opts.Client = client
	got, err := Run(context.Background(), opts)
	if err == nil || got.Completed || len(client.calls) != 1 {
		t.Errorf("fallback was graded: %+v %v requests=%d", got, err, len(client.calls))
	}
	opts.Snapshot.Agent.MaxSteps = 3
	opts.Client = &scriptedClient{turns: []ChatResult{{Text: "draft", ToolCalls: []ToolCall{call}}, {Text: "<think>no answer</think>"}}}
	got, err = Run(context.Background(), opts)
	if err == nil || got.Completed {
		t.Errorf("graded intermediate message: %+v %v", got, err)
	}
	if e := os.MkdirAll(filepath.Join(opts.SkillRoots[0], "fixture"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(opts.SkillRoots[0], "fixture", "SKILL.md"), []byte("private"), 0600); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(BuildSystemPrompt(opts, profile), "SKILL.md") {
		t.Error("personal skill exposed to benchmark")
	}
	opts.Benchmark = false
	if !strings.Contains(BuildSystemPrompt(opts, profile), "SKILL.md") {
		t.Error("regular tasks lost skill context")
	}
}

func TestDatasetSubmissionDoesNotRequestProjectTests(t *testing.T) {
	write := ToolCall{ID: "submit", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"answer.json","content":"{\"answer\":42}"}`}}
	client := &scriptedClient{turns: []ChatResult{{ToolCalls: []ToolCall{write}}, {Text: "done"}}}
	opts := RunOptions{Workspace: t.TempDir(), Benchmark: true, BenchmarkAnswerFile: true, FullAccess: true, Client: client, InitialUser: "exercise", Snapshot: NewTaskSnapshot(AgentConfig{Model: "mock", Checks: "tests", MaxSteps: 5}, EndpointConfig{Model: "mock"})}
	result, err := Run(context.Background(), opts)
	if err != nil || !result.Completed || len(client.calls) != 1 || result.Steps != 1 || result.ReviewReminders != 0 {
		t.Fatalf("submission: %+v %v", result, err)
	}
	raw, err := os.ReadFile(filepath.Join(opts.Workspace, "answer.json"))
	if err != nil || string(raw) != `{"answer":42}` {
		t.Fatalf("output %s: %v", raw, err)
	}
	system := client.calls[0].Messages[0].Content
	if !strings.Contains(system, "write_file") || !strings.Contains(system, "answer.json") || strings.Contains(system, "final answer as text") {
		t.Fatalf("conflicting instructions: %s", system)
	}
	for _, dataset := range []bool{true, false} {
		opts.BenchmarkAnswerFile = dataset
		reviewer := newReviewTracker(opts, EffortProfile{RequireTests: true})
		reviewer.ObserveTool("write_file", write.Function.Arguments, ToolOutcome{})
		if _, need := reviewer.NeedsVerification(); need == dataset {
			t.Errorf("submission mode %t, review %t", dataset, need)
		}
		if dataset {
			reviewer.ObserveTool("edit_file", `{"path":"code.go"}`, ToolOutcome{})
			if _, need := reviewer.NeedsVerification(); !need {
				t.Error("source edit lost its review")
			}
		} else if strings.Contains(BuildSystemPrompt(opts, EffortProfile{}), "answer.json") {
			t.Error("endpoint check inherited dataset rules")
		}
	}
}

func TestDatasetSubmissionReminderAndTools(t *testing.T) {
	write := ToolCall{ID: "submit", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"answer.json","content":"{\"answer\":42}"}`}}
	opts := RunOptions{Workspace: t.TempDir(), Benchmark: true, BenchmarkAnswerFile: true, FullAccess: true, InitialUser: "exercise", Snapshot: NewTaskSnapshot(AgentConfig{Model: "mock", MaxSteps: 5}, EndpointConfig{Model: "mock"})}
	client := &scriptedClient{turns: []ChatResult{{Text: "my answer"}, {ToolCalls: []ToolCall{write}}, {Text: "done"}}}
	opts.Client = client
	res, err := Run(context.Background(), opts)
	if err != nil || !res.Completed || len(client.calls) != 2 || res.Steps != 2 || res.FinalText != "" {
		t.Fatalf("submit after reminder: %+v %v", res, err)
	}
	req := client.calls[1]
	if !strings.Contains(req.Messages[len(req.Messages)-1].Content, "No file was written") || len(req.Tools) != 2 || req.Tools[0].Function.Name != "read_file" || req.Tools[1].Function.Name != "write_file" {
		t.Fatal("unexpected instructions or tools")
	}
	if data, err := os.ReadFile(filepath.Join(opts.Workspace, "answer.json")); err != nil || string(data) != `{"answer":42}` {
		t.Fatal("missing submission", err)
	}
	for _, budget := range []int{1, 5} {
		opts.Snapshot.Agent.MaxSteps = budget
		opts.Workspace = t.TempDir()
		client = &scriptedClient{turns: []ChatResult{{Text: `{"answer":42}`}, {Text: "still just text"}}}
		opts.Client = client
		res, err = Run(context.Background(), opts)
		if err != nil || !res.Completed || len(client.calls) != min(2, budget) {
			t.Fatalf("budget %d %+v %v", budget, res, err)
		}
		if _, err = os.Stat(filepath.Join(opts.Workspace, "answer.json")); !os.IsNotExist(err) {
			t.Fatal("text converted to file")
		}
	}
	box := NewToolbox(t.TempDir(), false, true, false, nil, 0)
	box.dataset = true
	for name, args := range map[string]string{"run_command": `{}`, "read_file": `{"path":"../answer.json"}`, "write_file": `{"path":"grids.json","content":"bad"}`} {
		out := box.Execute(context.Background(), ToolCall{Function: ToolFunction{Name: name, Arguments: args}})
		if !out.IsError || !strings.Contains(out.Output, "Only read_file") {
			t.Fatal(name, out)
		}
	}
	if err := os.WriteFile(filepath.Join(box.Workspace, "grids.json"), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if out := box.Execute(context.Background(), ToolCall{Function: ToolFunction{Name: "read_file", Arguments: `{"path":"grids.json"}`}}); out.IsError {
		t.Fatal(out)
	}
}

func TestDatasetEndsOnlyOnSuccessfulWrite(t *testing.T) {
	bad := ToolCall{ID: "first", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"grids.json","content":"invalid"}`}}
	good := ToolCall{ID: "second", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"answer.json","content":"malformed"}`}}
	client := &scriptedClient{turns: []ChatResult{{ToolCalls: []ToolCall{bad}}, {Text: "draft", ToolCalls: []ToolCall{good, bad}}}}
	opts := RunOptions{Workspace: t.TempDir(), Benchmark: true, BenchmarkAnswerFile: true, FullAccess: true, InitialUser: "exercise", Client: client, Snapshot: NewTaskSnapshot(AgentConfig{Model: "mock", MaxSteps: 2}, EndpointConfig{Model: "mock"})}
	res, err := Run(context.Background(), opts)
	data, readErr := os.ReadFile(filepath.Join(opts.Workspace, "answer.json"))
	if err != nil || !res.Completed || res.FinalText != "" || res.Steps != 2 || len(client.calls) != 2 || readErr != nil || string(data) != "malformed" {
		t.Fatalf("expected the original file for independent grading: %+v %v %v", res, err, readErr)
	}
}

func TestDatasetRequiresToolOnlyForManagedNativeSubmission(t *testing.T) {
	for _, tc := range []struct {
		name     string
		change   func(*RunOptions)
		required bool
	}{
		{"file", nil, true},
		{"image", func(o *RunOptions) { o.BenchmarkImage = []byte{1, 2, 3} }, true},
		{"chat", func(o *RunOptions) { o.Benchmark = false }, false},
		{"probe", func(o *RunOptions) { o.BenchmarkAnswerFile = false }, false},
		{"read only", func(o *RunOptions) { o.Snapshot.Agent.ReadOnly = true }, false},
		{"remote", func(o *RunOptions) { o.Snapshot.Endpoint.Mode = EndpointModeRemote }, false},
		{"paired", func(o *RunOptions) { o.Snapshot.Endpoint.Mode = EndpointModeNetworkProxy }, false},
		{"other engine", func(o *RunOptions) { o.Snapshot.Endpoint.Engine = EngineQwen4Fast }, false},
		{"text tools", func(o *RunOptions) { o.Snapshot.Endpoint.AllowTextToolCalls = true }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &scriptedClient{turns: []ChatResult{{Text: "done"}}}
			opts := RunOptions{Workspace: t.TempDir(), InitialUser: "exercise", Benchmark: true, BenchmarkAnswerFile: true, FullAccess: true, Client: client, Snapshot: NewTaskSnapshot(AgentConfig{Model: "mock", MaxSteps: 1}, EndpointConfig{Mode: EndpointModeManaged, Engine: EngineLlamaCpp, Model: "mock"})}
			if tc.change != nil {
				tc.change(&opts)
			}
			if _, err := Run(context.Background(), opts); err != nil || len(client.calls) != 1 {
				t.Fatalf("requests %d, err %v", len(client.calls), err)
			}
			data, err := chatPayload(client.calls[0])
			if err != nil {
				t.Fatal(err)
			}
			var body map[string]any
			if err := json.Unmarshal(data, &body); err != nil {
				t.Fatal(err)
			}
			choice, ok := body["tool_choice"]
			if ok != tc.required || ok && choice != "required" {
				t.Errorf("tool_choice = %v, present = %v", choice, ok)
			}
		})
	}
}
