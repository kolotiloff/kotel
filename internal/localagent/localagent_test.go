package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
)

type fakeSink struct {
	taskText string
	reported string
	changes  string
	tests    string
	files    []string
	images   []string
	asked    string
}

func (f *fakeSink) ReadTask(includeTask bool) (string, error) {
	return f.taskText, nil
}
func (f *fakeSink) Report(text, changes, tests string, files, images []string) error {
	f.reported = text
	f.changes = changes
	f.tests = tests
	f.files = files
	f.images = images
	return nil
}
func (f *fakeSink) Ask(text string) error      { f.asked = text; return nil }
func (f *fakeSink) AskOwner(text string) error { f.asked = text; return nil }

func TestParserIgnoresToolCallsInThinkAndCodeFences(t *testing.T) {
	known := map[string]bool{"read_file": true}
	raw := "<think>\nMaybe I should do <tool_call>{\"name\":\"read_file\",\"arguments\":{\"path\":\"a.txt\"}}</tool_call>\n</think>\n" +
		"Here is an example:\n```xml\n<tool_call>{\"name\":\"read_file\",\"arguments\":{\"path\":\"b.txt\"}}</tool_call>\n```\nDone."

	parsed := ParseAssistantOutput(raw, "", nil, known, true)
	if len(parsed.ToolCalls) != 0 {
		t.Fatalf("expected 0 tool calls inside think/fence, got %+v", parsed.ToolCalls)
	}
	if !strings.Contains(parsed.Reasoning, "Maybe I should") {
		t.Fatalf("expected reasoning to be extracted, got %q", parsed.Reasoning)
	}
	if !strings.Contains(parsed.Text, "Here is an example:") {
		t.Fatalf("expected visible text preserved, got %q", parsed.Text)
	}

	// Valid text tool call outside fences when opted in.
	raw2 := "Let me check.\n<tool_call>{\"name\":\"read_file\",\"arguments\":{\"path\":\"main.go\"}}</tool_call>"
	parsedOff := ParseAssistantOutput(raw2, "", nil, known, false)
	if len(parsedOff.ToolCalls) != 0 {
		t.Fatalf("expected text tool calls disabled by default, got %+v", parsedOff.ToolCalls)
	}
	parsedOn := ParseAssistantOutput(raw2, "", nil, known, true)
	if len(parsedOn.ToolCalls) != 1 || parsedOn.ToolCalls[0].Function.Name != "read_file" {
		t.Fatalf("expected 1 text tool call when opted in, got %+v", parsedOn.ToolCalls)
	}
}

