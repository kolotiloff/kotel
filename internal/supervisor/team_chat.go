package supervisor

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

type chatWindow struct {
	WorkerTitles map[string]string  `json:"workerTitles,omitempty"`
	Local        bool               `json:"local,omitempty"`
	Projects     []core.ChatProject `json:"projects,omitempty"`
	*broker.ChatView
	Outbox []core.ChatEnvelope `json:"outbox,omitempty"`
}

// Only an explicit drawer open can enroll the first device. State polling
// for badges must not create a participant or an extra link request.
func (s *Supervisor) openChat(ctx context.Context, target string) (*broker.ChatView, error) {
	state := broker.ChatRequest{Action: "state", Target: target}
	v, err := s.chatExchange(ctx, state)
	if err != nil {
		return nil, err
	}
	switch v.State {
	case "join", "pending":
		if v.NetworkName == "" {
			return &broker.ChatView{State: "upgrade"}, nil
		}
	case "standalone":
	default:
		return v, nil
	}
	q := broker.ChatRequest{Action: "enter", Scope: v.Scope, Target: target}
	entered, err := s.chatExchange(ctx, q)
	if err != nil || entered.State != "rejected" || entered.Problem != "membership" {
		return entered, err
	}
	// A 1.0.54 gateway rejects unknown operations before membership.
	// Recheck the scope before using its existing fresh-enrollment path.
	current, err := s.chatExchange(ctx, state)
	if err != nil || current.Scope != v.Scope || current.State != "join" {
		return current, err
	}
	return s.chatExchange(ctx, broker.ChatRequest{Action: "enroll", Scope: v.Scope, Target: target})
}

func (s *Supervisor) chatExchange(ctx context.Context, q broker.ChatRequest) (*broker.ChatView, error) {
	switch q.Action {
	case "agent_send", "worker_send", "session_send":
		q.SentAt = time.Now().Unix()
	}
	local := q.Scope == broker.LocalChatScope()
	probe := q
	if local {
		// If a team was joined in the meantime, no part of the private
		// message, operation ID or coordinator route goes to its gateway.
		probe = broker.ChatRequest{Action: "state"}
	}
	v, err := s.server.TeamChat(ctx, probe)
	if err != nil {
		return nil, err
	}
	if v.State == "standalone" && v.Scope == "" && (local || q.Action == "state") {
		name := v.NetworkName
		if name == "" {
			name = s.teamNetworkName()
		}
		return s.store.LocalCoordinatorChat(ctx, name, "", q)
	}
	if local {
		return &broker.ChatView{State: "rejected", Problem: "membership"}, nil
	}
	// The outbox's own lookup must never trigger another flush.
	if q.Action != "lookup" && q.Action != "send" && (v.State == "active" || v.State == "changed" || v.State == "timeout") {
		s.resumeChatDelivery()
	}
	return v, nil
}

