package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Only advertise a CLI whose empty-environment contract was exercised with
// an isolated provider. Recheck the executable and grants for every step.
func (s *Supervisor) workspaceLauncher(agent core.AgentPresence) ([]string, bool) {
	return s.scopedLauncher(agent, "")
}

func (s *Supervisor) scopedLauncher(agent core.AgentPresence, team string) ([]string, bool) {
	check, ok := s.workspaceAccess(agent, team)
	if !ok || !adapters.WorkspaceVersion(agent.Agent, check.version) || !check.launcher.Current() {
		return nil, false
	}
	if agent.Agent == "antigravity" && adapters.AntigravityEmbedded(check.version) {
		if !check.embedded {
			return nil, false
		}
		return append(slices.Clone(check.launcher.Program), "--no-server"), true
	}
	return check.launcher.Program, true
}

// An existing embedded process never executes the replacement binary.
// Revalidate mutable permissions and login independently of launch flags.
func (s *Supervisor) workspaceAccess(agent core.AgentPresence, team string) (agentAuthentication, bool) {
	if !cloudaccess.Workspace(agent.Agent, team != "") || !core.IsAgentCLI(agent.Agent) {
		return agentAuthentication{}, false
	}
	if l := agent.Limit; l != nil && l.State == "exhausted" {
		reset, err := time.Parse(time.RFC3339, l.ResetsAt)
		if err != nil || time.Now().Before(reset) {
			return agentAuthentication{}, false
		}
	}
	if len(agent.Models) == 0 {
		return agentAuthentication{}, false
	}
	if team != "" {
		if !s.store.ShareTeamCloud(team) {
			return agentAuthentication{}, false
		}
	} else if shared, err := s.store.ShareWorkspaceAgent(agent.Agent); err != nil || !shared {
		return agentAuthentication{}, false
	}
	launcher, ok := s.currentLauncher().(TaskLauncher)
	if !ok || !launcher.TasksEnabled() {
		return agentAuthentication{}, false
	}
	if accept, err := s.store.NetAccept(); err != nil || !accept {
		return agentAuthentication{}, false
	}
	if paused, err := s.store.Paused(); err != nil || paused {
		return agentAuthentication{}, false
	}
	if _, pending, err := s.store.PendingUpdate(); err != nil || pending {
		return agentAuthentication{}, false
	}
	s.agentAuthentication.RLock()
	check := s.agentAuthentication.agents[agent.Agent]
	s.agentAuthentication.RUnlock()
	return check, time.Now().Before(check.expires) && check.cli == agent.CLI && check.environment == agent.Environment
}

func (s *Supervisor) handleWorkspaceStep(ctx context.Context, n broker.Network, job broker.ModelProxyJob, fail func(int, string), team, route string) {
	var req localagent.ChatRequest
	provider := workspaceProvider(job.EndpointID, route)
	if !cloudaccess.Split(provider, team != "") {
		fail(403, "Доступ к агенту закрыт")
		return
	}
	if job.FromPeer == "" || job.FromPeer == n.Self || provider == "" || job.Method != http.MethodPost || job.Subpath != "/chat/completions" || json.Unmarshal(job.Body, &req) != nil || len(req.Messages) == 0 || req.Model == "" {
		fail(400, "Запрос к сетевому агенту отклонён")
		return
	}
	agents, _, err := s.store.Presence()
	if err == nil {
		for _, a := range agents {
			if a.Agent != provider || !slices.Contains(a.Models, req.Model) {
				continue
			}
			program, ok := s.scopedLauncher(a, team)
			if !ok {
				break
			}
			raw, err := workspaceStep(ctx, provider, program, ProfileEnvironment(os.Environ(), a.Agent, a.Environment), req, job.RequestID)
			if err != nil {
				fail(502, adapters.ProviderTitle(provider)+" не подтвердил выполнение шага на компьютере агента")
				return
			}
			if _, ok := s.scopedLauncher(a, team); !ok {
				break
			}
			reply, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			_ = s.replyInference(reply, n, team, job.RequestID, 200, "application/json", bytes.NewReader(raw))
			return
		}
	}
	fail(403, "Компьютер агента не разрешил использовать эту модель")
}

var workspaceProviders = []string{"codex", "antigravity", "cursor", "claude"}

func workspaceProvider(endpoint, broker string) string {
	for _, provider := range workspaceProviders {
		if broker != "" && endpoint == localagent.WorkspaceEndpoint(provider, broker) {
			return provider
		}
	}
	return ""
}

func workspaceStep(parent context.Context, provider string, program, env []string, req localagent.ChatRequest, id string) ([]byte, error) {
	if len(program) == 0 {
		return nil, errors.New("missing agent")
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "kotel-decision-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	prompt, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if provider != "codex" {
		args, input, err := adapters.WorkspaceInvocation(provider, req.Model, dir, string(prompt))
		if err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, program[0], append(slices.Clone(program[1:]), args...)...)
		cmd.Dir = dir
		cmd.Env = env
		if provider == "cursor" {
			cmd.Env = append(slices.Clone(env), adapters.CursorProgramEnv(program[0])...)
		}
		cmd.Stdin = bytes.NewReader(input)
		cmd.WaitDelay = 2 * time.Second
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		defer out.Close()
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		d, parseErr := adapters.WorkspaceOutput(provider, out)
		if parseErr != nil {
			cancel()
		}
		if err := errors.Join(parseErr, cmd.Wait()); err != nil {
			return nil, err
		}
		return workspaceReply(req, d, id, time.Since(started))
	}
	cmd := exec.CommandContext(ctx, program[0], append(slices.Clone(program[1:]), adapters.CodexWorkspaceArgs()...)...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.WaitDelay = 2 * time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	defer out.Close()
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	profile, _ := defaultProfileDir("codex")
	for _, entry := range env {
		if key, path, ok := strings.Cut(entry, "="); ok && strings.EqualFold(key, "CODEX_HOME") && filepath.IsAbs(path) {
			profile = path
		}
	}
	decision, stepErr := adapters.CodexWorkspaceStep(ctx, in, out, dir, profile, buildinfo.Version, req.Model, string(prompt))
	in.Close()
	if stepErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if err = errors.Join(stepErr, waitErr); err != nil {
		return nil, err
	}
	return workspaceReply(req, decision, id, time.Since(started))
}

func workspaceReply(req localagent.ChatRequest, d adapters.WorkspaceDecision, id string, elapsed time.Duration) ([]byte, error) {
	msg := localagent.Message{Role: "assistant", Content: d.Text}
	finish := "stop"
	if d.Tool != "" {
		var args map[string]json.RawMessage
		if !slices.ContainsFunc(req.Tools, func(t localagent.ToolDef) bool { return t.Function.Name == d.Tool }) || json.Unmarshal([]byte(d.Arguments), &args) != nil || args == nil {
			return nil, errors.New("invalid project tool")
		}
		msg.ToolCalls = []localagent.ToolCall{{ID: id, Type: "function", Function: localagent.ToolFunction{Name: d.Tool, Arguments: d.Arguments}}}
		finish = "tool_calls"
	}
	return json.Marshal(map[string]any{"model": req.Model, "choices": []any{map[string]any{"finish_reason": finish, "message": msg}}, "usage": map[string]any{"kotel_agent_ms": elapsed.Milliseconds(), "prompt_tokens": d.Input, "completion_tokens": d.Output, "prompt_tokens_details": map[string]int64{"cached_tokens": d.Cached}}})
}
