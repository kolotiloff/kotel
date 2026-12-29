package localagent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCommandResultCanBeInspectedAfterFailure(t *testing.T) {
	workspace := t.TempDir()
	var log strings.Builder
	for i := 1; i <= 160; i++ {
		fmt.Fprintf(&log, "diagnostic %03d: expected fixture result %06d\n", i, i*7)
	}
	source := filepath.Join(workspace, "diagnostics.txt")
	if err := os.WriteFile(source, []byte(log.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, box *Toolbox, name string, args any) ToolOutcome {
		t.Helper()
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return box.Execute(t.Context(), ToolCall{Function: ToolFunction{Name: name, Arguments: string(raw)}})
	}
	cmd := "echo run >> attempts; cat diagnostics.txt >&2; exit 17"
	if runtime.GOOS == "windows" {
		cmd = "echo run >> attempts & type diagnostics.txt 1>&2 & exit /b 17"
	}
	box := NewToolbox(workspace, false, true, false, nil, time.Minute)
	command := map[string]string{"command": cmd}
	first := run(t, box, "run_command", command)
	if !first.IsError || first.Detail != "local:exec:17" || !strings.HasPrefix(first.Output, "command exited with error: ") {
		t.Fatalf("lost exit status: %s %q", first.Detail, first.Output)
	}
	if strings.Contains(first.Output, "diagnostic 080") || !strings.Contains(first.Output, "diagnostic 001") || !strings.Contains(first.Output, "diagnostic 160") {
		t.Fatalf("expected just the ends of stderr: %q", first.Output)
	}
	outputRef := regexp.MustCompile(`kotel-output:[[:alnum:]]+`)
	ref := outputRef.FindString(first.Output)
	if ref == "" {
		t.Fatalf("missing output reference in %q", first.Output)
	}

	t.Run("unchanged capture and task isolation", func(t *testing.T) {
		if err := os.Remove(source); err != nil {
			t.Fatal(err)
		}
		read := map[string]any{"path": ref, "start_line": 80, "end_line": 81}
		for _, name := range []string{"write_file", "edit_file"} {
			change := map[string]string{"path": ref}
			if name == "write_file" {
				change["content"] = "replacement"
			} else {
				change["target"], change["replacement"] = "diagnostic", "replacement"
			}
			if out := run(t, box, name, change); !out.IsError {
				t.Fatalf("%s accepted a command result", name)
			}
		}
		got := run(t, box, "read_file", read)
		if got.IsError || !strings.Contains(got.Output, "diagnostic 080: expected fixture result 000560") || !strings.Contains(got.Output, "diagnostic 081: expected fixture result 000567") || strings.Contains(got.Output, "diagnostic 079") || strings.Contains(got.Output, "diagnostic 082") {
			t.Fatalf("incorrect range of captured stderr: %q", got.Output)
		}
		// Different worker, even in the same project folder.
		other := NewToolbox(workspace, false, true, false, nil, time.Minute)
		if out := run(t, other, "read_file", read); !out.IsError || strings.Contains(out.Output, "expected fixture result") {
			t.Fatalf("another worker read command output: %q", out.Output)
		}
		marker, err := os.ReadFile(filepath.Join(workspace, "attempts"))
		if err != nil || strings.TrimSpace(string(marker)) != "run" {
			t.Fatalf("expected one command execution: %q, %v", marker, err)
		}
	})

	t.Run("timeout preserves already captured output", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("uses POSIX exec to wait after flushing stdout")
		}
		if err := os.WriteFile(source, []byte(log.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		result := run(t, box, "run_command", map[string]any{
			"command": "echo run >> timed-attempts; cat diagnostics.txt; exec sleep 15", "timeout_seconds": 1,
		})
		if !result.IsError || !result.commandTimedOut() || !strings.HasPrefix(result.Output, "Command timed out after ") {
			t.Fatalf("lost timeout status: %s %q", result.Detail, result.Output)
		}
		timedRef := outputRef.FindString(result.Output)
		got := run(t, box, "read_file", map[string]any{"path": timedRef, "start_line": 80, "end_line": 80})
		marker, err := os.ReadFile(filepath.Join(workspace, "timed-attempts"))
		if got.IsError || !strings.Contains(got.Output, "diagnostic 080") || strings.Contains(got.Output, "diagnostic 081") || err != nil || strings.TrimSpace(string(marker)) != "run" {
			t.Fatalf("partial output after timeout: %q, marker %q, %v", got.Output, marker, err)
		}
	})

	t.Run("same failure still advances the loop guard", func(t *testing.T) {
		if err := os.WriteFile(source, []byte(log.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		var streak toolFailureStreak
		streak.observe(1, "run_command", first)
		second := run(t, box, "run_command", command)
		if !streak.observe(2, "run_command", second) || streak.turns != 2 {
			t.Fatalf("two identical failures counted as %d", streak.turns)
		}
	})
}