func (s *Supervisor) TeamChat(ctx context.Context, payload json.RawMessage) (any, error) {
	var q broker.ChatRequest
	if s.server == nil || json.Unmarshal(payload, &q) != nil {
		return nil, core.ErrRejected
	}
	if q.Action == "worker_task" {
		return s.store.WorkerTaskLink(ctx, q)
	}
	if q.Action == "worker_address" {
		return s.workerChatAddress(ctx, q.Name, q.Target)
	}
	if strings.HasPrefix(q.Action, "agent_") || strings.HasPrefix(q.Action, "session_") || strings.HasPrefix(q.Action, "worker_") {
		if q.Action == "session_config" {
			return s.administratorSessionConfig(q.Room)
		}
		return nil, core.ErrRejected
	}
	if q.Action == "bind" || q.Action == "unbind" || q.Action == "enter" || q.Action == "open_team_project" {
		return nil, core.ErrRejected
	}
	// An older desktop backend must reject a linked send instead of silently
	// dropping the recipient and broadcasting a plain message.
	if q.Action == "send_linked" {
		if q.Mention == "" && q.ReplyTo == 0 {
			return nil, core.ErrRejected
		}
		q.Action = "send"
	}
	if q.Action == "send" || q.Action == "dismiss" {
		action := "queue"
		if q.Action == "dismiss" {
			action = "dismiss"
		}
		if err := s.store.ChangeChatOutbox(q, action); err != nil {
			return nil, err
		}
		s.wakeChatDelivery()
		return map[string]bool{"queued": action == "queue"}, nil
	}
	if q.Action == "open_project" || q.Action == "map_project" || (q.Action == "accept" && q.Op != "") {
		projects, err := s.store.ChatProjects()
		if err != nil {
			return nil, err
		}
		q.Name = ""
		for _, p := range projects {
			if p.Key == q.Op {
				if broker.IsPersonalChat(q.Scope) && p.Session == "" {
					return nil, core.ErrRejected
				}
				q.Name = p.Name
				q.Target = s.workerProjectKey(p.Local)
				break
			}
		}
		if q.Name == "" {
			return nil, core.ErrRejected
		}
	}
	if q.Action == "map_project" || q.Action == "accept" {
		q.Name = ""
	}
	if q.Action == "lookup" || q.Action == "project" {
		return nil, core.ErrRejected
	}
	if q.Action == "watch" {
		ctx, cancel := context.WithTimeout(ctx, 19*time.Second)
		defer cancel()
		return s.chatExchange(ctx, q)
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	syncProjects := q.Action == "open" || q.Action == "state" || q.Action == "history" || q.Action == "accept" || q.Action == "open_project" || q.Action == "map_project"
	if syncProjects {
		s.chatSyncMu.Lock()
		defer s.chatSyncMu.Unlock()
	}
	var v *broker.ChatView
	var err error
	if q.Action == "open" {
		v, err = s.openChat(ctx, q.Target)
	} else {
		v, err = s.chatExchange(ctx, q)
	}
	if err != nil {
		return nil, errors.New("Нет связи с чатом команды")
	}
	// Use a single local snapshot for both coordinator routing and the picker.
	var projects []core.ChatProject
	if syncProjects && v.State == "active" {
		projects, err = s.store.ChatProjects()
		if err != nil {
			return nil, err
		}
		changed, e := s.syncChatProjects(ctx, v, projects)
		if e != nil {
			return nil, e
		}
		if changed {
			// Only refresh the read model. Never repeat an invitation or mutation.
			read := broker.ChatRequest{Action: "state"}
			if q.Action == "state" || q.Action == "open" {
				read.Target = q.Target
			}
			if q.Action == "history" {
				read = q
			}
			opened := v.Room
			v, err = s.chatExchange(ctx, read)
			if err != nil {
				return nil, err
			}
			if q.Action == "open_project" {
				v.Room = opened
			}
		}
	}
	for _, r := range v.Rooms {
		if r.Board != nil && r.Workers != nil {
			for i, session := range r.Board.Sessions {
				r.Board.Sessions[i].Worker = broker.WorkerChatAuthor(session.ID)
			}
		}
	}
	result := chatWindow{ChatView: v, Local: broker.IsPersonalChat(v.Scope)}
	if v.State == "active" && (q.Action == "history" || q.Action == "read") {
		if q.Action == "history" {
			linked := map[string]*broker.ChatRoom{}
			for i := range v.Rooms {
				if room := v.Rooms[i].Workers; room != nil && room.ID == q.Room && v.Scope == q.Scope && v.Self == q.Self {
					links, _ := s.store.WorkerTaskLinks(ctx, projects, q, room.People)
					result.WorkerTitles = make(map[string]string, len(links))
					for id, link := range links {
						result.WorkerTitles[id] = link.Title
					}
				}
				if k := v.Rooms[i].ProjectKey; k != "" {
					linked[k] = &v.Rooms[i]
				}
			}
			for _, p := range projects {
				if result.Local && p.Session == "" {
					continue
				}
				if r := linked[p.Key]; r != nil {
					if !r.Origin {
						continue
					}
					r.Name = p.Name
					if r.Board != nil {
						r.Board.Name = p.Name
					}
				} else {
					result.Projects = append(result.Projects, p)
				}
			}
		}
		pending, e := s.store.ChatOutbox()
		if e != nil {
			return nil, e
		}
		for _, item := range pending {
			req := item.Request
			if req.Scope == v.Scope && req.Self == v.Self && req.Room == v.Room {
				result.Outbox = append(result.Outbox, item)
			}
		}
	}
	return result, nil
}

func (s *Supervisor) workerChatAddress(ctx context.Context, project, task string) (any, error) {
	if project == "" || task == "" || len(task) > 128 {
		return nil, core.ErrRejected
	}
	result, err := s.TeamChat(ctx, json.RawMessage(`{"action":"open"}`))
	if err != nil {
		return nil, err
	}
	v := result.(chatWindow)
	projects, err := s.store.ChatProjects()
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if p.Local != project {
			continue
		}
		authors, err := s.store.WorkerTaskAuthors(ctx, project, task)
		if err != nil {
			return nil, err
		}
		for _, room := range v.Rooms {
			if room.ProjectKey != p.Key || room.Workers == nil {
				continue
			}
			for _, id := range authors {
				if slices.Contains(room.Workers.People, id) {
					return map[string]string{"scope": v.Scope, "self": v.Self, "room": room.Workers.ID, "target": id}, nil
				}
			}
		}
		break
	}
	return nil, errors.New("Воркер задачи сейчас недоступен в чате")
}

