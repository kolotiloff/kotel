package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSink struct {
	taskText string
	reported string
	changes  string
	tests    string
	files    []string
	asked    string
}

func (f *fakeSink) ReadTask(includeTask bool) (string, error) {
	return f.taskText, nil
}
func (f *fakeSink) Report(text, changes, tests string, files []string) error {
	f.reported = text
	f.changes = changes
	f.tests = tests
	f.files = files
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
		BaseURL: srv.URL + "/v1",
		APIKey:  "secret-key",
		Model:   "Qwen4-35B-A3B",
		Engine:  EngineQwen4Fast,
	}

	probe := ProbeEndpoint(context.Background(), ep)
	if !probe.OK || !probe.ToolCallingOK || probe.SelectedModel != "Qwen4-35B-A3B" {
		t.Fatalf("expected successful probe with tool calling, got %+v", probe)
	}

	sink := &fakeSink{taskText: "Change 'hello old' to 'hello new' in hello.txt"}
	journalPath := filepath.Join(dir, "run.jsonl")
	res, err := Run(context.Background(), RunOptions{
		SessionID: "sess-dev",
		Snapshot: TaskSnapshot{
			Agent: AgentConfig{
				ID:         "agent-dev",
				Name:       "Qwen — разработчик",
				EndpointID: ep.ID,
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
