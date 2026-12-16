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
