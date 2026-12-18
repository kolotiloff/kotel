package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const teamRunEnv = "KOTEL_TEAM_RUN"

type teamRun struct {
	Project, Membership, Provider, Environment string
	Program                                    []string
}

func (s *Supervisor) teamAgentLaunch(t core.Task) (string, error) {
	cat := s.store.TeamCatalog()
	peer := t.TeamProject()
	snap, e := s.store.LocalTaskLaunchSettings(t.ID)
	ep := snap.Endpoint
	if e != nil || peer == "" || !cat.OffersProject(peer, t.Project) || t.FromNetwork || t.FullAccess || t.RequestedAccess != "standard" || t.Folder != "" || ep.ID != localagent.FormatNetworkEndpointID(peer, broker.TeamProjectEndpoint) || ep.Computer != peer || ep.Mode != localagent.EndpointModeNetworkProxy || ep.Engine != t.Provider || ep.APIKey != "" || ep.BaseURL != "" || snap.Agent.ID != "team-project-"+cat.Channel.Self || snap.EffectiveModel() != t.Model || snap.Agent.Harness != "kotel" {
		return "", errors.New("Проект команды недоступен. Проверьте разрешение на компьютере проекта.")
	}
	a, e := s.store.WorkspacePresence(t.Provider)
	program, ok := s.workspaceLauncher(a)
	if e != nil || !ok || !slices.Contains(a.Models, t.Model) {
		return "", errors.New("Проверьте вход в аккаунт агента на этом компьютере.")
	}
	raw, e := json.Marshal(teamRun{t.Project, cat.Channel.Self, t.Provider, a.Environment, program})
	return string(raw), e
}

// RunTeamAgent is called by the reserved local worker. Only its own registered
// CLI sees the task. The workspace sees the current request and file calls.
func RunTeamAgent(ctx context.Context, snap localagent.TaskSnapshot, user, brief string, emit func(localagent.Event)) localagent.NativeReply {
	var run teamRun
	ep := snap.Endpoint
	fail := localagent.NativeReply{Error: "Доступ к проекту команды не подтверждён или отозван."}
	if json.Unmarshal([]byte(os.Getenv(teamRunEnv)), &run) != nil || len(run.Program) == 0 || !broker.IsTeamSource(run.Membership) || snap.Agent.ID != "team-project-"+run.Membership || !strings.HasPrefix(ep.BaseURL, "http://127.0.0.1:") || ep.APIKey == "" {
		return fail
	}
	token := ""
	seq := 0
	exchange := func(parent context.Context, op projectOp) (projectReply, error) {
		var out projectReply
		op.Token, op.Seq = token, seq
		seq++
		raw, err := json.Marshal(op)
		if err != nil {
			return out, err
		}
		reqCtx, stop := context.WithTimeout(parent, 20*time.Second)
		defer stop()
		req, err := http.NewRequestWithContext(reqCtx, "POST", ep.BaseURL+broker.TeamProjectPath, bytes.NewReader(raw))
		if err != nil {
			return out, err
		}
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
		req.Header.Set("X-Kotel-Membership", run.Membership)
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req)
		if err != nil {
			return out, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out) != nil || out.Token == "" || token != "" && out.Token != token {
			return out, core.ErrRejected
		}
		token = out.Token
		return out, nil
	}
	status, err := exchange(ctx, projectOp{Project: run.Project, Text: user})
	if err != nil {
		return fail
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = exchange(closeCtx, projectOp{Close: true})
	}()
	if status.State == "ask" {
		emit(localagent.Event{Type: "command_start", Title: "team", Text: "Ожидание разрешения на работу с проектом"})
		for err == nil && status.State == "ask" {
			select {
			case <-ctx.Done():
				return fail
			case <-time.After(2 * time.Second):
			}
			status, err = exchange(ctx, projectOp{})
		}
		emit(localagent.Event{Type: "command_end", Title: "team", Text: "Ожидание разрешения на работу с проектом"})
	}
	if err != nil || status.State != "allow" {
		return fail
	}
	live, cancel := context.WithCancel(ctx)
	session := &nativeSession{ctx: live, cancel: cancel, model: snap.EffectiveModel(), brief: brief, tools: localagent.TeamTools(), replies: make(chan localagent.NativeReply), results: make(chan localagent.NativeExchange, 1)}
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func() {
		defer close(done)
		out := runNativeAgent(session, core.AgentPresence{Agent: run.Provider, Environment: run.Environment}, run.Program)
		select {
		case session.replies <- out:
		case <-live.Done():
		}
	}()
	keep := time.NewTicker(15 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-live.Done():
			return fail
		case <-keep.C:
			if result, e := exchange(live, projectOp{}); e != nil || result.State != "allow" {
				return fail
			}
		case message := <-session.replies:
			call := message.Call
			if call == nil {
				return message
			}
			text := adapters.LocalCommandText(call.Function.Name, call.Function.Arguments)
			emit(localagent.Event{Type: "command_start", Title: call.ID, Text: text})
			result, e := exchange(live, projectOp{Call: call})
			if e != nil || result.State != "allow" {
				return fail
			}
			end := localagent.Event{Type: "command_end", Title: call.ID, Text: text}
			if result.Failed {
				end.Failure = "tool_error"
			}
			emit(end)
			session.results <- localagent.NativeExchange{ResultID: call.ID, Output: result.Output, Failed: result.Failed}
		}
	}
}
