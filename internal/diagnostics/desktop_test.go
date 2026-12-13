package diagnostics

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDesktopCandidatesArePassiveAndPreservePATHChoice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX program names and paths")
	}
	dir := t.TempDir()
	for _, name := range []string{"claude", "codex", "agent"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("this file must never be executed"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	r := Report{Agents: []Agent{
		{Provider: "claude", CLI: CLI{State: "not_found", Identity: "not_checked", Version: "not_checked"}},
		{Provider: "codex", CLI: CLI{State: "candidate_found", Path: "/chosen/codex", Source: "PATH"}},
		{Provider: "cursor", CLI: CLI{State: "not_found"}},
	}}
	r = desktopCandidates(r, []string{"relative", dir})
	if r.Agents[0].CLI.Path != filepath.Join(dir, "claude") || r.Agents[0].CLI.Identity != "not_checked" || r.Agents[1].CLI.Path != "/chosen/codex" || r.Agents[2].CLI.Command != "agent" || r.ProbeCLIStarts != 0 {
		t.Fatalf("bad discovery %+v", r)
	}
}

func TestDesktopCustomInstallDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	custom := filepath.Join(dir, "my tools")
	t.Setenv("CODEX_INSTALL_DIR", custom)
	if err := os.Mkdir(custom, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(custom, "codex"+exeSuffix())
	if err := os.WriteFile(path, []byte("never run"), 0700); err != nil {
		t.Fatal(err)
	}
	got := CollectDesktop(context.Background(), dir).Agents[1]
	if got.CLI.Path != path || got.CLI.Command != "codex" {
		t.Fatalf("unexpected discovery: %+v", got.CLI)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if CollectDesktop(context.Background(), dir).Agents[1].CLI.Path == path {
		t.Fatal("removed candidate returned")
	}
}
