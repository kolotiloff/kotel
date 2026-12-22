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

func TestReviewDistinguishesDiscoveryFromExecution(t *testing.T) {
	for _, tc := range []struct {
		command string
		ran     bool
	}{
		{"go test -list . ./...", false},
		{"go test --list=TestAPI ./...", false},
		{"go test -test.list=TestAPI", false},
		{"go test ./... --test.list .", false},
		{`go test "-list=TestAPI"`, false},
		{`go test -run TestAPI -- --list=foo`, true},
		{"go test -run TestAPI ./... -args --test.list=foo", false},
		{"go test -- --test.list=foo", true},
		{"go test --n ./...", false},
		{"go test -listXYZ", true},
		{"go test -n=false ./...", true},
		{"go test -list= ./...", true},
		{`python3 -m pytest "--collect-only"`, false},
		{"go.exe test ./... -list=TestAPI", false},
		{"go test -n ./...", false},
		{"python3 -m pytest --collect-only -q", false},
		{"pytest --co", false},
		{"npm test --help", false},
		{"npx jest --listTests", false},
		{"make test --dry-run", false},
		{"go test -list . && go test ./...", true},
		{"go test ./... && pytest --collect-only", true},
		{"go test -run TestAPI ./...", true},
		{"pytest -n 2", true},
		{"go test ./... -args -list items", true},
		{"npm test -- --testNamePattern=--help", true},
		{"python3 -B check.py --list-inputs", true},
	} {
		t.Run(tc.command, func(t *testing.T) {
			r := newReviewTracker(RunOptions{}, ProfileForEffort("high", 0, 0))
			r.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{})
			args, _ := json.Marshal(commandInput{Command: tc.command + " && git diff"})
			r.ObserveTool("run_command", string(args), ToolOutcome{Detail: "local:exec:0"})
			prompt, pending := r.NeedsVerification()
			if r.ranCheckAfter != tc.ran || !r.ranDiffAfter || pending == tc.ran ||
				(pending && !strings.Contains(prompt, "project tests")) {
				t.Fatalf("check=%v diff=%v prompt=%q", r.ranCheckAfter, r.ranDiffAfter, prompt)
			}
			if _, again := r.NeedsVerification(); again {
				t.Fatal("duplicate reminder")
			}
		})
	}
}

func TestReviewKeepsUnresolvedCheckAfterDiscovery(t *testing.T) {
	for _, detail := range []string{"local:exec:1", "local:command_timeout:30", "local:exec:-1"} {
		r := newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
		r.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{})
		r.ObserveTool("run_command", `{"command":"go test ./..."}`, ToolOutcome{Detail: detail, IsError: true})
		r.ObserveTool("run_command", `{"command":"go test -list ."}`, ToolOutcome{Detail: "local:exec:0"})
		if _, ok := r.NeedsVerification(); !ok || r.ranCheckAfter {
			t.Fatalf("list command credited after %s", detail)
		}
	}
}
