package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
)

func TestShellStandardInput(t *testing.T) {
	box := NewToolbox(t.TempDir(), false, true, false, nil, 5*time.Second)
	command := "cat"
	if runtime.GOOS == "windows" {
		command = "more"
	}
	data := "literal & | < > $HOME %PATH%\nsecond line\n"
	args, _ := json.Marshal(map[string]string{"command": command, "stdin": data})
	tc := ToolCall{Function: ToolFunction{Name: "run_command", Arguments: string(args)}}
	got := box.Execute(context.Background(), tc)
	if got.IsError || strings.TrimSpace(strings.ReplaceAll(got.Output, "\r", "")) != strings.TrimSpace(data) {
		t.Fatal(got)
	}
	if text := adapters.LocalCommandText("run_command", string(args)); text != "run_command "+command+" [stdin]" {
		t.Fatal(text)
	}
	for _, mode := range []string{"readOnly", "split", "dataset", "messenger"} {
		denied := NewToolbox(t.TempDir(), mode == "readOnly", false, mode == "messenger", nil, time.Second)
		denied.splitWorkspace = mode == "split"
		denied.dataset = mode == "dataset"
		if denied.KnownToolMap()["run_command"] || !denied.Execute(context.Background(), tc).IsError {
			t.Fatal(mode)
		}
	}
}

func TestStdinChangesCheckIdentity(t *testing.T) {
	r := newReviewTracker(RunOptions{}, EffortProfile{RequireTests: true})
	r.ObserveTool("write_file", `{"path":"app.go"}`, ToolOutcome{})
	r.ObserveTool("run_command", `{"command":"go test","stdin":"A"}`, ToolOutcome{IsError: true, Detail: "local:exec:1"})
	r.ObserveTool("run_command", `{"command":"go test","stdin":"B"}`, ToolOutcome{})
	if len(r.failedChecks) != 1 {
		t.Fatal("different input cleared failure")
	}
	r.ObserveTool("run_command", `{"command":"go test","stdin":"A"}`, ToolOutcome{})
	if len(r.failedChecks) != 0 {
		t.Fatal("failed check still present")
	}
}

func TestProgressHints(t *testing.T) {
	var p commandProgress
	for _, step := range []int{1, 1, 1, 2, 3, 4} {
		got := p.observe(step, 50, ToolOutcome{Output: "result"})
		if strings.Contains(got, "same output") != (step == 3) {
			t.Fatal(step, got)
		}
	}
	for _, out := range []ToolOutcome{{Output: "(exit 0, no output)"}, {Output: "fail", IsError: true}, {Output: strings.Repeat("a", maxCommandOutBytes)}} {
		p = commandProgress{}
		for i := 1; i <= 4; i++ {
			if p.observe(i, 50, out) != "" {
				t.Fatal("spurious progress hint")
			}
		}
	}
	p = commandProgress{}
	if p.observe(1, 50, ToolOutcome{Detail: "local:command_timeout:120", IsError: true}) == "" {
		t.Fatal("no timeout guidance")
	}
	if p.observe(47, 50, ToolOutcome{}) == "" || p.observe(47, 50, ToolOutcome{}) != "" {
		t.Fatal("expected one budget hint")
	}
}

func TestCommandFailureHints(t *testing.T) {
	failed := ToolOutcome{IsError: true, Detail: "local:exec:1", Output: "failure"}
	var p commandProgress
	check := func(step int, want bool) {
		t.Helper()
		got := p.observe(step, 30, failed)
		if strings.Contains(got, "Two consecutive") != want {
			t.Fatalf("step %d: got %q, want recovery hint %t", step, got, want)
		}
	}
	check(1, false)
	check(1, false)
	check(2, true)
	check(3, false)
	for _, gap := range []ToolOutcome{
		{Detail: "local:exec:0", Output: "failure"},
		{IsError: true, Detail: "local:command_timeout:30"},
		{IsError: true, Detail: "local:exec:-1"},
		{IsError: true, Detail: "local:exec:?"},
		{IsError: true, Detail: "local:exec:0"},
		{IsError: true},
	} {
		p = commandProgress{}
		check(1, false)
		p.observe(1, 30, gap)
		check(2, false)
		check(3, true)
		p.observe(3, 30, gap)
		check(4, false)
		check(5, true)
	}
	p = commandProgress{}
	check(8, false)
	check(10, false)
	check(11, true)
	p = commandProgress{}
	check(26, false)
	if !strings.Contains(p.observe(27, 30, failed), "Three steps") {
		t.Fatal("expected budget warning first")
	}
}