func (s *Supervisor) administratorSessionConfig(room string) (any, error) {
	raw, err := hex.DecodeString(room)
	if err != nil || len(raw) != 16 {
		return nil, core.ErrRejected
	}
	command, err := CoordinatorProgram(s.root)
	if err != nil {
		return nil, err
	}
	return map[string]any{"mcpServers": map[string]any{"kotel_project": map[string]any{
		"command": command,
		"args":    []string{"--root", s.root, "administrator-session", "--room", room},
	}}}, nil
}

// A lookup always precedes delivery, including after a lost reply. The gateway
// checks the operation ID, original sender, room and frozen audience again.
func (s *Supervisor) flushTeamChat(ctx context.Context) bool {
	pending, e := s.store.ChatOutbox()
	if e != nil {
		return true
	}
	for _, item := range pending {
		if item.Problem != "" {
			continue
		}
		q := item.Request
		q.Action = "lookup"
		v, e := s.chatExchange(ctx, q)
		if e != nil {
			return true
		}
		if v.State == "active" && !v.Recorded {
			q.Action = "send"
			v, e = s.chatExchange(ctx, q)
			if e != nil {
				return true
			}
		}
		result := v.Problem
		if v.Recorded {
			result = "sent"
		} else if v.State == "upgrade" && (len(q.Images) > 0 || q.Mention != "" || q.ReplyTo != 0) {
			result = "upgrade"
		} else if v.State != "rejected" || result == "" {
			return true
		}
		if s.store.ChangeChatOutbox(q, result) != nil {
			return true
		}
	}
	return false
}

// Keep active projects discoverable in chat when the coordinator computer
// has no window open. Never enroll a team member.
func (s *Supervisor) publishChatProjects(ctx context.Context) {
	n, ok := s.server.Network()
	if !ok {
		return
	}
	s.chatSyncMu.Lock()
	defer s.chatSyncMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	scope := n.PersonalChatScope()
	v, err := s.chatExchange(ctx, broker.ChatRequest{Action: "state"})
	if err != nil || v.Scope != scope && v.Team == "" {
		return
	}
	if v.State != "standalone" && v.State != "active" {
		return
	}
	projects, err := s.store.ChatProjects()
	if err != nil {
		return
	}
	if v.State == "standalone" {
		for _, p := range projects {
			if p.Session != "" {
				v, err = s.chatExchange(ctx, broker.ChatRequest{Action: "enter", Scope: scope})
				break
			}
		}
	}
	if err == nil && v.State == "active" {
		_, _ = s.syncChatProjects(ctx, v, projects)
	}
}

func (s *Supervisor) wakeChatDelivery() {
	select {
	case s.chatWake <- struct{}{}:
	default:
	}
}

// Only the first successful contact after a failed delivery wakes the
// existing sender. It still checks scope, audience and the original operation.
func (s *Supervisor) resumeChatDelivery() {
	if s.chatRetryPending.CompareAndSwap(true, false) {
		s.wakeChatDelivery()
	}
}

func (s *Supervisor) runTeamChat(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	s.publishChatProjects(ctx)
	for ctx.Err() == nil {
		var retry <-chan time.Time
		s.chatRetryPending.Store(false)
		if s.flushTeamChat(ctx) {
			s.chatRetryPending.Store(true)
			// A client without a window or a working sync loop still recovers.
			retry = time.After(15 * time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-retry:
		case <-tick.C:
			s.publishChatProjects(ctx)
		case <-s.chatWake:
		}
	}
}