func TestReadOnlyBlocksWriteAndRunCommand(t *testing.T) {
	dir := t.TempDir()
	tb := NewToolbox(dir, true, false, false, nil, 10*time.Second)

	for _, def := range tb.Definitions() {
		if IsMutating(def.Function.Name) {
			t.Fatalf("mutating tool %q must not be advertised in read-only mode", def.Function.Name)
		}
	}
	for _, name := range []string{"edit_file", "write_file", "run_command"} {
		out := tb.Execute(context.Background(), ToolCall{
			ID:       "c1",
			Type:     "function",
			Function: ToolFunction{Name: name, Arguments: `{"command":"touch pwned","path":"x","content":"y","target":"a","replacement":"b"}`},
		})
		if !out.IsError || !strings.Contains(out.Output, "permission denied") {
			t.Fatalf("expected permission denied for %s in read-only mode, got %+v", name, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); !os.IsNotExist(err) {
		t.Fatalf("read-only run_command must not execute")
	}
}

func TestJournalUnresolvedIntentBlocksBlindRetry(t *testing.T) {
	dir := t.TempDir()
	journalPath := filepath.Join(dir, "session.jsonl")
	j, err := OpenJournal(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.AppendMessage(Message{Role: "system", Content: "sys"}); err != nil {
		t.Fatal(err)
	}
	if err := j.RecordIntent("call_crash", "run_command", `{"command":"rm -rf build"}`); err != nil {
		t.Fatal(err)
	}

	res, err := Run(context.Background(), RunOptions{
		SessionID:   "sess-1",
		Snapshot:    TaskSnapshot{Endpoint: EndpointConfig{Model: "qwen-test", BaseURL: "http://127.0.0.1:1"}},
		Workspace:   dir,
		JournalPath: journalPath,
	})
	if err == nil || res.Failure != "uncertain_tool_outcome" {
		t.Fatalf("expected uncertain_tool_outcome on unresolved intent, got res=%+v err=%v", res, err)
	}
}

func TestRunCommandCancelKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	tb := NewToolbox(dir, false, false, false, nil, 10*time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	out := tb.Execute(ctx, ToolCall{
		ID:       "c_sleep",
		Type:     "function",
		Function: ToolFunction{Name: "run_command", Arguments: `{"command":"sleep 30"}`},
	})
	elapsed := time.Since(start)
	if !out.IsError {
		t.Fatalf("expected cancelled command error, got %+v", out)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("expected prompt cancellation, took %s", elapsed)
	}
}

func TestEndToEndRunnerKVCachePrefixAndProbe(t *testing.T) {
	dir := t.TempDir()
	targetFile := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(targetFile, []byte("hello old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var recordedPrefixes []string
	var recordedTools []string
	turn := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"Qwen4-35B-A3B"}]}`))
			return
		}
		var req struct {
			Model    string          `json:"model"`
			Messages []Message       `json:"messages"`
			Tools    json.RawMessage `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if r.URL.Path != "/v1/chat/completions" || req.Model != "Qwen4-35B-A3B" {
			http.Error(w, "model_not_found", http.StatusNotFound)
			return
		}

		// Handle ProbeEndpoint calls separately.
		if len(req.Messages) > 0 && strings.Contains(req.Messages[0].Content, "connection probe") {
			w.Header().Set("Content-Type", "text/event-stream")
			if len(req.Messages) == 2 {
				_, _ = fmt.Fprint(w, "data: {\"model\":\"Qwen4-35B-A3B\",\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"p1\",\"type\":\"function\",\"function\":{\"name\":\"kotel_probe_ping\",\"arguments\":\"{\\\"value\\\":\\\"ok\\\"}\"}}]}}]}\n\n")
				_, _ = fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":40,\"completion_tokens\":10},\"timings\":{\"predicted_per_second\":285.5}}\n\n")
				_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
				return
			}
			_, _ = fmt.Fprint(w, "data: {\"model\":\"Qwen4-35B-A3B\",\"choices\":[{\"delta\":{\"content\":\"pong\"}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}

		mu.Lock()
		turn++
		curTurn := turn
		if len(req.Messages) > 0 {
			recordedPrefixes = append(recordedPrefixes, req.Messages[0].Content)
		}
		recordedTools = append(recordedTools, string(req.Tools))
		mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		switch curTurn {
		case 1:
			_, _ = fmt.Fprint(w, "data: {\"model\":\"Qwen4-35B-A3B\",\"choices\":[{\"delta\":{\"reasoning_content\":\"Reading task\"}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t1\",\"type\":\"function\",\"function\":{\"name\":\"read_task\",\"arguments\":\"{}\"}}]}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":500,\"completion_tokens\":20,\"prompt_tokens_details\":{\"cached_tokens\":0}}}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		case 2:
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t2\",\"type\":\"function\",\"function\":{\"name\":\"read_file\",\"arguments\":\"{\\\"path\\\":\\\"hello.txt\\\"}\"}}]}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":620,\"completion_tokens\":25,\"prompt_tokens_details\":{\"cached_tokens\":500}}}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		case 3:
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t3\",\"type\":\"function\",\"function\":{\"name\":\"edit_file\",\"arguments\":\"{\\\"path\\\":\\\"hello.txt\\\",\\\"target\\\":\\\"hello old\\\",\\\"replacement\\\":\\\"hello new\\\"}\"}}]}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":740,\"completion_tokens\":30,\"prompt_tokens_details\":{\"cached_tokens\":620}}}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t4\",\"type\":\"function\",\"function\":{\"name\":\"report\",\"arguments\":\"{\\\"text\\\":\\\"Updated hello.txt\\\"}\"}}]}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":850,\"completion_tokens\":15,\"prompt_tokens_details\":{\"cached_tokens\":740}}}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		}
	}))
	defer srv.Close()

	ep := EndpointConfig{
		ID:      "ep-4090",
		Name:    "GPU-PC",
		Mode:    EndpointModeManaged,
		BaseURL: srv.URL,
		APIKey:  "secret-key",
		Model:   "artifact-quantized-file",
		Engine:  EngineQwen4Fast,
	}

	probe := ProbeEndpoint(context.Background(), ep)
	if !probe.OK || !probe.ToolCallingOK || probe.SelectedModel != "Qwen4-35B-A3B" {
		t.Fatalf("expected successful probe with tool calling, got %+v", probe)
	}

	sink := &fakeSink{taskText: "Change 'hello old' to 'hello new' in hello.txt"}
	journalPath := filepath.Join(dir, "run.jsonl")
	var commands []Event
	res, err := Run(context.Background(), RunOptions{
		SessionID: "sess-dev",
		Emit: func(e Event) {
			if e.Type == "command_start" || e.Type == "command_end" {
				commands = append(commands, e)
			}
		},
		Snapshot: TaskSnapshot{
			Agent: AgentConfig{
				ID:         "agent-dev",
				Name:       "Qwen — разработчик",
				EndpointID: ep.ID,
				Model:      "stale-agent-override",
				Effort:     EffortHigh,
			},
			Endpoint: ep,
		},
		Workspace:   dir,
		JournalPath: journalPath,
		Sink:        sink,
	})
	if err != nil || !res.Completed {
		t.Fatalf("expected completed run, got res=%+v err=%v", res, err)
	}
	if res.Model != "Qwen4-35B-A3B" {
		t.Fatalf("worker used stale model ID: %q", res.Model)
	}
	if len(commands) != 4 {
		t.Fatalf("commands: %+v", commands)
	}
	for i, name := range []string{"read_file", "edit_file"} {
		for j, kind := range []string{"command_start", "command_end"} {
			e := commands[2*i+j]
			wantDetail := ""
			if kind == "command_end" {
				wantDetail = []string{"local:read:1:1:1", "local:edit:10:10"}[i]
			}
			if e.Type != kind || e.Text != name+" hello.txt" || e.Description != wantDetail || e.Title != commands[2*i].Title {
				t.Fatalf("unexpected public command: %+v", e)
			}
		}
	}
	if sink.reported != "Updated hello.txt" {
		t.Fatalf("expected report text, got %q", sink.reported)
	}
	gotFile, err := os.ReadFile(targetFile)
	if err != nil || string(gotFile) != "hello new\n" {
		t.Fatalf("expected updated file, got %q err=%v", string(gotFile), err)
	}
	if res.Usage.CachedTokens == 0 {
		t.Fatalf("expected cached_tokens telemetry, got %+v", res.Usage)
	}

	// Verify byte-for-byte prefix & tool schema stability for KV-cache hits.
	if len(recordedPrefixes) < 4 {
		t.Fatalf("expected 4 turns, got %d", len(recordedPrefixes))
	}
	for i := 1; i < len(recordedPrefixes); i++ {
		if recordedPrefixes[i] != recordedPrefixes[0] {
			t.Fatalf("system prompt prefix changed on turn %d", i+1)
		}
		if recordedTools[i] != recordedTools[0] {
			t.Fatalf("tool schema JSON changed on turn %d (breaks KV cache)", i+1)
		}
	}
}

func TestSkillsDiscoveryPromptAndReadOnlyAccess(t *testing.T) {
	ws := t.TempDir()
	globalSkills := t.TempDir()

	// Create a global skill and a project skill that overrides the same name.
	globalBlender := filepath.Join(globalSkills, "blender-modeler")
	if err := os.MkdirAll(globalBlender, 0o755); err != nil {
		t.Fatal(err)
	}
	globalSkillPath := filepath.Join(globalBlender, "SKILL.md")
	if err := os.WriteFile(globalSkillPath, []byte("---\nname: blender-modeler\ndescription: Global Blender skill\n---\n# Global\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	globalUnity := filepath.Join(globalSkills, "unity-export")
	if err := os.MkdirAll(globalUnity, 0o755); err != nil {
		t.Fatal(err)
	}
	unitySkillPath := filepath.Join(globalUnity, "SKILL.md")
	if err := os.WriteFile(unitySkillPath, []byte("---\nname: unity-export\ndescription: Unity FBX export rules\n---\n# Unity Export\nUse FBX scale 1.0.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	projSkills := filepath.Join(ws, ".agents", "skills")
	projBlender := filepath.Join(projSkills, "blender-modeler")
	if err := os.MkdirAll(projBlender, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projBlender, "SKILL.md"), []byte("---\nname: blender-modeler\ndescription: Project Blender override\n---\n# Project\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	skills := DiscoverSkills(projSkills, globalSkills)
	if len(skills) != 2 {
		t.Fatalf("expected 2 deduplicated skills, got %+v", skills)
	}
	if skills[0].Name != "blender-modeler" || skills[0].Description != "Project Blender override" {
		t.Fatalf("expected project skill override first, got %+v", skills[0])
	}
	if skills[1].Name != "unity-export" || skills[1].Path != unitySkillPath {
		t.Fatalf("expected global unity-export skill second, got %+v", skills[1])
	}

	prompt := BuildSystemPrompt(RunOptions{
		Workspace:  ws,
		SkillRoots: []string{projSkills, globalSkills},
	}, ProfileForEffort("medium", 0, 0))
	if !strings.Contains(prompt, "blender-modeler") || !strings.Contains(prompt, "unity-export") {
		t.Fatalf("expected skills in system prompt, got:\n%s", prompt)
	}

	// Verify read_file can read the external global SKILL.md when FullAccess=false,
	// while write_file is strictly rejected outside Workspace.
	tb := NewToolbox(ws, false, false, false, nil, 0)
	tb.ExtraReadRoots = []string{projSkills, globalSkills}

	readArgs, _ := json.Marshal(map[string]any{"path": unitySkillPath})
	readRes := tb.Execute(context.Background(), ToolCall{
		ID:       "call-read-skill",
		Function: ToolFunction{Name: "read_file", Arguments: string(readArgs)},
	})
	if readRes.IsError || !strings.Contains(readRes.Output, "Use FBX scale 1.0.") {
		t.Fatalf("expected read_file to read global SKILL.md, got isErr=%v out=%q", readRes.IsError, readRes.Output)
	}

	writeArgs, _ := json.Marshal(map[string]any{"path": unitySkillPath, "content": "hacked"})
	writeRes := tb.Execute(context.Background(), ToolCall{
		ID:       "call-write-skill",
		Function: ToolFunction{Name: "write_file", Arguments: string(writeArgs)},
	})
	if !writeRes.IsError {
		t.Fatalf("expected write_file outside workspace to be rejected, got out=%q", writeRes.Output)
	}
}

type maxStepsFakeClient struct {
	calls int
	reqs  []ChatRequest
}

func (c *maxStepsFakeClient) ListModels(_ context.Context) ([]string, error) {
	return []string{"qwen-test"}, nil
}

func (c *maxStepsFakeClient) StreamChat(_ context.Context, req ChatRequest, cb StreamCallbacks) (ChatResult, error) {
	c.calls++
	c.reqs = append(c.reqs, req)
	if len(req.Tools) == 0 {
		text := "Проверил README.md, но не успел дочитать все файлы из-за лимита шагов."
		if cb.OnTextDelta != nil {
			cb.OnTextDelta(text)
		}
		return ChatResult{Text: text, Usage: UsageMetrics{PromptTokens: 20, CompletionTokens: 15}}, nil
	}
	return ChatResult{
		ToolCalls: []ToolCall{{
			ID:       fmt.Sprintf("call-%d", c.calls),
			Type:     "function",
			Function: ToolFunction{Name: "list_files", Arguments: `{}`},
		}},
		Usage: UsageMetrics{PromptTokens: 10, CompletionTokens: 5},
	}, nil
}

func TestRunMaxStepsGracefulSummary(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	client := &maxStepsFakeClient{}
	var events []Event
	res, err := Run(context.Background(), RunOptions{
		SessionID:   "sess-max-steps",
		Workspace:   dir,
		JournalPath: filepath.Join(dir, "session.jsonl"),
		Client:      client,
		InitialUser: "Explore repo",
		Snapshot: TaskSnapshot{
			Endpoint: EndpointConfig{Model: "qwen-test"},
			Agent:    AgentConfig{ID: "la-test", MaxSteps: 2},
		},
		Emit: func(ev Event) { events = append(events, ev) },
	})
	if err != nil {
		t.Fatalf("expected graceful completion on max_steps, got err=%v", err)
	}
	if !res.Completed {
		t.Fatalf("expected Completed=true, got %+v", res)
	}
	if client.calls != 3 {
		t.Fatalf("expected 2 tool steps + 1 tool-free summary call, got %d calls", client.calls)
	}
	if len(client.reqs[2].Tools) != 0 {
		t.Fatalf("expected final summary call with Tools=nil, got %d tools", len(client.reqs[2].Tools))
	}
	if !strings.Contains(res.FinalText, "Проверил README.md") || !strings.Contains(res.FinalText, "лимит шагов (2)") {
		t.Fatalf("unexpected FinalText: %q", res.FinalText)
	}
	sawCompleted := false
	for _, ev := range events {
		if ev.Type == "failed" {
			t.Fatalf("unexpected failed event: %+v", ev)
		}
		if ev.Type == "completed" {
			sawCompleted = true
		}
	}
	if !sawCompleted {
		t.Fatalf("expected completed event to be emitted")
	}
}

type twoStepClient struct {
	step int
}

func (c *twoStepClient) ListModels(_ context.Context) ([]string, error) {
	return []string{"qwen-test"}, nil
}

func (c *twoStepClient) StreamChat(_ context.Context, _ ChatRequest, _ StreamCallbacks) (ChatResult, error) {
	c.step++
	if c.step%2 == 1 {
		return ChatResult{
			ToolCalls: []ToolCall{{
				ID:       fmt.Sprintf("call-%d", c.step),
				Type:     "function",
				Function: ToolFunction{Name: "list_files", Arguments: `{}`},
			}},
			Usage: UsageMetrics{PromptTokens: 100, CachedTokens: 50, CompletionTokens: 10, TokensPerSec: 40},
		}, nil
	}
	return ChatResult{
		Text:  fmt.Sprintf("Done turn %d", c.step/2),
		Usage: UsageMetrics{PromptTokens: 120, CachedTokens: 80, CompletionTokens: 20, TokensPerSec: 60},
	}, nil
}

func TestRunAccumulatesStepTelemetryAcrossTurns(t *testing.T) {
	dir := t.TempDir()
	journalPath := filepath.Join(dir, "session.jsonl")
	client := &twoStepClient{}
	var lastTel *TaskTelemetry

	runTurn := func(msg string) {
		t.Helper()
		res, err := Run(context.Background(), RunOptions{
			SessionID:   "sess-multi",
			Workspace:   dir,
			JournalPath: journalPath,
			Client:      client,
			InitialUser: msg,
			Snapshot: TaskSnapshot{
				Endpoint: EndpointConfig{Model: "qwen-test", ContextWindow: 32768},
				Agent:    AgentConfig{ID: "la-test", MaxSteps: 5},
			},
			Emit: func(ev Event) {
				if ev.Telemetry != nil {
					lastTel = ev.Telemetry
				}
			},
		})
		if err != nil || !res.Completed {
			t.Fatalf("turn %q failed: res=%+v err=%v", msg, res, err)
		}
	}

	runTurn("First question")
	if lastTel == nil || len(lastTel.Steps) != 2 || lastTel.Steps[0].Step != 1 || lastTel.Steps[1].Step != 2 {
		t.Fatalf("after turn 1 expected steps [1,2], got %+v", lastTel)
	}

	runTurn("Follow-up question")
	if lastTel == nil || len(lastTel.Steps) != 4 {
		t.Fatalf("after turn 2 expected 4 accumulated steps, got %+v", lastTel)
	}
	for i, s := range lastTel.Steps {
		if s.Step != i+1 {
			t.Fatalf("step[%d].Step = %d, want %d", i, s.Step, i+1)
		}
	}
	if lastTel.Calls != 4 {
		t.Fatalf("Calls = %d, want 4", lastTel.Calls)
	}
}

type identicalLoopClient struct {
	calls int
}

func (c *identicalLoopClient) ListModels(_ context.Context) ([]string, error) {
	return []string{"qwen-test"}, nil
}

func (c *identicalLoopClient) StreamChat(_ context.Context, req ChatRequest, _ StreamCallbacks) (ChatResult, error) {
	c.calls++
	if len(req.Tools) == 0 {
		return ChatResult{
			Text:  "В каталоге есть файл notes.txt.",
			Usage: UsageMetrics{PromptTokens: 80, CompletionTokens: 15, TokensPerSec: 50},
		}, nil
	}
	return ChatResult{
		ToolCalls: []ToolCall{{
			ID:       fmt.Sprintf("dup-%d", c.calls),
			Type:     "function",
			Function: ToolFunction{Name: "list_files", Arguments: `{}`},
		}},
		Usage: UsageMetrics{PromptTokens: 60, CompletionTokens: 10, TokensPerSec: 50},
	}, nil
}

func TestRunnerStopsIdenticalToolCallLoopGracefully(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	client := &identicalLoopClient{}
	res, err := Run(context.Background(), RunOptions{
		SessionID:   "sess-dup-loop",
		Workspace:   dir,
		JournalPath: filepath.Join(dir, "session.jsonl"),
		Client:      client,
		InitialUser: "List files",
		Snapshot: TaskSnapshot{
			Endpoint: EndpointConfig{Model: "qwen-test"},
			Agent:    AgentConfig{ID: "la-test", MaxSteps: 20},
		},
	})
	if err != nil {
		t.Fatalf("expected graceful stop on identical loop, got err=%v", err)
	}
	if !res.Completed {
		t.Fatalf("expected Completed=true, got %+v", res)
	}
	// Should break at step 4 (2 real executions + 2 blocked duplicates) + 1 tool-free summary = 5 LLM calls, NOT 20!
	if res.Steps != 4 || client.calls != 5 {
		t.Fatalf("expected stop at step 4 (5 LLM calls), got steps=%d calls=%d", res.Steps, client.calls)
	}
	if !strings.Contains(res.FinalText, "notes.txt") || !strings.Contains(res.FinalText, "повтора одинаковых вызовов") {
		t.Fatalf("unexpected FinalText: %q", res.FinalText)
	}
}

type readEditReadClient struct {
	step int
}

func (c *readEditReadClient) ListModels(_ context.Context) ([]string, error) {
	return []string{"qwen-test"}, nil
}

func (c *readEditReadClient) StreamChat(_ context.Context, _ ChatRequest, _ StreamCallbacks) (ChatResult, error) {
	c.step++
	switch c.step {
	case 1, 2:
		return ChatResult{
			ToolCalls: []ToolCall{{
				ID:       fmt.Sprintf("r-%d", c.step),
				Type:     "function",
				Function: ToolFunction{Name: "read_file", Arguments: `{"path":"a.txt"}`},
			}},
		}, nil
	case 3:
		return ChatResult{
			ToolCalls: []ToolCall{{
				ID:       "w-3",
				Type:     "function",
				Function: ToolFunction{Name: "write_file", Arguments: `{"path":"a.txt","content":"updated"}`},
			}},
		}, nil
	case 4, 5:
		return ChatResult{
			ToolCalls: []ToolCall{{
				ID:       fmt.Sprintf("r-%d", c.step),
				Type:     "function",
				Function: ToolFunction{Name: "read_file", Arguments: `{"path":"a.txt"}`},
			}},
		}, nil
	default:
		return ChatResult{Text: "Edited and verified a.txt"}, nil
	}
}

func TestRunnerResetsDuplicateCountAfterFileMutation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("initial"), 0o600); err != nil {
		t.Fatal(err)
	}
	client := &readEditReadClient{}
	res, err := Run(context.Background(), RunOptions{
		SessionID:   "sess-mut-reset",
		Workspace:   dir,
		JournalPath: filepath.Join(dir, "session.jsonl"),
		Client:      client,
		InitialUser: "Edit a.txt",
		Snapshot: TaskSnapshot{
			Endpoint: EndpointConfig{Model: "qwen-test"},
			Agent:    AgentConfig{ID: "la-test", MaxSteps: 10, Effort: "low"},
		},
	})
	if err != nil || !res.Completed {
		t.Fatalf("expected clean completion after mutation reset, res=%+v err=%v", res, err)
	}
	if res.Steps != 6 || res.FinalText != "Edited and verified a.txt" {
		t.Fatalf("unexpected result: steps=%d final=%q", res.Steps, res.FinalText)
	}
}

type rejectedToolClient struct {
	calls int
}

func (c *rejectedToolClient) ListModels(_ context.Context) ([]string, error) {
	return []string{"qwen-test"}, nil
}

func (c *rejectedToolClient) StreamChat(_ context.Context, req ChatRequest, _ StreamCallbacks) (ChatResult, error) {
	c.calls++
	if len(req.Tools) == 0 {
		return ChatResult{Text: "Не удалось вызвать инструмент, отвечаю напрямую."}, nil
	}
	return ChatResult{
		ToolCalls: []ToolCall{{
			ID:       fmt.Sprintf("bad-%d", c.calls),
			Type:     "function",
			Function: ToolFunction{Name: "nonexistent_tool", Arguments: `{}`},
		}},
	}, nil
}

func TestRunnerStopsRepeatedRejectedToolCallsGracefully(t *testing.T) {
	dir := t.TempDir()
	client := &rejectedToolClient{}
	res, err := Run(context.Background(), RunOptions{
		SessionID:   "sess-bad-tool",
		Workspace:   dir,
		JournalPath: filepath.Join(dir, "session.jsonl"),
		Client:      client,
		InitialUser: "Do something",
		Snapshot: TaskSnapshot{
			Endpoint: EndpointConfig{Model: "qwen-test"},
			Agent:    AgentConfig{ID: "la-test", MaxSteps: 20},
		},
	})
	if err != nil || !res.Completed {
		t.Fatalf("expected graceful stop on repeated rejected tools, res=%+v err=%v", res, err)
	}
	if res.Steps != 3 || client.calls != 4 {
		t.Fatalf("expected stop at step 3 (4 LLM calls), got steps=%d calls=%d", res.Steps, client.calls)
	}
	if !strings.Contains(res.FinalText, "отвечаю напрямую") {
		t.Fatalf("unexpected FinalText: %q", res.FinalText)
	}
}

type workerChatPromptSink struct {
	*fakeSink
	available bool
}

func (s workerChatPromptSink) HasProjectChat() bool { return s.available }
func (workerChatPromptSink) ProjectChat(context.Context, json.RawMessage) (json.RawMessage, error) {
	panic("building the prompt must never send a chat message")
}

func TestWorkerProjectChatPrompt(t *testing.T) {
	sink := workerChatPromptSink{&fakeSink{}, true}
	for _, tc := range []struct {
		opts                 RunOptions
		wantPrompt, wantTool bool
	}{
		{RunOptions{Sink: sink}, true, true},
		{RunOptions{Sink: workerChatPromptSink{&fakeSink{}, false}}, false, false},
		{RunOptions{Sink: sink, Messenger: true}, false, true},
		{RunOptions{Sink: sink, Benchmark: true}, false, true},
		{RunOptions{Sink: sink, OwnerChat: true}, false, true},
	} {
		prompt := buildSystemPrompt(tc.opts, ProfileForEffort("medium", 0, 0), "")
		if strings.Contains(prompt, adapters.ProjectChatTool) != tc.wantPrompt || strings.Contains(prompt, adapters.BuiltinProjectChatInstructions) != tc.wantPrompt {
			t.Fatalf("incorrect worker chat guidance: %s", prompt)
		}
		if tc.wantPrompt {
			for _, field := range []string{"op_id", "reply_to", "through"} {
				if strings.Contains(prompt, field) {
					t.Errorf("worker startup repeats project_chat argument %q", field)
				}
			}
			for _, policy := range []string{"No progress diary", "check-in hold", "If chat is unavailable"} {
				if !strings.Contains(prompt, policy) {
					t.Errorf("missing worker coordination policy %q", policy)
				}
			}
		}
		box := NewToolbox("", false, false, tc.opts.Messenger, tc.opts.Sink, time.Minute)
		var listed bool
		for _, tool := range box.Definitions() {
			if tool.Function.Name == adapters.ProjectChatTool {
				listed = true
				if tool.Function.Description != adapters.ProjectChatDescription || string(tool.Function.Parameters) != adapters.ProjectChatSchema {
					t.Fatal("tool definition must use the standalone chat guidance")
				}
			}
		}
		if listed != tc.wantTool {
			t.Fatal("unexpected project chat tool availability")
		}
	}
}

func TestBuildSystemPromptIncludesUniversalWorkerRules(t *testing.T) {
	workerPrompt := BuildSystemPrompt(RunOptions{
		Workspace: t.TempDir(),
	}, ProfileForEffort("medium", 0, 0))
	for _, want := range []string{
		"AGENTS.md",
		"Docs/",
		"max 4 attached images",
		"never only stdout",
		"never commit or revert unrelated or unknown working-tree changes",
		"read large files selectively",
		"stop and call ask",
	} {
		if !strings.Contains(workerPrompt, want) {
			t.Fatalf("localagent worker prompt lacks %q", want)
		}
	}

	testPrompt := BuildSystemPrompt(RunOptions{
		Workspace: t.TempDir(),
		Messenger: true,
	}, ProfileForEffort("medium", 0, 0))
	if strings.Contains(testPrompt, "VCS hygiene") {
		t.Fatalf("messenger-only test prompt should stay minimal, got: %s", testPrompt)
	}
}

func TestChatErrorsInsideSuccessfulHTTPResponse(t *testing.T) {
	const body = `{"error":{"message":"engine failed"}}`
	for _, tc := range []struct {
		payload string
		decode  func(io.Reader, time.Time, StreamCallbacks) (ChatResult, error)
	}{
		{body, decodeNonStreamingResponse},
		{"data: " + body + "\n\ndata: [DONE]\n\n", decodeSSEStream},
	} {
		if _, err := tc.decode(strings.NewReader(tc.payload), time.Now(), StreamCallbacks{}); err == nil || err.Error() != "engine failed" {
			t.Fatalf("lost model error: %v", err)
		}
	}
}

func TestProbeEndpointChatFailure(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/v1/models" {
					fmt.Fprint(w, `{"data":[{"id":"fixture"}]}`)
					return
				}
				var req ChatRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if failAt == 2 && len(req.Messages) == 2 {
					fmt.Fprint(w, `{"choices":[{"message":{"tool_calls":[{"id":"p","type":"function","function":{"name":"kotel_probe_ping","arguments":"{}"}}]}}]}`)
					return
				}
				http.Error(w, "engine failed", http.StatusServiceUnavailable)
			}))
			defer srv.Close()
			got := ProbeEndpoint(context.Background(), EndpointConfig{BaseURL: srv.URL + "/v1"})
			if got.OK || got.ToolCallingOK || got.SelectedModel != "fixture" || !strings.Contains(got.Error, "engine failed") {
				t.Fatalf("false probe result: %+v", got)
			}
		})
	}
}

