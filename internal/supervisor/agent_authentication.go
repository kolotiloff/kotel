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
	launcher         cliprobe.Launcher
	cli, environment string
	expires          time.Time
}

type agentAuthenticationCache struct {
	sync.RWMutex
	agents map[string]agentAuthentication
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
		if check, ok := probeRegisteredAuthentication(ctx, agent); ok {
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
	unchanged := maps.EqualFunc(c.agents, next, func(old, fresh agentAuthentication) bool {
		return old.cli == fresh.cli && old.environment == fresh.environment &&
			old.version == fresh.version && now.Before(old.expires)
	})
	c.agents = next
	return !unchanged
}

func probeRegisteredAuthentication(ctx context.Context, agent core.ComputerAgent) (agentAuthentication, bool) {
	args := cliprobe.AuthenticationArgs(agent.Provider)
	if len(args) == 0 || ctx.Err() != nil {
		return agentAuthentication{}, false
	}
	launcher, ok := cliprobe.InspectLauncher(agent.Provider, agent.CLI)
	if !ok || !launcher.Executable() {
		return agentAuthentication{}, false
	}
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
	if version == "" || !launcher.Current() {
		return agentAuthentication{}, false
	}
	output := cliprobe.Run(ctx, program[0], dir, env, append(program[1:], args...))
	if cliprobe.ParseAuthentication(agent.Provider, output).State != "authenticated" || !launcher.Current() {
		return agentAuthentication{}, false
	}
	return agentAuthentication{version: version, cli: agent.CLI, environment: agent.Environment, launcher: launcher, expires: time.Now().Add(2 * agentAuthInterval)}, true
}
