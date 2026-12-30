package supervisor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

// A shared project is selected by its opaque local key. Never infer the
// mapping from a title, a checkout path or another device's active session.
func (s *Supervisor) syncChatProjects(ctx context.Context, v *broker.ChatView, projects []core.ChatProject) (bool, error) {
	changed := false
	teamBoard := len(v.Rooms) > 0 && v.Rooms[0].TeamCoordinators != nil
	if broker.IsNetworkChat(v.Scope) || teamBoard {
		action := "open_project"
		if teamBoard {
			action = "open_team_project"
		}
		// Publish the project's public title and opaque key even when the
		// drawer on the coordinator's computer has never been opened.
		known := map[string]string{}
		for _, r := range slices.Concat(v.Rooms, v.TeamProjects) {
			if r.ProjectKey != "" && (teamBoard || r.Origin && (r.Workers == nil || r.WorkerKey != "")) {
				known[r.ProjectKey] = r.Name
			}
		}
		for _, p := range projects {
			if name, exists := known[p.Key]; p.Session == "" || exists && (teamBoard || name == p.Name) {
				continue
			}
			opened, e := s.chatExchange(ctx, broker.ChatRequest{Action: action, Scope: v.Scope, Self: v.Self, Op: p.Key, Name: p.Name, Target: s.workerProjectKey(p.Local)})
			if e != nil {
				return changed, e
			}
			if opened.State == "active" {
				v = opened
				changed = true
			}
		}
	}
	visibleKeys := make(map[string]bool)
	for _, room := range v.Rooms {
		if room.ProjectKey != "" {
			visibleKeys[room.ProjectKey] = true
		}
	}
	computer, _ := s.store.ComputerName()
	rooms := append([]broker.ChatRoom(nil), v.Rooms...)
	for _, room := range v.TeamProjects {
		if !visibleKeys[room.ProjectKey] {
			rooms = append(rooms, room)
		}
	}
	for _, room := range rooms {
		if broker.IsNetworkChat(v.Scope) && !room.Origin {
			continue
		}
		if room.Board == nil || room.Invited {
			continue
		}
		call := func(action, key, link, target string) error {
			q := broker.ChatRequest{Scope: v.Scope, Self: v.Self, Room: room.ID, Action: action, Op: key, Link: link, Target: target}
			if action == "bind" {
				q.Computer = computer
			}
			res, e := s.chatExchange(ctx, q)
			if e != nil {
				return e
			}
			if res.State != "active" {
				return core.ErrRejected
			}
			changed = true
			return nil
		}
		var local *core.ChatProject
		for i := range projects {
			p := &projects[i]
			if room.ProjectKey == p.Key {
				local = p
				break
			}
			// Upgrade an explicitly bound room from the earlier desktop preview.
			r := p.Route
			if room.ProjectKey == "" && room.Board.Bound && r.Scope == v.Scope && r.Self == v.Self && r.Room == room.ID {
				if err := call("map_project", p.Key, "", s.workerProjectKey(p.Local)); err != nil {
					return changed, err
				}
				local = p
				break
			}
		}
		if local == nil {
			var orphan string
			if !room.Origin {
				orphan = room.ProjectKey
			}
			if room.Board.Bound || orphan != "" {
				if err := call("unbind", orphan, "", ""); err != nil {
					return changed, err
				}
			}
			continue
		}
		prior := local.Route
		workerKey := s.workerProjectKey(local.Local)
		if room.Workers != nil && room.WorkerKey != workerKey {
			if room.Origin {
				if _, e := s.chatExchange(ctx, broker.ChatRequest{Action: "open_project", Scope: v.Scope, Self: v.Self, Op: local.Key, Name: local.Name, Target: workerKey}); e != nil {
					return changed, e
				}
				changed = true
			} else if err := call("map_project", local.Key, "", workerKey); err != nil {
				return changed, err
			}
		}
		sameScope := prior.Scope == v.Scope || (broker.IsPersonalChat(prior.Scope) && broker.IsPersonalChat(v.Scope))
		if sameScope && prior.Self == v.Self && prior.Room == room.ID && prior.Session == local.Session && prior.Verifier != "" && room.Board.Bound == (local.Session != "") {
			renamed := local.Session != "" && prior.Computer != computer
			if renamed {
				// Update the display name without rotating the session verifier.
				if err := call("bind", local.Key, prior.Verifier, workerKey); err != nil {
					return changed, err
				}
				prior.Computer = computer
			}
			if prior.Scope != v.Scope || renamed {
				// Starting or stopping the personal network on the same host
				// changes the address, not the coordinator session.
				prior.Scope = v.Scope
				if err := s.store.SetProjectChatRoute(local.Local, prior); err != nil {
					return changed, err
				}
			}
			continue
		}
		// Keep the address and read cursor on the gateway. Rotate the verifier
		// on takeover so a previous session cannot continue using its route.
		var token [32]byte
		rand.Read(token[:])
		next := core.ProjectChatRoute{Computer: computer, Scope: v.Scope, Self: v.Self, Room: room.ID, Key: local.Key, Session: local.Session, Verifier: hex.EncodeToString(token[:])}
		if local.Session != "" {
			if err := call("bind", local.Key, next.Verifier, workerKey); err != nil {
				return changed, err
			}
		} else if room.Board.Bound {
			if err := call("unbind", "", "", ""); err != nil {
				return changed, err
			}
		}
		if err := s.store.SetProjectChatRoute(local.Local, next); err != nil {
			return changed, err
		}
	}
	return changed, nil
}