func TestNInferRoutesAndModelSelection(t *testing.T) {
	for _, tc := range []struct{ mode, engine, base, want string }{
		{EndpointModeManaged, EngineQwen4Fast, "http://fixture/", "http://fixture/v1"},
		{EndpointModeManaged, EngineQwen4Fast, "http://fixture/v1/", "http://fixture/v1"},
		{EndpointModeNetworkProxy, EngineQwen4Fast, "http://fixture/proxy/peer/ep", "http://fixture/proxy/peer/ep/v1"},
		{EndpointModeRemote, EngineQwen4Fast, "http://fixture/api", "http://fixture/api"},
		{EndpointModeManaged, EngineLlamaCpp, "http://fixture", "http://fixture"},
		{EndpointModeManaged, EngineQwen4Fast, "", ""},
	} {
		c := NewOpenAIClient(EndpointConfig{Mode: tc.mode, Engine: tc.engine, BaseURL: tc.base})
		if c.BaseURL != tc.want {
			t.Errorf("%+v got %q", tc, c.BaseURL)
		}
	}
	for _, tc := range []struct {
		models          []string
		requested, want string
	}{
		{nil, "saved", ""},
		{[]string{"live"}, "saved", "live"},
		{[]string{"a", "b"}, "b", "b"},
		{[]string{"a", "b"}, "saved", ""},
		{[]string{"a", "b"}, "", ""},
	} {
		id, err := selectNInferModel(tc.requested, tc.models)
		if id != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%+v got %q, %v", tc, id, err)
		}
	}
}

