package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

func (s *Supervisor) workerProjectKey(project string) string {
	net, _ := s.server.Network()
	return broker.WorkerProjectKey(net.Self, project)
}

func (s *Supervisor) WorkerConversation(ctx context.Context, run, receipt string, payload json.RawMessage) (any, error) {
	var a struct {
		core.CoordinationRequest
		KnownRoster string `json:"known_roster,omitempty"`
	}
	if s.server == nil || json.Unmarshal(payload, &a) != nil || a.Room != "" || a.Thread != "" {
		return nil, core.ErrRejected
	}
	withAttachments := a.Action == "send_attachments"
	if withAttachments {
		a.Action = "send"
	}
	if !withAttachments && len(a.Files) != 0 || a.Action != "images" && (a.Index != 0 || a.SaveAs != "") || a.Action != "send" && a.Mention != "" {
		return nil, core.ErrRejected
	}
	assignment, err := s.store.WorkerChatAssignment(run, receipt)
	if err != nil {
		return nil, err
	}
	live := s.tasks.active(run)
	if a.Action == "pending_hint" {
		return map[string]bool{"pending": live.claimChatHint()}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	q, err := s.workerChatRequest(ctx, assignment, true)
	if err != nil {
		return nil, err
	}
	q.Action = "worker_" + a.Action
	switch a.Action {
	case "inbox", "history":
		q.Op = broker.WorkerRosterOp + a.KnownRoster
		if a.Action == "history" {
			q.Before = a.Before
		}
	case "read":
		if a.Read <= 0 {
			return nil, core.ErrRejected
		}
		q.Read = a.Read
		q.Op = broker.WorkerRosterOp
	case "send":
		if strings.TrimSpace(a.Op) == "" || len(a.Op) > 128 || strings.TrimSpace(a.Text) == "" && !withAttachments || len(a.Text) > 4096 || a.Reply < 0 {
			return nil, core.ErrRejected
		}
		if withAttachments {
			q.Images, err = chatAttachments(assignment.Folder, a.Files)
			if err != nil {
				return nil, err
			}
		}
		if withAttachments {
			if current, err := s.store.WorkerChatAssignment(run, receipt); err != nil || current != assignment {
				return nil, core.ErrRejected
			}
		}
		q.Op, q.Text, q.ReplyTo, q.Mention = sessionOperation(q.Room, a.Op), a.Text, a.Reply, a.Mention
	case "images":
		if a.Seq <= 0 {
			return nil, core.ErrRejected
		}
		q.Seq = a.Seq
	default:
		return nil, core.ErrRejected
	}
	v, err := s.chatExchange(ctx, q)
	if err != nil || v.State != "active" {
		return nil, errors.New("Чат воркеров недоступен. Перед повторной отправкой проверьте историю")
	}
	if a.Action == "send" {
		return map[string]bool{"recorded": v.Recorded}, nil
	}
	if a.Action == "images" {
		if current, err := s.store.WorkerChatAssignment(run, receipt); err != nil || current != assignment {
			return nil, core.ErrRejected
		}
		return chatAttachmentResult(assignment.Folder, a.CoordinationRequest, v.Images)
	}
	if len(v.Rooms) != 1 || v.Rooms[0].ID != q.Room {
		return nil, core.ErrRejected
	}
	r := v.Rooms[0]
	if a.Action == "read" {
		if live != nil {
			if latest := live.chatLatest.Load(); latest <= r.Read {
				live.chatLatest.CompareAndSwap(latest, 0)
			}
		}
		return map[string]any{"through": r.Read, "unread": r.Unread, "more": r.Unread > 0}, nil
	}
	for i := range v.People {
		v.People[i].CoordinatorIdentity = projectWorkerRole(v.People[i].ID)
	}
	for i := range v.Posts {
		p := &v.Posts[i]
		p.CoordinatorIdentity = projectWorkerRole(p.Author)
	}
	result := map[string]any{"self": v.Self, "project": assignment.Project, "unread": r.Unread, "through": r.Read, "messages": v.Posts, "more": v.More}
	if v.RosterVersion != "" {
		result["roster_version"] = v.RosterVersion
	}
	if v.RosterVersion == "" || v.RosterVersion != a.KnownRoster {
		result["people"] = v.People
	}
	return result, nil
}

// A bound worker keeps its existing project inbox address available while
// it runs, even if the model has not opened the inbox. Presence never reads
// pending messages or enrolls a chat profile.
func (s *Supervisor) maintainWorkerChat(ctx context.Context, run, receipt string) {
	live := s.tasks.active(run)
	for ctx.Err() == nil {
		assignment, err := s.store.WorkerChatAssignment(run, receipt)
		if err != nil {
			return
		}
		attempt, cancel := context.WithTimeout(ctx, 7*time.Second)
		q, err := s.workerChatRequest(attempt, assignment, false)
		var status *broker.ChatView
		if err == nil {
			q.Action = "worker_status"
			status, err = s.chatExchange(attempt, q)
		}
		cancel()
		delay := 40 * time.Second
		if err == nil && status != nil && status.State == "active" && status.EventCursor != "" {
			if live != nil && len(status.Rooms) == 1 && status.Rooms[0].Latest != nil {
				seq := status.Rooms[0].Latest.Seq
				if seq != live.chatLatest.Swap(seq) && seq > live.chatNotified.Load() {
					select {
					case live.steerWake <- struct{}{}:
					default:
					}
				}
			}
			q.Action, q.Op = "worker_watch", status.EventCursor
			wait, stop := context.WithTimeout(ctx, 19*time.Second)
			changed, err := s.chatExchange(wait, q)
			stop()
			if err == nil && changed != nil {
				switch changed.State {
				case "changed", "timeout":
					continue
				case "busy":
					delay = 3 * time.Second
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *Supervisor) workerChatRequest(ctx context.Context, assignment core.WorkerChatAssignment, enroll bool) (broker.ChatRequest, error) {
	view, err := s.chatExchange(ctx, broker.ChatRequest{Action: "state"})
	if err == nil && enroll && view.State == "standalone" {
		view, err = s.openChat(ctx, "")
	}
	if err != nil || view.State != "active" {
		return broker.ChatRequest{}, errors.New("Чат воркеров недоступен. Администратор может открыть чат проекта в Котле")
	}
	key, room, err := s.workerChatRoom(ctx, view, assignment)
	if err != nil {
		return broker.ChatRequest{}, err
	}
	label := "Воркер " + adapters.ProviderTitle(assignment.Provider)
	computer, _ := s.store.ComputerName()
	var model string
	if task, err := s.store.TaskByID(assignment.Task); err == nil {
		model = task.RanModel
		if model == "" {
			model = task.Model
		}
		if host := task.AgentHost(); host != "" && host != "local" {
			computer = "" // Never present the project host as the paired CLI host.
			peers, _ := s.store.NetPeers()
			for _, peer := range peers {
				if peer.ID == host {
					computer = peer.Name
					break
				}
			}
		}
	}
	if computer != "" && broker.ValidTeamName(label+" на "+computer) {
		label += " на " + computer
	}
	return broker.ChatRequest{ChatAgentInfo: broker.ChatAgentInfo{Computer: computer, Model: model}, Scope: view.Scope, Self: view.Self, Room: room.ID,
		Link: broker.WorkerChatAuthor(assignment.Task), Target: key, Name: label, Audience: room.Audience}, nil
}

func projectWorkerRole(id string) *broker.CoordinatorIdentity {
	if broker.WorkerChatRoom(id) {
		return &broker.CoordinatorIdentity{Role: "worker"}
	}
	if person, coordinator := strings.CutPrefix(id, "c:"); coordinator {
		return &broker.CoordinatorIdentity{Role: "coordinator", Network: person}
	}
	return &broker.CoordinatorIdentity{Role: "owner", Network: id}
}

func (s *Supervisor) workerChatRoom(ctx context.Context, view *broker.ChatView, assignment core.WorkerChatAssignment) (string, *broker.ChatRoom, error) {
	net, paired := s.server.Network()
	if assignment.Origin != "" && !strings.HasPrefix(assignment.Broker, "team:") {
		if !paired || assignment.Broker != net.BrokerID {
			return "", nil, core.ErrRejected
		}
		key := broker.WorkerProjectKey(assignment.Origin, assignment.Project)
		for _, r := range view.Rooms {
			if r.WorkerKey == key && !r.Invited && r.Workers != nil {
				return key, r.Workers, nil
			}
		}
		return "", nil, errors.New("Координатору нужно открыть чат проекта на компьютере, который назначил задачу")
	}
	projects, err := s.store.ChatProjects()
	if err != nil {
		return "", nil, err
	}
	for _, p := range projects {
		if p.Local != assignment.Project {
			continue
		}
		key := s.workerProjectKey(p.Local)
		for _, r := range view.Rooms {
			if r.ProjectKey == p.Key && r.WorkerKey == key && !r.Invited && r.Workers != nil {
				return key, r.Workers, nil
			}
		}
		v, err := s.chatExchange(ctx, broker.ChatRequest{Action: "open_project", Scope: view.Scope, Self: view.Self, Op: p.Key, Name: p.Name, Target: key})
		if err == nil && v.State == "active" {
			for _, r := range v.Rooms {
				if r.ID == v.Room && r.WorkerKey == key && r.Workers != nil {
					return key, r.Workers, nil
				}
			}
		}
		break
	}
	return "", nil, errors.New("Чат воркеров этого проекта недоступен")
}