// ProjectConversation is only exposed by the project coordinator control route.
// The model cannot select a project, identity, team or device in tool arguments.
func (s *Supervisor) ProjectConversation(ctx context.Context, project, session string, payload json.RawMessage) (any, error) {
	var a core.CoordinationRequest
	route, ok := s.store.ProjectChatRoute(project, session)
	if !ok || s.server == nil || json.Unmarshal(payload, &a) != nil {
		return nil, errors.New("Only the current coordinator of a project with an open chat can use this tool.")
	}
	if route.Session != session {
		// The first wait or tool call after takeover works even with no window open.
		if _, e := s.TeamChat(ctx, json.RawMessage(`{"action":"state"}`)); e != nil {
			return nil, e
		}
		route, ok = s.store.ProjectChatRoute(project, session)
		if !ok || route.Session != session {
			return nil, core.ErrRejected
		}
	}
	if a.Room == "workers" {
		a.Action = strings.TrimPrefix(a.Action, "workers_")
	}
	withAttachments := a.Action == "send_attachments"
	if withAttachments {
		a.Action = "send"
	}
	if !withAttachments && len(a.Files) != 0 || a.Action != "images" && (a.Index != 0 || a.SaveAs != "") {
		return nil, core.ErrRejected
	}
	if a.Action == "send_directed" {
		if a.Mention == "" {
			return nil, core.ErrRejected
		}
		a.Action = "send"
	}
	if a.Mention != "" && a.Action != "send" {
		return nil, core.ErrRejected
	}
	q := broker.ChatRequest{Scope: route.Scope, Self: route.Self, Room: "c:" + route.Room, Link: route.Verifier}
	if a.Room != "" && a.Thread != "" {
		return nil, core.ErrRejected
	}
	switch a.Room {
	case "":
	case "workers":
		q.Room = "w:" + route.Room
	case "team":
		if broker.IsPersonalChat(route.Scope) {
			return nil, errors.New("The team coordinators room requires an enrolled team chat.")
		}
		q.Room, q.Target = broker.TeamCoordinatorsRoom, route.Room
	default:
		return nil, core.ErrRejected
	}
	if a.Thread != "" {
		if !broker.IsProjectSessionRoom(route.Room, a.Thread) || a.Mention != "" || a.Action == "images" || a.Action == "status" || withAttachments {
			return nil, core.ErrRejected
		}
		q.Room = a.Thread
	}
	q.Action = "agent_" + a.Action
	switch a.Action {
	case "send":
		if len(a.Op) > 128 || strings.TrimSpace(a.Op) == "" || strings.TrimSpace(a.Text) == "" && !withAttachments || a.Reply < 0 {
			return nil, core.ErrRejected
		}
		if withAttachments {
			folder, err := s.coordinatorChatFolder(project)
			if err != nil {
				return nil, err
			}
			q.Images, err = chatAttachments(folder, a.Files)
			if err != nil {
				return nil, err
			}
		}
		q.Op = sessionOperation(q.Room, a.Op)
		q.Audience, q.Text, q.ReplyTo, q.Mention = a.Audience, a.Text, a.Reply, a.Mention
		if len(q.Text) > 4096 {
			return nil, core.ErrRejected
		}
	case "images":
		if a.Seq <= 0 {
			return nil, core.ErrRejected
		}
		q.Seq = a.Seq
	case "watch":
		if a.Thread != "" || a.Room != "" || a.Op == "" || len(a.Op) > 128 {
			return nil, core.ErrRejected
		}
		q.Op = a.Op
		wait, cancel := context.WithTimeout(ctx, 19*time.Second)
		defer cancel()
		v, err := s.chatExchange(wait, q)
		if err != nil || v == nil || (v.State != "changed" && v.State != "timeout") {
			return nil, core.ErrRejected
		}
		return map[string]bool{"changed": v.State == "changed"}, nil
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
	if withAttachments {
		if current, ok := s.store.ProjectChatRoute(project, session); !ok || current != route {
			return nil, core.ErrRejected
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	v, e := s.chatExchange(ctx, q)
	if e != nil {
		return nil, errors.New("Coordinator chat unavailable. Check history before resending.")
	}
	if v.State != "active" {
		return nil, errors.New("Coordinator chat rejected. Check the current project, audience and operation ID.")
	}
	if current, ok := s.store.ProjectChatRoute(project, session); !ok || current != route {
		return nil, core.ErrRejected
	}
	if a.Action == "images" {
		folder := ""
		if a.SaveAs != "" {
			folder, e = s.coordinatorChatFolder(project)
			if e != nil {
				return nil, e
			}
		}
		return chatAttachmentResult(folder, a, v.Images)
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
		unread, through := room.Unread, room.Read
		if room.Workers != nil && room.Workers.Unread > 0 && room.Workers.Latest != nil {
			unread += room.Workers.Unread
			seq, through = max(seq, room.Workers.Latest.Seq), 0
		}
		if team := room.TeamCoordinators; team != nil && team.Unread > 0 && team.Latest != nil {
			unread += team.Unread
			seq, through = max(seq, team.Latest.Seq), 0
		}
		for _, thread := range room.Sessions {
			if thread.Unread > 0 {
				unread += thread.Unread
				seq, through = max(seq, thread.Latest), 0
			}
		}
		result := map[string]any{"unread": unread, "latest": seq, "through": through}
		if a.Op == "events-v1" && v.EventCursor != "" {
			result["eventCursor"] = v.EventCursor
		}
		return result, nil
	}
	// Use the authenticated binding, never the translated display name.
	identity := func(id string) *broker.CoordinatorIdentity {
		if strings.HasPrefix(id, "s:") {
			return &broker.CoordinatorIdentity{Role: "administrator_session", Network: route.Self}
		}
		if broker.WorkerChatRoom(id) {
			return &broker.CoordinatorIdentity{Role: "worker"}
		}
		network, agent := strings.CutPrefix(id, "c:")
		role := "owner"
		if agent {
			role = "coordinator"
		}
		return &broker.CoordinatorIdentity{Role: role, Network: network, IsMyOwner: !agent && id == route.Self && v.Self == "c:"+id}
	}
	for i, p := range v.People {
		if p.CoordinatorIdentity == nil {
			v.People[i].CoordinatorIdentity = identity(p.ID)
		}
	}
	for i, p := range v.Posts {
		if p.CoordinatorIdentity == nil {
			v.Posts[i].CoordinatorIdentity = identity(p.Author)
		}
	}
	result := map[string]any{"self": v.Self, "people": v.People, "audience": room.Audience, "unread": room.Unread, "through": room.Read, "messages": v.Posts, "more": v.More}
	if room.Workers != nil {
		result["workers_unread"] = room.Workers.Unread
	}
	if room.TeamCoordinators != nil {
		result["team_unread"] = room.TeamCoordinators.Unread
	}
	if a.Thread != "" {
		result["thread"] = a.Thread
		return result, nil
	}
	if len(room.Sessions) > 0 {
		result["sessions"] = room.Sessions
	}
	if broker.IsPersonalChat(route.Scope) {
		result["local"] = true
		return result, nil
	}
	// Only shared coordinator rooms use role labels. They grant no authority.
	for i, p := range v.People {
		if !strings.HasPrefix(p.ID, "c:") && !broker.WorkerChatRoom(p.ID) {
			v.People[i].Name = "Администратор сети «" + p.Name + "»"
		}
	}
	for i, p := range v.Posts {
		if !strings.HasPrefix(p.Author, "c:") && !broker.WorkerChatRoom(p.Author) {
			v.Posts[i].Name = "Администратор сети «" + p.Name + "»"
		}
	}
	return result, nil
}