func TestPartialReadLiteralSearchAndNoOpEdit(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "file.txt"), []byte("one\ntwo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	box := NewToolbox(ws, false, false, false, nil, 0)
	if out := box.execReadFile(`{"path":"file.txt","end_line":1}`); out.IsError || !strings.Contains(out.Output, "Partial read") || out.Detail != "local:read:1:1:2" {
		t.Fatal(out)
	}
	if out := box.execReadFile(`{"path":"file.txt"}`); out.IsError || strings.Contains(out.Output, "Partial read") || !strings.Contains(out.Output, "2: two") {
		t.Fatal(out)
	}
	if out := box.execEditFile(`{"path":"file.txt","target":"one","replacement":"one"}`); !out.IsError || out.Detail != "" {
		t.Fatal(out)
	}
	if out := box.execGrep(context.Background(), `{"pattern":"t.*","literal":true}`, &scanCounts{}); out.IsError || !strings.Contains(out.Output, "literal to false") {
		t.Fatal(out)
	}
	if out := box.execGrep(context.Background(), `{"pattern":"t.*"}`, &scanCounts{}); out.IsError || !strings.Contains(out.Output, "two") {
		t.Fatal(out)
	}
}

func TestLargeSkillCatalogSharesPaths(t *testing.T) {
	var skills []SkillEntry
	for i := 0; i < 90; i++ {
		name := fmt.Sprintf("entry-%02d", i)
		skills = append(skills, SkillEntry{Name: name, Path: filepath.Join("root", name, "SKILL.md"), Description: strings.Repeat("description ", 18)})
	}
	skills[0].Name = "alias"
	prompt := FormatSkillsPrompt(skills)
	if len(prompt) > 2500 || !strings.Contains(prompt, "alias ("+skills[0].Path+")") || strings.Count(prompt, "root/<name>/SKILL.md") != 1 || prompt != FormatSkillsPrompt(skills) {
		t.Fatal("unstable or incomplete catalog")
	}
	for _, skill := range skills {
		if !strings.Contains(prompt, skill.Name) {
			t.Errorf("missing %s", skill.Name)
		}
	}
	if !strings.Contains(FormatSkillsPrompt(skills[:2]), "description") {
		t.Error("short catalog lost descriptions")
	}
}

