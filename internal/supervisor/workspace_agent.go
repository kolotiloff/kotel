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
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Only advertise a CLI whose empty-environment contract was exercised with
// an isolated provider. Recheck the executable and grants for every step.
func (s *Supervisor) workspaceLauncher(agent core.AgentPresence) ([]string, bool) {
	if agent.Agent != "codex" {
		return nil, false
	}
	shared, err := s.store.ShareCodex()
	if err != nil || !shared {
		return nil, false
	}
	launcher, ok := s.currentLauncher().(TaskLauncher)
	if !ok || !launcher.TasksEnabled() {
		return nil, false
	}
	if accept, err := s.store.NetAccept(); err != nil || !accept {
		return nil, false
	}
	if paused, err := s.store.Paused(); err != nil || paused {
		return nil, false
	}
	if _, pending, err := s.store.PendingUpdate(); err != nil || pending {
		return nil, false
	}
	s.agentAuthentication.RLock()
	check := s.agentAuthentication.agents[agent.Agent]
	s.agentAuthentication.RUnlock()
	if check.version != "0.177.3" || !time.Now().Before(check.expires) || check.cli != agent.CLI || check.environment != agent.Environment || !check.launcher.Current() {
		return nil, false
	}
	return check.launcher.Program, true
}

func (s *Supervisor) handleWorkspaceStep(ctx context.Context, n broker.Network, job broker.ModelProxyJob, fail func(int, string)) {
	var req localagent.ChatRequest
	if job.FromPeer == "" || job.FromPeer == n.Self || job.EndpointID != localagent.CodexWorkspaceEndpoint+n.BrokerID || job.Method != http.MethodPost || job.Subpath != "/chat/completions" || json.Unmarshal(job.Body, &req) != nil || len(req.Messages) == 0 || req.Model == "" {
		fail(400, "Запрос к сетевому агенту отклонён")
		return
	}
	agents, _, err := s.store.Presence()
	if err == nil {
		for _, a := range agents {
			if a.Agent != "codex" || !slices.Contains(a.Models, req.Model) {
				continue
			}
			program, ok := s.workspaceLauncher(a)
			if !ok {
				break
			}
			raw, err := workspaceStep(ctx, program, ProfileEnvironment(os.Environ(), a.Agent, a.Environment), req, job.RequestID)
			if err != nil {
				fail(502, "Codex не подтвердил выполнение шага на компьютере агента")
				return
			}
			reply, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			_ = s.server.StreamModelProxyReply(reply, n, job.RequestID, 200, "application/json", bytes.NewReader(raw))
			return
		}
	}
	fail(403, "Компьютер агента не разрешил использовать эту модель Codex")
}

func workspaceStep(parent context.Context, program, env []string, req localagent.ChatRequest, id string) ([]byte, error) {
	if len(program) == 0 {
		return nil, errors.New("missing agent")
	}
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
	return workspaceReply(req, decision, id)
}

func workspaceReply(req localagent.ChatRequest, d adapters.WorkspaceDecision, id string) ([]byte, error) {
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
	return json.Marshal(map[string]any{"model": req.Model, "choices": []any{map[string]any{"finish_reason": finish, "message": msg}}, "usage": map[string]any{"prompt_tokens": d.Input, "completion_tokens": d.Output, "prompt_tokens_details": map[string]int64{"cached_tokens": d.Cached}}})
}
