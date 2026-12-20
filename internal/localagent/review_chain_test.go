package localagent

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func TestReviewDoesNotCreditMaskedChecks(t *testing.T) {
	type scenario struct {
		command     string
		check, diff bool
	}
	cases := []scenario{
		{"go test ./... && git diff --stat", true, true},
		{"go test ./... || echo ignored", false, false},
		{"go test ./... | head", false, false},
		{"go test ./...\necho done", false, false},
		{"go test ./... & echo done", false, false},
		{"python3 -B check.py; echo done", false, false},
		{"git diff || echo ignored", false, false},
		{"echo \"ok && go test ./... && git diff \"", false, false},
		{"go test ./... 2>&1", true, false},
		{"python3 -B check.py && python3 -B -c \"import x; x.verify()\"", true, false},
	}
	if runtime.GOOS != "windows" {
		cases = append(cases, []scenario{
			{"echo done # ignored && go test ./...", false, false},
			{"echo 'ok && go test ./... && git diff '", false, false},
			{"python3 -B check.py && python3 -B - <<'PY'\na=1; assert a\nPY\n", true, false},
			{"python3 -B check.py && python3 -B - <<'PY'\nassert False\nPY\necho done", false, false},
			{"cat <<'PY'\necho hello && go test ./...\nPY", false, false},
		}...)
	}
	for _, c := range cases {
		t.Run(c.command, func(t *testing.T) {
			r := newReviewTracker(RunOptions{}, ProfileForEffort("high", 0, 0))
			r.ObserveTool("write_file", `{"path":"code.go"}`, ToolOutcome{})
			args, _ := json.Marshal(commandInput{Command: c.command})
			r.ObserveTool("run_command", string(args), ToolOutcome{Detail: "local:exec:0"})
			if r.ranCheckAfter != c.check || r.ranDiffAfter != c.diff {
				t.Fatalf("credited checks=%t diff=%t, want %t %t", r.ranCheckAfter, r.ranDiffAfter, c.check, c.diff)
			}
		})
	}
}

func TestMaskedExitKeepsReviewPending(t *testing.T) {
	r := newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
	r.ObserveTool("edit_file", `{"path":"check.py"}`, ToolOutcome{})
	args := `{"command":"python3 check.py || echo ignored"}`
	r.ObserveTool("run_command", args, ToolOutcome{Detail: "local:exec:1", IsError: true})
	r.ObserveTool("run_command", args, ToolOutcome{Detail: "local:exec:0", Output: "ok"})
	if len(r.failedChecks) != 1 || r.ranCheckAfter {
		t.Fatal("ambiguous exit cleared a failure")
	}
	if _, ok := r.NeedsVerification(); !ok {
		t.Fatal("missing review reminder")
	}
	if _, ok := r.NeedsVerification(); ok {
		t.Fatal("duplicate reminder")
	}
}

func TestReviewRetainsTimedOutCheck(t *testing.T) {
	r := newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
	edit := func() { r.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{}) }
	passed := ToolOutcome{Detail: "local:exec:0"}
	timeout := ToolOutcome{IsError: true, Detail: "local:command_timeout:30", Output: "PRIVATE"}
	edit()
	r.ObserveTool("run_command", `{"command":"go build ./..."}`, passed)
	r.ObserveTool("run_command", `{"command":"go test ./...","stdin":"PRIVATE"}`, timeout)
	r.ObserveTool("run_command", `{"command":"go build ./..."}`, passed)
	if _, ok := r.needsAnotherStep(10, 10); ok {
		t.Fatal("no steps left")
	}
	msg, ok := r.needsAnotherStep(8, 10)
	if !ok || !strings.Contains(msg, "timed out") || strings.Contains(msg, "PRIVATE") || len(r.failedChecks) != 0 {
		t.Fatalf("missing timeout evidence or leaked details: %q", msg)
	}
	if _, ok := r.NeedsVerification(); ok {
		t.Fatal("repeated review")
	}

	r = newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
	edit()
	r.ObserveTool("run_command", `{"command":"go test ./..."}`, timeout)
	edit()
	r.ObserveTool("run_command", `{"command":"go test ./..."}`, passed)
	r.ObserveTool("run_command", `{"command":"echo 'demo && go test ./...'"}`, timeout)
	if msg, ok := r.NeedsVerification(); ok {
		t.Fatalf("unexpected reminder after edit and successful verification: %q", msg)
	}
}

func TestReviewRetainsInterruptedWrappedCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX status print")
	}
	for _, detail := range []string{"local:exec:-1", "local:command_timeout:30"} {
		for _, cmd := range []string{"go test ./...; echo $?", "go test ./...\necho EXIT=$?"} {
			r := newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
			r.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{})
			args, _ := json.Marshal(commandInput{Command: cmd})
			r.ObserveTool("run_command", string(args), ToolOutcome{Detail: detail, IsError: true})
			r.ObserveTool("run_command", `{"command":"go build ./..."}`, ToolOutcome{Detail: "local:exec:0"})
			if _, ok := r.NeedsVerification(); !ok {
				t.Errorf("lost interrupted check %q with %s", cmd, detail)
			}
		}
	}
}