func TestToolEventsFollowDurableHistory(t *testing.T) {
	for _, path := range []string{"answer.json", "../blocked.json"} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			root := t.TempDir()
			journalPath := filepath.Join(root, "session.jsonl")
			j, err := OpenJournal(journalPath)
			if err != nil {
				t.Fatal(err)
			}
			write := ToolCall{ID: "submit", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: fmt.Sprintf(`{"path":%q,"content":"{}"}`, path)}}
			client := &scriptedClient{turns: []ChatResult{{ToolCalls: []ToolCall{write}}, {Text: "done"}}}
			var started, ended bool
			opts := RunOptions{Workspace: root, JournalPath: journalPath, InitialUser: "exercise", Benchmark: true, BenchmarkAnswerFile: true, FullAccess: true, Client: client, Snapshot: NewTaskSnapshot(AgentConfig{Model: "mock", MaxSteps: 2}, EndpointConfig{Model: "mock"})}
			opts.Emit = func(e Event) {
				if e.Type != "command_start" && e.Type != "command_end" {
					return
				}
				msgs, pending, err := j.Load()
				if err != nil {
					t.Fatal(err)
				}
				if e.Type == "command_start" {
					started = true
					if pending == nil || pending.CallID != write.ID {
						t.Fatal("missing durable intent before tool execution")
					}
					return
				}
				ended = true
				if pending != nil || len(msgs) == 0 || msgs[len(msgs)-1].Role != "tool" || msgs[len(msgs)-1].ToolCallID != write.ID {
					t.Fatal("completion visible before tool response was recorded")
				}
				if (e.Text == "failed") != (path != "answer.json") {
					t.Fatal("wrong command status")
				}
			}
			if _, err := Run(context.Background(), opts); err != nil || !started || !ended {
				t.Fatalf("tool events missing: %v", err)
			}
		})
	}
}

