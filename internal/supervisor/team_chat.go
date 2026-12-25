package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

type chatWindow struct {
	Projects []core.ChatProject `json:"projects,omitempty"`
	*broker.ChatView
	Outbox []core.ChatEnvelope `json:"outbox,omitempty"`
}

func (s *Supervisor) TeamChat(ctx context.Context, payload json.RawMessage) (any, error) {
	var q broker.ChatRequest
	if s.server == nil || json.Unmarshal(payload, &q) != nil {
		return nil, core.ErrRejected
	}
	if strings.HasPrefix(q.Action, "agent_") {
		return nil, core.ErrRejected
	}
	if q.Action == "bind" || q.Action == "unbind" {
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
		select {
		case s.chatWake <- struct{}{}:
		default:
		}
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
				q.Name = p.Name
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
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	syncProjects := q.Action == "state" || q.Action == "history" || q.Action == "accept" || q.Action == "open_project" || q.Action == "map_project"
	if syncProjects {
		s.chatSyncMu.Lock()
		defer s.chatSyncMu.Unlock()
	}
	v, err := s.server.TeamChat(ctx, q)
	if err != nil {
		return nil, errors.New("Нет связи с чатом команды")
	}
	if syncProjects && v.State == "active" {
		changed, e := s.syncChatProjects(ctx, v)
		if e != nil {
			return nil, e
		}
		if changed {
			// Only refresh the read model. Never repeat an invitation or mutation.
			read := broker.ChatRequest{Action: "state"}
			if q.Action == "history" {
				read = q
			}
			opened := v.Room
			v, err = s.server.TeamChat(ctx, read)
			if err != nil {
				return nil, err
			}
			if q.Action == "open_project" {
				v.Room = opened
			}
		}
	}
	result := chatWindow{ChatView: v}
	if v.State == "active" && (q.Action == "history" || q.Action == "read") {
		if q.Action == "history" {
			projects, e := s.store.ChatProjects()
			if e != nil {
				return nil, e
			}
			linked := map[string]*broker.ChatRoom{}
			for i := range v.Rooms {
				if k := v.Rooms[i].ProjectKey; k != "" {
					linked[k] = &v.Rooms[i]
				}
			}
			for _, p := range projects {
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
		v, e := s.server.TeamChat(ctx, q)
		if e != nil {
			return true
		}
		if v.State == "active" && !v.Recorded {
			q.Action = "send"
			v, e = s.server.TeamChat(ctx, q)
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
func (s *Supervisor) runTeamChat(ctx context.Context) {
	for ctx.Err() == nil {
		var retry <-chan time.Time
		if s.flushTeamChat(ctx) {
			retry = time.After(15 * time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-retry:
		case <-s.chatWake:
		}
	}
}
