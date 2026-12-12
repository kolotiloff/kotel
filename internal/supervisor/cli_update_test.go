package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCLIUpdateGate(t *testing.T) {
	for _, p := range []string{"codex", ""} {
		if _, reason := reserveCLIUpdate("codex", func() ([]recordedRun, error) { return []recordedRun{{Provider: p}}, nil }); reason != "agent_busy" {
			t.Fatal(reason)
		}
	}
	if _, reason := reserveCLIUpdate("codex", func() ([]recordedRun, error) { return nil, errors.New("unreadable") }); reason != "registry_unavailable" {
		t.Fatal(reason)
	}
	load := func() ([]recordedRun, error) { return []recordedRun{{Provider: "claude"}}, nil }
	release, reason := reserveCLIUpdate("codex", load)
	if reason != "" {
		t.Fatal(reason)
	}
	defer release()
	if _, reason := reserveCLIUpdate("codex", load); reason != "agent_busy" {
		t.Fatal(reason)
	}
	if cliGates["codex"].TryRLock() {
		t.Fatal("concurrent launch during update")
	}
}

func TestCLIUpdateProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	bin := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
[ "$#" = 1 ] || exit 9
case "$1" in
 --version) if [ -f "$0.updated" ]; then echo codex-cli 0.170.0; else echo codex-cli 0.166.0; fi ;;
 update) : > "$0.updated" ;;
 *) exit 8 ;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	before := cliVersion(ctx, "codex", bin)
	if before != "0.166.0" {
		t.Fatal(before)
	}
	if state, _, _ := runCLIUpdate(ctx, "custom", bin, before); state != "failed" {
		t.Fatal("arbitrary provider")
	}
	for _, want := range []string{"updated", "unchanged"} {
		state, after, reason := runCLIUpdate(ctx, "codex", bin, before)
		if state != want || after != "0.170.0" {
			t.Fatal(state, after, reason)
		}
		before = after
	}
	if state, after, reason := runCLIUpdate(ctx, "codex", bin, "1.0.0"); state != "unknown" || after != "0.170.0" || reason != "unverified_update" {
		t.Fatal(state, after, reason)
	}
}

func TestCLIUpdateReleaseComparison(t *testing.T) {
	for _, test := range [][3]string{
		{"0.166.0", "0.170.0", "available"}, {"v1.2.0", "1.1.9", "newer"}, {"b9", "b10", "available"}, {"b10", "b10", "current"}, {"", "1.0.1", "unknown"}, {"dev", "1.2.3", "unknown"}, {"2026.10.10-abcdef0", "2026.10.10-abcdef1", "unknown"},
	} {
		if got := releaseState(test[0], test[1]); got != test[2] {
			t.Fatalf("%v got %s", test, got)
		}
	}
}