func TestOwnerPromptKeepsLatestRequestAndRules(t *testing.T) {
	const request = "Проверь формат\nОтветь только числом <42>."
	for _, h := range []string{"kotel", "opencode", "qwen-code"} {
		t.Run(h, func(t *testing.T) {
			sink := &fakeSink{}
			opts := RunOptions{OwnerChat: true, Sink: sink, Snapshot: TaskSnapshot{Agent: AgentConfig{Harness: h}}}
			for _, title := range []string{"Проверь формат", "Проверь ф…", "Custom title"} {
				raw, _ := json.Marshal(map[string]any{"task": request, "title": title, "run": 1, "rules": "No edits", "project": "Fixture", "extra": "retain"})
				sink.taskText = string(raw)
				got, err := opts.readPrompt(true)
				if err != nil || !strings.HasSuffix(got, request) || strings.Count(got, "Проверь") != 1 || strings.Contains(got, "Custom title") != (title == "Custom title") || !strings.Contains(got, "No edits") || !strings.Contains(got, `"project":"Fixture"`) || !strings.Contains(got, "retain") {
					t.Fatal(got, err)
				}
				for _, mode := range []string{"resume", "coordinator", "benchmark", "messenger"} {
					other := opts
					other.OwnerChat = mode != "coordinator"
					other.Messenger = mode == "messenger"
					other.Benchmark = mode == "benchmark"
					got, err := other.readPrompt(mode != "resume")
					if err != nil || !strings.HasSuffix(got, sink.taskText) {
						t.Fatal(mode, got, err)
					}
				}
			}
			for _, brief := range []string{"brief", `{"task":"old","run":2}`, `{"task":"old","run":1,"owner_notes":"new"}`, `{"task":"old","run":1,"follow_up":"new"}`, `{"task":"old","run":1,"held_report":"draft"}`} {
				sink.taskText = brief
				got, err := opts.readPrompt(true)
				if err != nil || !strings.HasSuffix(got, brief) {
					t.Fatal(got, err)
				}
			}
		})
	}
}

