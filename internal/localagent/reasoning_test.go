package localagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestIndependentReasoningAndWork(t *testing.T) {
	ep := EndpointConfig{ID: "ep", Model: "mock-model", ReasoningLevels: "low,xhigh", EffortPresets: DefaultEffortPresets()}
	ag := AgentConfig{ID: "a", EndpointID: ep.ID, Effort: "high", MaxSteps: 17, StepTimeoutS: 65, Checks: "diff"}
	for _, level := range []string{"low", "xhigh", "", "unavailable"} {
		ag.ReasoningEffort = level
		snap := NewTaskSnapshot(ag, ep)
		p := ResolveEffortProfile(snap)
		if p.MaxSteps != 17 || p.StepTimeout != 65*time.Second || p.RequireTests || !p.RequireDiffRev {
			t.Fatal(p)
		}
		mock := &scriptedClient{}
		got, err := Run(context.Background(), RunOptions{Workspace: t.TempDir(), Benchmark: true, Snapshot: snap, Client: mock, InitialUser: "fixture"})
		if err != nil || !got.Completed || len(mock.calls) != 1 {
			t.Fatal(got, err)
		}
		expected := level
		if level == "unavailable" {
			expected = ""
		}
		body, _ := json.Marshal(mock.calls[0])
		if mock.calls[0].ReasoningEffort != expected || strings.Contains(string(body), "reasoning_effort") != (expected != "") {
			t.Fatalf("requested %q got %q", level, mock.calls[0].ReasoningEffort)
		}
	}
	var legacy TaskSnapshot
	if err := json.Unmarshal([]byte(`{"agent":{"effort":"high"},"endpoint":{"id":"existing"}}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if got := ResolveEffortProfile(legacy); got.Effort != "high" || got.MaxSteps != 30 {
		t.Fatal(got)
	}
	if levels, err := NormalizeReasoningLevels(" Low, high, HIGH, xhigh "); err != nil || levels != "low,high,xhigh" {
		t.Fatal(levels, err)
	}
	for _, invalid := range []string{"x]", "a b", "low\nextra", strings.Repeat("a", 33)} {
		if _, err := NormalizeReasoningLevels(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
}

func TestBoundedReviewNeedsEvidence(t *testing.T) {
	review := newReviewTracker(RunOptions{}, ProfileForEffort("high", 0, 0))
	observe := func(command string, failed bool) {
		data, _ := json.Marshal(map[string]string{"command": command})
		review.ObserveTool("run_command", string(data), ToolOutcome{IsError: failed})
	}
	edit := func() { review.ObserveTool("write_file", `{"path":"code.go"}`, ToolOutcome{}) }
	edit()
	for _, command := range []string{"pwd", "git status", "echo git diff", "ls", "cat tests.go", "echo go test"} {
		observe(command, false)
	}
	observe("go test ./...", true)
	if prompt, ok := review.NeedsVerification(); !ok || !strings.Contains(prompt, "git diff") || !strings.Contains(prompt, "project tests") {
		t.Fatal(prompt)
	}
	if _, ok := review.NeedsVerification(); ok {
		t.Fatal("duplicate reminder")
	}
	observe("bash scripts/check.sh", false)
	if prompt, ok := review.NeedsVerification(); !ok || !strings.Contains(prompt, "git diff") || strings.Contains(prompt, "project tests") {
		t.Fatal(prompt)
	}
	edit()
	if _, ok := review.NeedsVerification(); ok {
		t.Fatal("exceeded review budget")
	}
	review = newReviewTracker(RunOptions{}, ProfileForEffort("high", 0, 0))
	edit()
	observe("go test ./... && git diff", false)
	if prompt, ok := review.NeedsVerification(); ok {
		t.Fatal(prompt)
	}
	edit()
	if _, ok := review.NeedsVerification(); !ok {
		t.Fatal("new edit needs fresh evidence")
	}
}

func TestCompactionAndWrapUpUsage(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "readme"), []byte(strings.Repeat("файл", 500)), 0600); err != nil {
		t.Fatal(err)
	}
	var telemetry *TaskTelemetry
	emit := func(ev Event) {
		if ev.Telemetry != nil {
			telemetry = ev.Telemetry
		}
	}
	mock := &scriptedClient{}
	for _, name := range []string{"readme", "./readme", "readme"} {
		mock.turns = append(mock.turns, ChatResult{ToolCalls: []ToolCall{{ID: "read", Type: "function", Function: ToolFunction{Name: "read_file", Arguments: `{"path":"` + name + `"}`}}}, Usage: UsageMetrics{PromptTokens: 8000, CompletionTokens: 10}})
	}
	mock.turns = append(mock.turns, ChatResult{Text: "Summary", Usage: UsageMetrics{PromptTokens: 117, CachedTokens: 38, CompletionTokens: 7}}, ChatResult{Text: "Done", Usage: UsageMetrics{PromptTokens: 300, CompletionTokens: 4}})
	snap := NewTaskSnapshot(AgentConfig{ID: "a", MaxSteps: 4}, EndpointConfig{Model: "mock-model", ContextWindow: 8192})
	res, err := Run(context.Background(), RunOptions{InitialUser: "read", Workspace: ws, Client: mock, Snapshot: snap, Emit: emit, Benchmark: true})
	if err != nil || res.Compactions != 1 || res.Steps != 4 || res.Usage.PromptTokens != 24417 || res.Usage.CompletionTokens != 41 || res.Usage.CachedTokens != 38 || telemetry == nil || telemetry.Calls != 5 || telemetry.RunSteps != 4 || telemetry.PromptTokens != 24417 || telemetry.ContextUsed != 304 || telemetry.Steps[3].Action != "Сжатие истории" {
		t.Fatal(err, res, telemetry)
	}
	snap.Agent.MaxSteps = 1
	mock = &scriptedClient{turns: mock.turns[:1]}
	res, err = Run(context.Background(), RunOptions{InitialUser: "read", Workspace: t.TempDir(), Client: mock, Snapshot: snap, Emit: emit, SkillRoots: []string{ws}})
	if err != nil || res.Steps != 1 || len(mock.calls) != 2 || len(mock.calls[1].Tools) != 0 || telemetry.Calls != 2 || telemetry.RunSteps != 1 || telemetry.StepLimit != 1 || telemetry.PromptTokens != 8100 || telemetry.OutputTokens != 20 {
		t.Fatal(err, res, telemetry)
	}
	for _, str := range []string{strings.Repeat("э", 105), strings.Repeat("文", 87)} {
		for i := 0; i <= len(str); i++ {
			if s := compactPrefix(str, i); !utf8.ValidString(s) || len(s) > i {
				t.Fatal(i)
			}
		}
	}
}

func TestJournalResumeUsesOneHistoryAndAllCalls(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "saved.jsonl")
	j, err := OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	// Older entries use the same JSON lines, with separately written metrics.
	if err := os.WriteFile(path, []byte(`{"kind":"message","message":{"role":"user","content":"old"}}
{"kind":"step_telemetry","step_telemetry":{"step":1,"prompt_tokens":50,"cached_tokens":10,"output_tokens":5,"tokens_per_sec":30}}
`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := j.RecordIntent("edit1", "edit_file", "{}"); err != nil {
		t.Fatal(err)
	}
	if err := j.RecordCompaction([]Message{{Role: "system", Content: "current"}}); err != nil {
		t.Fatal(err)
	}
	client := &scriptedClient{}
	var last *TaskTelemetry
	opts := RunOptions{Workspace: root, Benchmark: true, InitialUser: "next", JournalPath: path, Client: client, Snapshot: NewTaskSnapshot(AgentConfig{}, EndpointConfig{Model: "mock"}), Emit: func(e Event) {
		if e.Telemetry != nil {
			last = e.Telemetry
		}
	}}
	if res, err := Run(context.Background(), opts); err == nil || res.Failure != "uncertain_tool_outcome" || len(client.calls) != 0 {
		t.Fatal(res, err)
	}
	if err := j.RecordResult("edit1", "edit_file", "ok", ""); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		res, err := Run(context.Background(), opts)
		if err != nil || !res.Completed || res.Usage.PromptTokens != 100 || last == nil || last.PromptTokens != int64(50+i*100) || last.OutputTokens != int64(5+i*10) || last.Calls != i+1 || last.AvgTokensPerSec != 30 {
			t.Fatal(res, err, last)
		}
	}
	msgs, steps, u, err := j.restore()
	if err != nil || u != nil || len(steps) != 3 || len(msgs) != 5 || msgs[0].Content != "current" || msgs[4].Content != "DONE" {
		t.Fatal(err, u, len(steps), len(msgs))
	}
	// A record the reader could never restore must not poison the file.
	if err := j.AppendMessage(Message{Role: "user", Content: strings.Repeat("a", maxJournalRecord)}); err == nil {
		t.Fatal("unreadable entry written")
	}
	if m, _, err := j.Load(); err != nil || len(m) != 5 {
		t.Fatal(err, len(m))
	}
	if err := os.WriteFile(path, []byte(`{"kind":"intent"`), 0600); err != nil {
		t.Fatal(err)
	}
	if res, err := Run(context.Background(), opts); err == nil || res.Failure != "journal_error" || len(client.calls) != 2 {
		t.Fatal(res, err)
	}
}

func TestLocalChatEmptyTurnCannotCompleteFromPreamble(t *testing.T) {
	client := &scriptedClient{turns: []ChatResult{
		{Text: "I will inspect this", ToolCalls: []ToolCall{{ID: "read", Type: "function", Function: ToolFunction{Name: "list_dir", Arguments: `{"path":"."}`}}}},
		{Text: " "},
	}}
	root := t.TempDir()
	res, err := Run(context.Background(), RunOptions{Client: client, Workspace: root, OwnerChat: true, InitialUser: "inspect", SkillRoots: []string{root}, Snapshot: NewTaskSnapshot(AgentConfig{MaxSteps: 2}, EndpointConfig{Model: "fixture"})})
	if err == nil || res.Completed || res.Failure != "empty_answer" || len(client.calls) != 2 {
		t.Fatal(res, err)
	}
}

func TestReviewKeepsFailedChecksAfterSuccessfulCommand(t *testing.T) {
	review := newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
	edit := func() { review.ObserveTool("write_file", `{"path":"app.go"}`, ToolOutcome{}) }
	command := func(text string, failed bool) {
		args, _ := json.Marshal(map[string]string{"command": text})
		outcome := ToolOutcome{Detail: "local:exec:0"}
		if failed {
			outcome = ToolOutcome{Detail: "local:exec:1", IsError: true, Output: "PRIVATE"}
		}
		review.ObserveTool("run_command", string(args), outcome)
	}
	edit()
	command("go test ./...", false)
	command("go build ./...", true)
	command("go test ./...", false)
	if _, ok := review.needsAnotherStep(10, 10); ok {
		t.Fatal("exceeded step limit")
	}
	prompt, ok := review.needsAnotherStep(8, 10)
	if !ok || !strings.Contains(prompt, "failed") || strings.Contains(prompt, "PRIVATE") {
		t.Fatal(prompt)
	}
	if _, ok = review.NeedsVerification(); ok {
		t.Fatal("unbounded reminder")
	}

	review = newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
	edit()
	command("go build ./...", true)
	command("go build ./...", false)
	command("echo test", true)
	for _, detail := range []string{"local:exec:0", "local:exec:unknown", "1", "denied"} {
		review.ObserveTool("run_command", `{"command":"go vet && go test"}`, ToolOutcome{Detail: detail, IsError: true})
	}
	if msg, ok := review.NeedsVerification(); ok {
		t.Fatal(msg)
	}
	command("go test ./...", true)
	edit()
	command("go test ./...", false)
	if msg, ok := review.NeedsVerification(); ok {
		t.Fatal(msg)
	}

	// A missing exit is distinct from both a known failure and a
	// successful check. Preserve it even when a different check passes.
	review.ObserveTool("run_command", `{"command":"go vet && go test"}`, ToolOutcome{Detail: "local:exec:-1", IsError: true})
	if len(review.failedChecks) != 0 {
		t.Fatal("unknown exit was counted as a failed check")
	}
	command("go test ./...", true)
	review.ObserveTool("run_command", `{"command":"go test ./extra"}`, ToolOutcome{Detail: "local:command_timeout:1", IsError: true})
	command("go build ./...", false)
	if msg, ok := review.NeedsVerification(); !ok || !strings.Contains(msg, "failed verification") || !strings.Contains(msg, "no confirmed exit code") || !strings.Contains(msg, "timed out") {
		t.Fatal(msg)
	}
	edit()
	if review.unknownExit || review.timedOutCheck || len(review.failedChecks) != 0 {
		t.Fatal("a real edit must start a fresh verification")
	}
}

type interruptedReview struct{ scriptedClient }

func (c *interruptedReview) StreamChat(ctx context.Context, req ChatRequest, cb StreamCallbacks) (ChatResult, error) {
	if len(c.calls) == len(c.turns) {
		return ChatResult{}, os.ErrDeadlineExceeded
	}
	return c.scriptedClient.StreamChat(ctx, req, cb)
}

func TestInterruptedReviewRetainsCounters(t *testing.T) {
	root := t.TempDir()
	client := &interruptedReview{scriptedClient{turns: []ChatResult{
		{ToolCalls: []ToolCall{{ID: "write", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"value.txt","content":"37"}`}}}},
		{ToolCalls: []ToolCall{{ID: "read", Type: "function", Function: ToolFunction{Name: "read_file", Arguments: `{"path":"value.txt"}`}}}},
		{Text: "draft", Usage: UsageMetrics{PromptTokens: 8000}},
		{Text: "File saved", Usage: UsageMetrics{PromptTokens: 100}},
	}}}
	result, err := Run(t.Context(), RunOptions{
		Workspace: root, SkillRoots: []string{root}, Client: client,
		Snapshot:    NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model", ContextWindow: 8192}),
		InitialUser: "Save a file", OwnerChat: true,
	})
	if err == nil || result.Completed || result.Failure != "provider_error" || result.Steps != 4 || result.Compactions != 1 || result.ReviewReminders != 1 || result.Usage.PromptTokens != 8100 {
		t.Fatalf("lost review or compaction after interruption: %+v %v", result, err)
	}
}

func TestCompactionRetainsSummaryEnd(t *testing.T) {
	long := "initial requirement\n" + strings.Repeat("履歴📝", 510) + "\nlast check failed"
	short := strings.Repeat("文", 1000)
	client := &scriptedClient{turns: []ChatResult{{Text: long}, {Text: short}}}
	got, _ := summarizeMiddle(t.Context(), client, "mock-model", nil, "")
	if !utf8.ValidString(got) || len(got) > 3000 || !strings.HasPrefix(got, "initial requirement") || !strings.HasSuffix(got, "last check failed") || !strings.Contains(got, "omitted") {
		t.Fatalf("summary lost evidence or exceeded budget: %d bytes", len(got))
	}
	again := buildCompactionTranscript([]Message{{Role: "user", Content: "<compacted_history>\n" + got + "\n</compacted_history>"}}, 12000)
	if !utf8.ValidString(again) || len(again) > 610 || !strings.Contains(again, "initial requirement") || !strings.Contains(again, "last check failed") {
		t.Fatal("lost prior summary during the next compaction")
	}
	if got, _ := summarizeMiddle(t.Context(), client, "mock-model", nil, ""); got != short {
		t.Fatal("changed a summary that fits")
	}
}