func TestCommandRecoveryEvidence(t *testing.T) {
	root := t.TempDir()
	log := filepath.Join(t.TempDir(), "journal")
	failed := func(id, code string) ChatResult {
		cmd := ToolFunction{Name: "run_command", Arguments: `{"command":"exit ` + code + `"}`}
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: cmd}}}
	}
	client := &scriptedClient{turns: []ChatResult{failed("first", "7"), failed("second", "8"), {Text: "Stopped after failures."}}}
	var ends []Event
	res, err := Run(context.Background(), RunOptions{
		Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
		OwnerChat: true, FullAccess: true, InitialUser: "Check",
		Workspace: root, JournalPath: log, Client: client, SkillRoots: []string{root},
		Emit: func(e Event) {
			if e.Type == "command_end" {
				ends = append(ends, e)
			}
		},
	})
	if err != nil || !res.Completed || len(client.calls) != 3 || len(ends) != 2 || ends[0].Description != "local:exec:7" || ends[1].Description != "local:exec:8" {
		t.Fatalf("run=%+v err=%v ends=%+v", res, err, ends)
	}
	for i, id := range []string{"first", "second"} {
		msgs := client.calls[i+1].Messages
		last := msgs[len(msgs)-1]
		if last.ToolCallID != id || strings.Contains(last.Content, "Two consecutive") != (i == 1) {
			t.Fatalf("unexpected result %+v", last)
		}
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var e JournalEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		if e.Kind == "tool_result" {
			n++
			if e.Err == "" || e.Err != e.Output || strings.Contains(e.Output, "[Kotel:") {
				t.Fatalf("changed evidence %+v", e)
			}
		}
	}
	if n != 2 {
		t.Fatalf("recorded %d outcomes", n)
	}
}