func TestFinalDeliveryInstructions(t *testing.T) {
	sink := &fakeSink{}
	work := t.TempDir()
	for _, tc := range []struct {
		name                        string
		owner, benchmark, messenger bool
	}{
		{name: "owner", owner: true}, {name: "worker"},
		{name: "exercise", benchmark: true}, {name: "messages", messenger: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := RunOptions{Workspace: work, OwnerChat: tc.owner, Sink: sink, Benchmark: tc.benchmark, Messenger: tc.messenger}
			ordinary := !tc.benchmark && !tc.messenger
			prompt := buildSystemPrompt(opts, ProfileForEffort("medium", 0, 0), "")
			if strings.Contains(prompt, "Reply directly in chat") != (ordinary && tc.owner) ||
				strings.Contains(prompt, "without a second version in chat") != tc.owner ||
				strings.Contains(prompt, "Do not repeat your report in chat") != (ordinary && !tc.owner) ||
				strings.Contains(prompt, "Unless the user requests only the result") != ordinary ||
				strings.Contains(prompt, "Check it against the request and copy it exactly") != ordinary {
				t.Fatal(prompt)
			}
			if strings.Contains(prompt, "complete answer in report.text") != tc.owner || strings.Contains(prompt, "just the text field") != tc.owner {
				t.Fatal(prompt)
			}
			const request = "Return the names in order."
			for _, h := range ExternalHarnessIDs {
				opts.Snapshot.Agent.Harness = h
				got, err := externalPrompt(opts, nil, request)
				if err != nil || !strings.HasSuffix(got, request) || strings.Contains(got, "all requested results in the final reply") != ordinary || strings.Contains(got, "report.text") {
					t.Fatal(h, got, err)
				}
			}
		})
	}
	tb := NewToolbox(work, false, false, false, sink, time.Second)
	for _, def := range tb.Definitions() {
		if def.Function.Name != "report" {
			continue
		}
		var schema struct {
			Properties map[string]struct{ Description string }
		}
		if err := json.Unmarshal(def.Function.Parameters, &schema); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(schema.Properties["text"].Description, "Complete answer in the requested format") {
			t.Fatal(schema)
		}
		result := tb.execReport(`{"text":"Alpha, Beta, Gamma"}`)
		if !result.Terminal || result.IsError || sink.reported != "Alpha, Beta, Gamma" || sink.tests != "" || sink.changes != "" {
			t.Fatal(result, sink)
		}
		return
	}
	t.Fatal("missing report tool")
}

