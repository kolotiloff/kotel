package adapters

import (
	"strings"
	"testing"
)

func TestCodexContextArguments(t *testing.T) {
	const model = "gpt-6.3-astra[effort=ultra]"
	check := func(args []string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		line := strings.Join(args, " ")
		if strings.Count(line, "model_context_window=") != 1 || !strings.Contains(line, "-c model_context_window=872000") || !strings.Contains(line, `model_reasoning_effort="ultra"`) {
			t.Fatal(line)
		}
	}
	s := TaskRunSpec{Provider: "codex", Model: model, CLI: "codex", DB: "db", Messenger: "messenger", Receipt: "receipt", RunID: "run", Profile: ProfileWorker, CodexWindow: 872000}
	for _, resume := range []bool{false, true} {
		if resume {
			s.Resume = true
			s.Session = "fixture-thread"
		}
		check(TaskArgs(s))
		check(CodexTaskServerArgs(s), nil)
	}
	args, err := NativeInvocation("codex", model, t.TempDir(), "messenger", 872000)
	check(args, err)
	if args[len(args)-1] != NativeTaskPrompt {
		t.Fatal("lost native prompt")
	}
	check(BenchmarkArgs("codex", "codex", model, "prompt", 872000))
	s.CodexWindow = 0
	if strings.Contains(strings.Join(CodexTaskServerArgs(s), " "), "model_context_window") {
		t.Fatal("auto must inherit CLI setting")
	}
}
