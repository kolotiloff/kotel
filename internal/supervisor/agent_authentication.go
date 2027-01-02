package supervisor

import (
	"context"
	"maps"
	"os"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

const agentAuthInterval = time.Minute

type agentAuthentication struct {
	version          string
	embedded         bool
	launcher         cliprobe.Launcher
	cli, environment string
	expires          time.Time
	rechecking       chan struct{} // Only while an inconclusive Antigravity check is being repeated.
}

type agentAuthenticationCache struct {
	sync.RWMutex
	agents             map[string]agentAuthentication
	changedDuringCheck bool
}

func (c *agentAuthenticationCache) confirmed(agent core.AgentPresence, now time.Time) bool {
	c.RLock()
	check := c.agents[agent.Agent]
	c.RUnlock()
	return now.Before(check.expires) && check.cli == agent.CLI && check.environment == agent.Environment && check.launcher.Current()
}

func (s *Supervisor) checkAgentAuthentication(ctx context.Context) {
	ticker := time.NewTicker(agentAuthInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.refreshAgentAuthentication(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.authWake:
		}
	}
}

func (s *Supervisor) refreshAgentAuthentication(ctx context.Context) {
	if _, paired := s.server.Network(); !paired {
		return
	}
	agents, err := s.store.ComputerAgents()
	if err != nil {
		return
	}
	confirmed := make(map[string]agentAuthentication)
	for _, agent := range agents {
		if agent.Paused {
			continue
		}
		if check, ok := s.agentAuthentication.probeRegisteredAuthentication(ctx, agent); ok {
			confirmed[agent.Provider] = check
		}
	}
	if s.agentAuthentication.replace(confirmed, time.Now()) {
		// Initial presence can precede the CLI probes. Publish the new
		// capabilities now instead of waiting for the next periodic report.
		s.server.NotifyPresence()
		s.wakeModelProxy()
	}
}

func (c *agentAuthenticationCache) replace(next map[string]agentAuthentication, now time.Time) bool {
	c.Lock()
	defer c.Unlock()
	unchanged := !c.changedDuringCheck && maps.EqualFunc(c.agents, next, func(old, fresh agentAuthentication) bool {
		return old.cli == fresh.cli && old.environment == fresh.environment &&
			old.version == fresh.version && old.embedded == fresh.embedded && now.Before(old.expires)
	})
	c.agents = next
	c.changedDuringCheck = false
	return !unchanged
}

func supportsPrivateServer(ctx context.Context, cli string) bool {
	launcher, ok := cliprobe.InspectLauncher("antigravity", cli)
	if !ok || !launcher.Executable() {
		return false
	}
	program := launcher.Program
	help := cliprobe.Run(ctx, program[0], "", os.Environ(), append(program[1:], "--help"))
	return launcher.Current() && help.Exit == 0 && help.Failure == "" && adapters.AntigravityWorkspaceFlags(string(help.Stdout)+"\n"+string(help.Stderr))
}

func (c *agentAuthenticationCache) probeRegisteredAuthentication(ctx context.Context, agent core.ComputerAgent) (check agentAuthentication, ok bool) {
	args := cliprobe.AuthenticationArgs(agent.Provider)
	if len(args) == 0 || ctx.Err() != nil {
		return agentAuthentication{}, false
	}
	// One status check serves every running worker. Suspend access while a
	// failed read-only probe is rechecked. Never extend the old confirmation.
	var waiting chan struct{}
	if agent.Provider == "antigravity" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		defer func() {
			if waiting == nil && ok {
				return
			}
			c.Lock()
			defer c.Unlock()
			// Publish a refusal immediately even if other providers are slow.
			if old, found := c.agents[agent.Provider]; found && old.rechecking == waiting {
				c.changedDuringCheck = true
				if ok {
					c.agents[agent.Provider] = check
				} else {
					delete(c.agents, agent.Provider)
				}
			}
			if waiting != nil {
				close(waiting)
			}
		}()
	}
	recheck := func(delay time.Duration) bool {
		if agent.Provider != "antigravity" || ctx.Err() != nil {
			return false
		}
		if waiting == nil {
			c.Lock()
			if _, found := c.agents[agent.Provider]; found {
				waiting = make(chan struct{})
				c.agents[agent.Provider] = agentAuthentication{rechecking: waiting}
			}
			c.Unlock()
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(delay):
			return true
		}
	}
	// An update can replace the launcher between read-only probes.
	// Discard mixed evidence and inspect the new installation once.
	for attempt := 0; attempt < 2; attempt++ {
		launcher, ok := cliprobe.InspectLauncher(agent.Provider, agent.CLI)
		if !ok || !launcher.Executable() || ctx.Err() != nil {
			break
		}
		check, valid := probeLauncherAuthentication(ctx, agent, launcher, args, recheck)
		if launcher.Current() {
			return check, valid
		}
		if agent.Provider != "antigravity" {
			break
		}
	}
	return agentAuthentication{}, false
}

func probeLauncherAuthentication(ctx context.Context, agent core.ComputerAgent, launcher cliprobe.Launcher, args []string, recheck func(time.Duration) bool) (agentAuthentication, bool) {
	dir, err := os.MkdirTemp("", "messenger-auth-status-")
	if err != nil {
		return agentAuthentication{}, false
	}
	defer os.RemoveAll(dir)
	program := launcher.Program
	env := ProfileEnvironment(os.Environ(), agent.Provider, agent.Environment)
	if agent.Provider == "cursor" {
		env = append(env, adapters.CursorProgramEnv(program[0])...)
	}
	version, _ := cliprobe.Version(agent.Provider, cliprobe.Run(ctx, program[0], dir, env, append(program[1:], "--version")))
	if version == "" && launcher.Current() && recheck(250*time.Millisecond) && launcher.Current() {
		version, _ = cliprobe.Version(agent.Provider, cliprobe.Run(ctx, program[0], dir, env, append(program[1:], "--version")))
	}
	if version == "" || !launcher.Current() {
		return agentAuthentication{}, false
	}
	output := cliprobe.Run(ctx, program[0], dir, env, append(program[1:], args...))
	for _, delay := range []time.Duration{250 * time.Millisecond, time.Second} {
		if cliprobe.ParseAuthentication(agent.Provider, output).State != "unknown" || !launcher.Current() || !recheck(delay) || !launcher.Current() {
			break
		}
		output = cliprobe.Run(ctx, program[0], dir, env, append(program[1:], args...))
	}
	if cliprobe.ParseAuthentication(agent.Provider, output).State != "authenticated" || !launcher.Current() {
		return agentAuthentication{}, false
	}
	embedded := false
	if agent.Provider == "antigravity" && adapters.AntigravityEmbedded(version) {
		help := cliprobe.Run(ctx, program[0], dir, env, append(program[1:], "--help"))
		embedded = help.Exit == 0 && help.Failure == "" && adapters.AntigravityWorkspaceFlags(string(help.Stdout)+"\n"+string(help.Stderr))
	}
	return agentAuthentication{version: version, embedded: embedded, cli: agent.CLI, environment: agent.Environment, launcher: launcher, expires: time.Now().Add(2 * agentAuthInterval)}, true
}