func TestAcceptedReportCompletesCurrentTurn(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"report only", "", "Saffron, indigo"},
		{"separate full answer", "Saffron first, then indigo.", "Saffron first, then indigo."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			sink := &fakeSink{taskText: "List both colors"}
			client := &scriptedClient{turns: []ChatResult{
				{Text: "Checking the inputs", ToolCalls: []ToolCall{{ID: "read", Type: "function", Function: ToolFunction{Name: "list_files", Arguments: `{}`}}}},
				{Text: tc.text, ToolCalls: []ToolCall{{ID: "send", Type: "function", Function: ToolFunction{Name: "report", Arguments: `{"text":"Saffron, indigo","tests":"Checked both"}`}}}},
			}}
			var completed []string
			result, err := Run(context.Background(), RunOptions{
				Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
				Workspace: work, JournalPath: filepath.Join(work, "session.jsonl"), Client: client, Sink: sink,
				Emit: func(e Event) {
					if e.Type == "completed" {
						completed = append(completed, e.Text)
					}
				},
			})
			if err != nil || !result.Completed || result.Steps != 2 || result.FinalText != tc.want || len(completed) != 1 || completed[0] != tc.want || sink.reported != "Saffron, indigo" || sink.tests != "Checked both" {
				t.Fatal(result, err, completed, sink)
			}
		})
	}
}

func TestExplicitReportImages(t *testing.T) {
	sink := &fakeSink{}
	tb := NewToolbox(t.TempDir(), false, false, false, sink, time.Second)
	res := tb.execReport(`{"text":"Done","files":["private.png"],"images":["out/grid.png"]}`)
	if res.IsError || !res.Terminal || len(sink.images) != 1 || sink.images[0] != "out/grid.png" {
		t.Fatal(res, sink.images)
	}
	tb.MessengerOnly = true
	if r := tb.execReport(`{"text":"attachment","images":["out.png"]}`); !r.IsError || r.Terminal {
		t.Fatal(r)
	}
	for _, text := range []string{"report [file](other.png)", "KOTEL_IMAGES [\"a.png\"]\nexplanation"} {
		if body, paths, err := splitHarnessImages(text); err != nil || len(paths) > 0 || body != text {
			t.Fatal(body, paths, err)
		}
	}
	if body, paths, err := splitHarnessImages("Done\r\nKOTEL_IMAGES [\"out/grid.png\"]\r\n"); err != nil || body != "Done" || len(paths) != 1 || paths[0] != "out/grid.png" {
		t.Fatal(body, paths, err)
	}
	if _, _, err := splitHarnessImages("Done\nKOTEL_IMAGES invalid"); err == nil {
		t.Fatal("accepted invalid attachments")
	}
}

func TestCoordinatorStepLimitIsNotAReport(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	sink := &fakeSink{}
	var end Event
	res, err := Run(context.Background(), RunOptions{Workspace: dir, JournalPath: filepath.Join(dir, "test.jsonl"), Client: &maxStepsFakeClient{}, InitialUser: "Explore repo", Sink: sink, Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "fixture"}, Agent: AgentConfig{ID: "test", MaxSteps: 2}}, Emit: func(e Event) { end = e }})
	if err == nil || res.Completed || res.Failure != "max_steps" || end.Failure != "max_steps" || sink.reported != "" || !strings.Contains(res.FinalText, "лимит шагов (2)") {
		t.Fatal(res, err, end)
	}
}