func TestOrdinaryChatContinuesPastFifty(t *testing.T) {
	root := t.TempDir()
	client := &scriptedClient{}
	for i := 1; i <= 53; i++ {
		name := fmt.Sprintf("case-%d", i)
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		call := ToolCall{ID: name, Type: "function", Function: ToolFunction{Name: "read_file", Arguments: fmt.Sprintf(`{"path":%q}`, name)}}
		client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
	}
	var tel *TaskTelemetry
	snap := NewTaskSnapshot(AgentConfig{MaxSteps: 50}, EndpointConfig{Model: "fixture", EffortPresets: DefaultEffortPresets(), ContextWindow: 262144})
	opts := RunOptions{Workspace: root, OwnerChat: true, InitialUser: "verify", Client: client, Snapshot: snap, SkillRoots: []string{root}, Emit: func(e Event) {
		if e.Telemetry != nil {
			tel = e.Telemetry
		}
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := Run(ctx, opts)
	if err != nil || !res.Completed || res.FinalText != "DONE" || len(client.calls) != 54 || len(client.calls[53].Tools) == 0 || tel == nil || tel.StepLimit != 0 || tel.RunSteps != 54 {
		t.Fatalf("result %+v, error %v, calls %d", res, err, len(client.calls))
	}
}

func TestChatAndBenchmarkStepLimits(t *testing.T) {
	for _, tc := range []struct {
		saved, preset       int
		explicit, benchmark bool
		want                int
	}{
		{0, 0, false, false, 0}, {0, 50, false, false, 0}, {50, 50, false, false, 0}, {50, 50, true, false, 50},
		{1000, 50, false, false, 1000}, {0, 37, false, false, 37}, {0, 37, true, false, 0},
		{0, 50, false, true, 50}, {50, 50, false, true, 50}, {8, 50, true, true, 8},
	} {
		opts := RunOptions{Benchmark: tc.benchmark, Snapshot: NewTaskSnapshot(AgentConfig{MaxSteps: tc.saved, StepLimitSet: tc.explicit}, EndpointConfig{EffortPresets: []EffortPreset{{ID: "medium", MaxSteps: tc.preset}}})}
		if got := opts.stepLimit(ResolveEffortProfile(opts.Snapshot)); got != tc.want {
			t.Errorf("%+v: %d", tc, got)
		}
	}
	checks := newReviewTracker(RunOptions{}, EffortProfile{RequireTests: true})
	checks.ObserveTool("edit_file", `{"path":"x"}`, ToolOutcome{})
	if _, ok := checks.needsAnotherStep(52, 0); !ok {
		t.Fatal("missing verification on unbounded run")
	}
}

func TestWorkerReassessesAfterTimeout(t *testing.T) {
	timeout := ToolOutcome{IsError: true, Detail: "local:command_timeout:30"}
	success := ToolOutcome{Detail: "local:exec:0", Output: "42"}
	p := commandProgress{workerReport: true}
	if p.observe(1, 0, success) != "" || p.observe(2, 0, timeout) == "" {
		t.Fatal("unexpected guidance before recovery")
	}
	for i, result := range []ToolOutcome{
		success, // still in the batch that timed out
		{Detail: "local:exec:1", IsError: true, Output: "42"},
		{Detail: "local:exec:0", Output: "(exit 0, no output)"},
		{Detail: "local:exec:0", Output: strings.Repeat("a", maxCommandOutBytes)},
		{Output: "42"},
	} {
		if hint := p.observe(2+i, 0, result); hint != "" {
			t.Fatalf("premature hint at %d: %q", i, hint)
		}
	}
	if hint := p.observe(7, 0, success); !strings.Contains(hint, "report.text") || !strings.Contains(hint, "report_answer") || strings.Contains(hint, "answer in report.text") || !strings.Contains(hint, "If verification is complete") {
		t.Fatalf("missing worker guidance: %q", hint)
	}
	if hint := p.observe(8, 0, success); hint != "" {
		t.Fatalf("duplicate recovery hint: %q", hint)
	}
	if hint := p.observe(9, 0, success); !strings.Contains(hint, "Three turns") {
		t.Fatalf("lost repeated output detection: %q", hint)
	}
	p = commandProgress{}
	p.observe(1, 30, timeout)
	if hint := p.observe(2, 30, success); hint != "" {
		t.Fatalf("report hint outside a worker: %q", hint)
	}
}

func TestRecoveryHintRespectsBudget(t *testing.T) {
	timeout := ToolOutcome{IsError: true, Detail: "local:command_timeout:1"}
	success := ToolOutcome{Detail: "local:exec:0", Output: "verified"}
	p := commandProgress{workerReport: true}
	p.observe(6, 10, timeout)
	if hint := p.observe(7, 10, success); !strings.Contains(hint, "Three steps") {
		t.Fatalf("lost budget hint: %q", hint)
	}
	if hint := p.observe(8, 10, success); !strings.Contains(hint, "report.text") || !strings.Contains(hint, "report_answer") || strings.Contains(hint, "answer in report.text") {
		t.Fatalf("missing recovery hint after budget warning: %q", hint)
	}
}

func TestMixedVerificationReminder(t *testing.T) {
	const script = "python3 -B - <<'PY'\nassert False\nPY\npython3 -B tests.py"
	const trace = "Traceback (most recent call last):\n  File \"<stdin>\", line 1, in <module>\nAssertionError\nok\n"
	profile := EffortProfile{MaxSteps: 20}
	goodExit := ToolOutcome{Summary: script, Output: trace, Detail: "local:exec:0"}
	hint := func(p *commandProgress, step int, out ToolOutcome) string {
		return p.reminder(step, profile, out, false, 0)
	}
	worker := commandProgress{workerReport: true}
	p := worker
	got := hint(&p, 2, goodExit)
	if runtime.GOOS == "windows" {
		if got != "" {
			t.Fatal("POSIX shell advice on Windows")
		}
		return
	}
	if !strings.Contains(got, "first failing example") || !strings.Contains(got, "independently") || hint(&p, 3, goodExit) != "" {
		t.Fatalf("expected one isolation reminder, got %q", got)
	}
	if got := hint(&commandProgress{}, 2, goodExit); got != "" {
		t.Fatal("unexpected chat reminder", got)
	}
	p = worker
	if got := hint(&p, 17, goodExit); !strings.Contains(got, "Three steps") {
		t.Fatal("step budget lost priority", got)
	}
	for name, out := range map[string]ToolOutcome{
		"interpreter option": {Summary: strings.Replace(script, "-B", "-c", 1), Output: trace, Detail: "local:exec:0"},
		"truncated":          {Summary: script, Output: trace + strings.Repeat("x", maxCommandOutBytes), Detail: "local:exec:0"},
		"no exit":            {Summary: script, Output: trace},
		"failed":             {Summary: script, Output: trace, Detail: "local:exec:1", IsError: true},
		"incomplete":         {Summary: script, Output: "Traceback", Detail: "local:exec:0"},
		"ordinary":           {Summary: script, Output: "ok\n", Detail: "local:exec:0"},
		"example":            {Summary: "cat example.log\npython3 tests.py", Output: trace, Detail: "local:exec:0"},
		"literal":            {Summary: strings.Replace(script, "assert False", "print('Traceback (most recent call last):')", 1), Output: trace, Detail: "local:exec:0"},
		"single":             {Summary: strings.Split(script, "\nPY")[0] + "\nPY", Output: trace, Detail: "local:exec:0"},
		"not a check":        {Summary: strings.Replace(script, "tests.py", "convert.py", 1), Output: trace, Detail: "local:exec:0"},
		"multiple":           {Summary: script + "\necho done", Output: trace, Detail: "local:exec:0"},
	} {
		p = worker
		if got := hint(&p, 1, out); got != "" {
			t.Errorf("%s: spurious hint %q", name, got)
		}
	}
	// Keep the exit and verification evidence independent of advice.
	r := reviewTracker{enabled: true, requireTests: true, dirtySinceEdit: true, maxReminders: 1}
	b, _ := json.Marshal(commandInput{Command: script})
	r.ObserveTool("run_command", string(b), goodExit)
	if r.ranCheckAfter || len(r.failedChecks) != 0 {
		t.Fatal("unexpected verification credit or failure")
	}
}

func TestMixedCheckKeepsShellEvidence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX here-document")
	}
	root := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Stand in for the interpreter so this test needs only the native shell.
	script := `#!/bin/sh
if [ "$1" = - ]; then
 printf '%s\n' 'Traceback (most recent call last):' '  File "<stdin>", line 1, in <module>' AssertionError >&2
 exit 1
fi
echo ok
`
	if err := os.WriteFile(filepath.Join(bin, "python3"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "journal")
	args, _ := json.Marshal(commandInput{Command: "python3 - <<'END'\nassert False\nEND\npython3 tests.py"})
	client := &scriptedClient{turns: []ChatResult{
		{ToolCalls: []ToolCall{{ID: "compound", Type: "function", Function: ToolFunction{Name: "run_command", Arguments: string(args)}}}},
		{ToolCalls: []ToolCall{{ID: "final", Type: "function", Function: ToolFunction{Name: "report", Arguments: `{"text":"Unresolved check"}`}}}},
	}}
	var status string
	_, err := Run(context.Background(), RunOptions{
		Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}}, FullAccess: true, InitialUser: "Check", Workspace: root, JournalPath: log, Client: client, SkillRoots: []string{root}, Sink: &countingReportSink{},
		Emit: func(e Event) {
			if e.Type == "command_end" {
				status = e.Description
			}
		},
	})
	if err != nil || len(client.calls) != 2 || status != "local:exec:0" {
		t.Fatalf("status=%q calls=%d err=%v", status, len(client.calls), err)
	}
	msgs := client.calls[1].Messages
	feedback := msgs[len(msgs)-1].Content
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var e JournalEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		if e.Kind == "tool_result" && e.CallID == "compound" {
			if e.Err != "" || !strings.HasSuffix(e.Output, "AssertionError\nok\n") || !strings.HasPrefix(feedback, e.Output+"\n\n[Kotel: A later command") {
				t.Fatalf("evidence=%+v feedback=%q", e, feedback)
			}
			return
		}
	}
	t.Fatal("missing shell result")
}

func TestInterruptedCommandGuidance(t *testing.T) {
	profile := EffortProfile{MaxSteps: 10}
	for _, tc := range []struct {
		result ToolOutcome
		want   bool
	}{
		{ToolOutcome{IsError: true, Detail: "local:exec:-1"}, true},
		{ToolOutcome{IsError: true, Detail: "local:exec:1", Output: "signal: terminated"}, false},
		{ToolOutcome{Detail: "local:exec:0", Output: "EXIT=143"}, false},
		{ToolOutcome{IsError: true, Detail: "local:stopped"}, false},
		{ToolOutcome{IsError: true, Detail: "local:command_timeout:1"}, false},
	} {
		var p commandProgress
		hint := p.reminder(7, profile, tc.result, false, 0)
		if !strings.Contains(hint, "Three steps") {
			t.Fatalf("lost budget hint for %s: %q", tc.result.Detail, hint)
		}
		for _, part := range []string{"no confirmed exit code", "partial effects", "smaller", "memory", "unresolved"} {
			if strings.Contains(hint, part) != tc.want {
				t.Fatalf("%s: unexpected guidance %q", tc.result.Detail, hint)
			}
		}
	}
}
