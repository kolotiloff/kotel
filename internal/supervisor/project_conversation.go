package supervisor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

func (s *Supervisor) bindChat(ctx context.Context, q broker.ChatRequest) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	projects, e := s.store.ChatProjects()
	if e != nil {
		return nil, e
	}
	var project string
	var route core.ProjectChatRoute
	q.Link = ""
	for _, p := range projects {
		if q.Action == "bind" && p.Key == q.Op {
			chat, err := s.store.CoordinatorChat(p.Local)
			if err != nil || chat == "" {
				return nil, core.ErrRejected
			}
			prior, exists := s.store.ProjectChatRoute(p.Local, chat)
			if exists && prior.Scope == q.Scope && prior.Self == q.Self && prior.Room != q.Room {
				state, e := s.server.TeamChat(ctx, broker.ChatRequest{Action: "state"})
				if e != nil || state.State != "active" || state.Self != q.Self || state.Scope != q.Scope {
					return nil, core.ErrRejected
				}
				for _, room := range state.Rooms {
					if room.ID == prior.Room && room.Board != nil && room.Board.Bound {
						return nil, errors.New("Сначала отключите координатора от другого чата проекта")
					}
				}
			}
			project = p.Local
			var token [32]byte
			rand.Read(token[:])
			q.Link = hex.EncodeToString(token[:])
			route = core.ProjectChatRoute{Scope: q.Scope, Self: q.Self, Room: q.Room, Session: chat, Key: p.Key, Verifier: q.Link}
			break
		}
		if q.Action == "unbind" {
			chat, _ := s.store.CoordinatorChat(p.Local)
			if prior, ok := s.store.ProjectChatRoute(p.Local, chat); ok && prior.Room == q.Room && prior.Scope == q.Scope && prior.Self == q.Self {
				project = p.Local
				break
			}
		}
	}
	if q.Action == "bind" && project == "" {
		return nil, core.ErrRejected
	}
	q.Op = ""
	v, e := s.server.TeamChat(ctx, q)
	if e != nil {
		return nil, e
	}
	if v.State == "active" && project != "" {
		e = s.store.SetProjectChatRoute(project, route)
	}
	return chatWindow{ChatView: v}, e
}

// ProjectConversation is only exposed by the project coordinator control route.
// The model cannot select a project, identity, team or device in tool arguments.
func (s *Supervisor) ProjectConversation(ctx context.Context, project, session string, payload json.RawMessage) (any, error) {
	var a core.CoordinationRequest
	route, ok := s.store.ProjectChatRoute(project, session)
	if !ok || s.server == nil || json.Unmarshal(payload, &a) != nil {
		return nil, errors.New("No active coordinator binding for this project. Ask the owner to connect it in the project coordinator tab.")
	}
	q := broker.ChatRequest{Action: "agent_" + a.Action, Scope: route.Scope, Self: route.Self, Room: "c:" + route.Room, Link: route.Verifier}
	switch a.Action {
	case "send":
		if len(a.Op) > 128 || strings.TrimSpace(a.Op) == "" || strings.TrimSpace(a.Text) == "" || a.Reply < 0 {
			return nil, core.ErrRejected
		}
		digest := sha256.Sum256([]byte(q.Room + "/" + a.Op))
		q.Op = hex.EncodeToString(digest[:16])
		q.Audience, q.Text, q.Before = a.Audience, a.Text, a.Reply
		if a.Reply != 0 {
			q.Text = fmt.Sprintf("↩ #%d\n%s", a.Reply, q.Text)
		}
		if len(q.Text) > 4096 {
			return nil, core.ErrRejected
		}
	case "images":
		if a.Seq <= 0 {
			return nil, core.ErrRejected
		}
		q.Seq = a.Seq
	case "inbox", "status":
	case "history":
		q.Before = a.Before
	case "read":
		if a.Read <= 0 {
			return nil, core.ErrRejected
		}
		q.Read = a.Read
	default:
		return nil, core.ErrRejected
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	v, e := s.server.TeamChat(ctx, q)
	if e != nil {
		return nil, errors.New("Coordinator chat unavailable. Check history before resending.")
	}
	if v.State != "active" {
		return nil, errors.New("Coordinator chat rejected. Check the owner binding, current audience and operation ID.")
	}
	if a.Action == "images" {
		return map[string]any{"images": v.Images}, nil
	}
	if a.Action == "send" {
		return map[string]any{"recorded": v.Recorded}, nil
	}
	if len(v.Rooms) != 1 || v.Rooms[0].ID != q.Room {
		return nil, core.ErrRejected
	}
	room := v.Rooms[0]
	if a.Action == "status" {
		var seq int64
		if room.Latest != nil {
			seq = room.Latest.Seq
		}
		return map[string]any{"unread": room.Unread, "latest": seq}, nil
	}
	// Only the coordinator room uses role labels. They grant no authority.
	for i, p := range v.People {
		if !strings.HasPrefix(p.ID, "c:") {
			v.People[i].Name = "Администратор сети «" + p.Name + "»"
		}
	}
	for i, p := range v.Posts {
		if !strings.HasPrefix(p.Author, "c:") {
			v.Posts[i].Name = "Администратор сети «" + p.Name + "»"
		}
	}
	return map[string]any{"self": v.Self, "people": v.People, "audience": room.Audience, "unread": room.Unread, "through": room.Read, "messages": v.Posts, "more": v.More}, nil
}
