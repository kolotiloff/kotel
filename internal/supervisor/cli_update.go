package supervisor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// Serialize only this provider against new registry reservations. The registry
// remains readable and other providers keep launching during an update.
var cliGates = map[string]*sync.RWMutex{"codex": {}, "claude": {}, "cursor": {}, "antigravity": {}}

func reserveCLIUpdate(provider string, load func() ([]recordedRun, error)) (func(), string) {
	gate := cliGates[provider]
	if gate == nil || !gate.TryLock() {
		return nil, "agent_busy"
	}
	runRegistryMu.Lock()
	runs, err := load()
	runRegistryMu.Unlock()
	if err != nil {
		gate.Unlock()
		return nil, "registry_unavailable"
	}
	for _, run := range runs {
		if run.Provider == provider || run.Provider == "" {
			gate.Unlock()
			return nil, "agent_busy"
		}
	}
	return gate.Unlock, ""
}

func (s *Supervisor) installedCLI(agent string) (string, error) {
	agents, err := s.store.ComputerAgents()
	if err != nil {
		return "", err
	}
	for _, a := range agents {
		if a.Provider == agent {
			// An update must target the registered executable, even if another
			// installation can be discovered on PATH.
			return resolveCLIPath(a.CLI), nil
		}
	}
	return findInstalledAgentCLI(agent), nil
}

func cliProgram(agent, path string) ([]string, []string) {
	env := os.Environ()
	if agent == "cursor" {
		return adapters.CursorProgram(path), append(env, adapters.CursorProgramEnv(path)...)
	}
	return []string{path}, env
}

func cliVersion(ctx context.Context, agent, path string) string {
	if path == "" {
		return ""
	}
	dir, err := os.MkdirTemp("", "kotel-version-*")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(dir)
	program, env := cliProgram(agent, path)
	version, _ := cliprobe.Version(agent, cliprobe.Run(ctx, program[0], dir, env, append(program[1:], "--version")))
	return version
}

func (s *Supervisor) updateInstalledCLI(ctx context.Context, r core.AgentInstallRequest) {
	reply := func(state, version, reason string) { _ = s.store.ReplyAgentInstall(r, state, version, reason) }
	release, reason := reserveCLIUpdate(r.Agent, loadRuns)
	if reason != "" {
		if reason == "agent_busy" {
			reply("busy", "", reason)
		} else {
			reply("unknown", "", reason)
		}
		return
	}
	defer release()
	path, err := s.installedCLI(r.Agent)
	if err != nil {
		reply("failed", "", "version_unavailable")
		return
	}
	if path == "" {
		reply("not_installed", "", "")
		return
	}
	r.PreviousVersion = cliVersion(ctx, r.Agent, path)
	if r.PreviousVersion == "" {
		reply("failed", "", "version_unavailable")
		return
	}
	if err := s.store.ReplyAgentInstall(r, "running", r.PreviousVersion, ""); err != nil {
		return
	}
	state, version, reason := runCLIUpdate(ctx, r.Agent, path, r.PreviousVersion)
	reply(state, version, reason)
	s.notifyWindowChanges()
	if s.server != nil {
		s.server.NotifyPresence()
	}
}

// All four supported native launchers expose the same fixed subcommand. Never
// accept paths, shell fragments, arguments or installer URLs from a peer.
func runCLIUpdate(ctx context.Context, agent, path, before string) (string, string, string) {
	if !core.IsAgentCLI(agent) || !filepath.IsAbs(path) || before == "" {
		return "failed", "", "version_unavailable"
	}
	dir, err := os.MkdirTemp("", "kotel-cli-update-*")
	if err != nil {
		return "failed", "", "update_failed"
	}
	defer os.RemoveAll(dir)
	program, env := cliProgram(agent, path)
	updateCtx, cancel := context.WithTimeout(ctx, agentInstallTimeout)
	defer cancel()
	cmd := exec.Command(program[0], append(program[1:], "update")...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = dir, env, time.Second
	err = platform.RunChildGroup(updateCtx, cmd)
	if updateCtx.Err() != nil {
		return "unknown", "", "timeout_or_cancelled"
	}
	after := cliVersion(ctx, agent, path)
	if err != nil {
		return "failed", after, "update_failed"
	}
	if after == before {
		return "unchanged", after, "no_change"
	}
	if releaseState(before, after) != "available" {
		return "unknown", after, "unverified_update"
	}
	return "updated", after, ""
}
