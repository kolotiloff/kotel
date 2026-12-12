package cliprobe

import (
	"context"
	"os"
	"path/filepath"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// RegisteredVersion runs only --version, using the same registered executable
// (including the current symlink target or Cursor install) as workers.
func RegisteredVersion(ctx context.Context, store *core.Store, provider string) (version, reason string, err error) {
	agents, err := store.ComputerAgents()
	if err != nil {
		return "", "", err
	}
	for _, a := range agents {
		if a.Provider != provider || a.Paused {
			continue
		}
		version, reason = ExecutableVersion(ctx, provider, a.CLI)
		return version, reason, nil
	}
	return "", "agent_unavailable", nil
}

// ExecutableVersion only accepts a result while the original launcher still
// identifies the file we probed. An uninstall or symlink swap can race --version.
func ExecutableVersion(ctx context.Context, provider, cli string) (string, string) {
	if !filepath.IsAbs(cli) {
		return "", "executable_unavailable"
	}
	before, err := os.Stat(cli)
	if err != nil || !platform.IsExecutable(cli, before) {
		return "", "executable_unavailable"
	}
	dir, err := os.MkdirTemp("", "messenger-version-")
	if err != nil {
		return "", "probe_directory_unavailable"
	}
	defer os.RemoveAll(dir)
	program, env := Program(provider, cli)
	version, reason := Version(provider, Run(ctx, program[0], dir, env, append(program[1:], "--version")))
	if version == "" {
		return "", reason
	}
	after, err := os.Stat(cli)
	if err != nil || !platform.IsExecutable(cli, after) || !os.SameFile(before, after) ||
		before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return "", "executable_unavailable"
	}
	return version, ""
}

// Program selects the same native entry point and environment for version
// probes and explicit CLI updates.
func Program(provider, path string) ([]string, []string) {
	env := os.Environ()
	if provider == "cursor" {
		return adapters.CursorProgram(path), append(env, adapters.CursorProgramEnv(path)...)
	}
	return []string{path}, env
}
