package supervisor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

func (s *Supervisor) AdministratorSession(ctx context.Context, project, token string, payload json.RawMessage) (any, error) {
	var a core.AdministratorSessionRequest
	key, err := hex.DecodeString(token)
	if s.server == nil || err != nil || len(key) != 16 || json.Unmarshal(payload, &a) != nil {
		return nil, core.ErrRejected
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if a.Action == "join" {
		window, err := s.TeamChat(ctx, json.RawMessage(`{"action":"open"}`))
		if err != nil {
			return nil, err
		}
		v, ok := window.(chatWindow)
		if !ok || v.State != "active" {
			return nil, errors.New("Откройте чат Котла на этом компьютере")
		}
		var projectKey string
		if a.ProjectRoom == "" {
			projects, err := s.store.ChatProjects()
			if err != nil {
				return nil, err
			}
			for _, p := range projects {
				if p.Local == project {
					projectKey = p.Key
					break
				}
			}
		}
		found := false
		for _, room := range v.Rooms {
			if room.Board != nil && !room.Invited && (room.ID == a.ProjectRoom || projectKey != "" && room.ProjectKey == projectKey) {
				a.ProjectRoom, a.Scope, a.Self, found = room.ID, v.Scope, v.Self, true
				break
			}
		}
		if !found && projectKey != "" {
			payload, err := json.Marshal(broker.ChatRequest{Action: "open_project", Scope: v.Scope, Self: v.Self, Op: projectKey})
			if err != nil {
				return nil, err
			}
			opened, err := s.TeamChat(ctx, payload)
			if err != nil {
				return nil, err
			}
			if current, ok := opened.(chatWindow); ok && current.State == "active" && current.Room != "" {
				a.ProjectRoom, a.Scope, a.Self, found = current.Room, current.Scope, current.Self, true
			}
		}
		if !found {
			return nil, errors.New("Откройте чат проекта и подключите сессию из его списка участников")
		}
	}
	room, err := hex.DecodeString(a.ProjectRoom)
	if err != nil || len(room) != 16 || a.Scope == "" || a.Self == "" {
		return nil, core.ErrRejected
	}
	q := broker.ChatRequest{Action: "session_" + a.Action, Scope: a.Scope, Self: a.Self, Room: broker.SessionRoom(a.ProjectRoom, a.Self, token), Link: token}
	if strings.HasPrefix(a.Action, "workers_") {
		return s.sessionWorkers(ctx, project, q.Room, a)
	}
	switch a.Action {
	case "join":
		q.Name, q.Target = a.Client, a.Name
	case "leave", "inbox", "heartbeat":
	case "history":
		q.Before = a.Before
	case "read":
		if a.Read < 1 {
			return nil, core.ErrRejected
		}
		q.Read = a.Read
	case "send":
		if a.Op == "" || len(a.Op) > 128 || a.Reply < 0 || strings.TrimSpace(a.Text) == "" {
			return nil, core.ErrRejected
		}
		q.Op, q.Text, q.ReplyTo = sessionOperation(q.Room, a.Op), a.Text, a.Reply
	default:
		return nil, core.ErrRejected
	}
	v, err := s.chatExchange(ctx, q)
	if err != nil || v.State != "active" {
		return nil, errors.New("Переписка сессии недоступна. Перед повторной отправкой проверьте историю")
	}
	return map[string]any{
		"scope": a.Scope, "self": a.Self, "project_room": a.ProjectRoom,
		"messages": v.Posts, "recorded": v.Recorded, "more": v.More, "rooms": v.Rooms,
	}, nil
}

// Resolve both the speaker and the shared room from the already joined
// session. Never accept a worker identity or destination from MCP arguments.
func (s *Supervisor) sessionWorkers(ctx context.Context, project, sessionID string, a core.AdministratorSessionRequest) (any, error) {
	view, err := s.chatExchange(ctx, broker.ChatRequest{Action: "state"})
	if err != nil || view.State != "active" || view.Scope != a.Scope || view.Self != a.Self {
		return nil, core.ErrRejected
	}
	var q broker.ChatRequest
	for _, r := range view.Rooms {
		if r.ID != a.ProjectRoom || r.Invited || r.Board == nil || r.Workers == nil || r.WorkerKey == "" || (project != "" && r.WorkerKey != s.workerProjectKey(project)) {
			continue
		}
		for _, session := range r.Board.Sessions {
			if session.ID == sessionID {
				q = broker.ChatRequest{Scope: a.Scope, Self: a.Self, Room: r.Workers.ID, Audience: r.Workers.Audience,
					Link: broker.WorkerChatAuthor(sessionID), Target: r.WorkerKey, Name: session.Name}
				break
			}
		}
	}
	if q.Room == "" || q.Room != "w:"+a.ProjectRoom {
		return nil, errors.New("Чат воркеров этого проекта недоступен")
	}
	switch a.Action {
	case "workers_inbox":
		q.Action = "worker_inbox"
	case "workers_history":
		q.Action, q.Before = "worker_history", a.Before
	case "workers_read":
		if a.Read < 1 {
			return nil, core.ErrRejected
		}
		q.Action, q.Read = "worker_read", a.Read
	case "workers_send":
		if a.Op == "" || len(a.Op) > 128 || a.Reply < 0 || strings.TrimSpace(a.Text) == "" {
			return nil, core.ErrRejected
		}
		q.Action, q.Op, q.Text, q.ReplyTo = "worker_send", sessionOperation(q.Room, a.Op), a.Text, a.Reply
	default:
		return nil, core.ErrRejected
	}
	v, err := s.chatExchange(ctx, q)
	if err != nil || v.State != "active" || v.Self != q.Link {
		return nil, errors.New("Чат воркеров недоступен. Перед повторной отправкой проверьте историю")
	}
	if a.Action == "workers_send" {
		return map[string]any{"audience": "all", "recorded": v.Recorded}, nil
	}
	if len(v.Rooms) != 1 || v.Rooms[0].ID != q.Room {
		return nil, core.ErrRejected
	}
	for i := range v.People {
		v.People[i].CoordinatorIdentity = projectWorkerRole(v.People[i].ID)
	}
	for i := range v.Posts {
		v.Posts[i].CoordinatorIdentity = projectWorkerRole(v.Posts[i].Author)
	}
	return map[string]any{"audience": "all", "self": v.Self, "messages": v.Posts, "recorded": v.Recorded, "more": v.More, "through": v.Rooms[0].Read, "unread": v.Rooms[0].Unread, "people": v.People}, nil
}

func sessionOperation(room, op string) string {
	digest := sha256.Sum256([]byte(room + "/" + op))
	return hex.EncodeToString(digest[:16])
}
