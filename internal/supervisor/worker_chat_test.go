package supervisor

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestProjectWorkerChat(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	host, _ := netComputer(t, ctx, "host")
	remote, _ := netComputer(t, ctx, "remote")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	encode := func(value any) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(value)
		check(err)
		return raw
	}
	admin := func(q broker.ChatRequest) chatWindow {
		t.Helper()
		value, err := host.TeamChat(ctx, encode(q))
		check(err)
		view := value.(chatWindow)
		if view.State == "rejected" {
			t.Fatal(view.Problem)
		}
		return view
	}
	host.server.SetPersonalChatHandler(host.store.LocalCoordinatorChat)
	check(host.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	invite, err := host.server.Invite(host.server.Status().Host.Addresses[0])
	check(err)
	check(remote.server.Connect(ctx, invite.Code, "Remote"))
	check(remote.store.SetNetAccept(true))
	remote.server.ReportPresence(ctx)
	host.server.ReportPresence(ctx)
	remote.server.ReportPresence(ctx)
	host.networkRound(ctx)
	remote.networkRound(ctx)
	host.networkRound(ctx)
	member, _ := remote.server.Network()
	_, _, err = host.store.ClaimCoordinator("Game", "coordinator", platform.Observation{})
	check(err)
	view := admin(broker.ChatRequest{Action: "open"})
	if len(view.Rooms) != 2 || view.Rooms[1].Workers == nil {
		t.Fatalf("worker room missing: %+v", view.Rooms)
	}
	room := view.Rooms[1].Workers
	coord := func(q core.CoordinationRequest) map[string]any {
		t.Helper()
		result, err := host.ProjectConversation(ctx, "Game", "coordinator", encode(q))
		check(err)
		return result.(map[string]any)
	}
	start := func(target *Supervisor, project, peer, op, session string) core.TaskRun {
		t.Helper()
		id, _, err := host.store.StartTask(core.StartTaskRequest{Project: project, Computer: peer, Provider: "codex", OpID: op, Text: "Fixture", ByOwner: true})
		check(err)
		if target != host {
			host.networkRound(ctx)
			remote.networkRound(ctx)
		}
		runs, err := target.store.NextTaskRunIntents(10)
		check(err)
		if len(runs) != 1 {
			t.Fatalf("expected one launch intent for %s, got %v", id, runs)
		}
		run, _, err := target.store.BeginTaskRun(runs[0], "fixture-"+op)
		check(err)
		check(target.store.RecordTaskRunProcess(run.ID, platform.Observation{PID: 7, PGID: 7, StartToken: "fixture", BootID: "fixture"}))
		check(target.store.BindTaskSession(run.ID, session))
		return run
	}
	first := start(host, "Game", "", "local", "019a0000-0000-7000-8000-000000000311")
	second := start(remote, "Game", member.Self, "paired", "019a0000-0000-7000-8000-000000000312")
	worker := func(s *Supervisor, run core.TaskRun, q core.CoordinationRequest) any {
		t.Helper()
		result, err := s.WorkerConversation(ctx, run.ID, run.Receipt, encode(q))
		check(err)
		return result
	}
	inbox := core.CoordinationRequest{Action: "inbox"}
	history := broker.ChatRequest{Action: "history", Self: view.Self, Scope: view.Scope, Room: room.ID}
	send := history
	send.Action, send.Op, send.Audience, send.Text = "send", strings.Repeat("3", 32), room.Audience, "Message from administrator"
	queued, err := host.TeamChat(ctx, encode(send))
	check(err)
	if !queued.(map[string]bool)["queued"] {
		t.Fatal("administrator message was not queued")
	}
	if host.flushTeamChat(ctx) {
		t.Fatal("administrator message did not leave the outbox")
	}
	status := coord(core.CoordinationRequest{Action: "inbox"})
	if status["workers_unread"] != 1 || len(status["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("unread message omitted or shown in the wrong room", status)
	}
	adminPost := admin(history).Posts[0]
	coord(core.CoordinationRequest{Action: "workers_send", Room: "workers", Text: "Message from coordinator", Op: "coord", Audience: room.Audience, Reply: adminPost.Seq})
	firstInbox := worker(host, first, inbox).(map[string]any)
	secondInbox := worker(remote, second, inbox).(map[string]any)
	posts := firstInbox["messages"].([]broker.ChatPost)
	if firstInbox["self"] == secondInbox["self"] || firstInbox["unread"] != 2 || secondInbox["unread"] != 2 ||
		!reflect.DeepEqual(posts, secondInbox["messages"]) || posts[0].Text != send.Text ||
		posts[1].CoordinatorIdentity.Role != "coordinator" || posts[1].ReplyTo != adminPost.Seq {
		t.Fatal("workers did not receive the same project history", firstInbox, secondInbox)
	}
	reply := core.CoordinationRequest{Action: "send", Text: "Worker response", Op: "reply", Reply: posts[1].Seq}
	observe := core.CoordinationRequest{Action: "status", Op: "events-v1"}
	beforeInbox := coord(observe)["eventCursor"]
	beforeReply := admin(history).EventCursor
	worker(remote, second, reply)
	if beforeInbox == coord(observe)["eventCursor"] {
		t.Fatal("worker reply did not wake the project coordinator")
	}
	afterReply := admin(history).EventCursor
	if beforeReply == "" || beforeReply == afterReply {
		t.Fatal("worker reply did not wake the desktop")
	}
	worker(remote, second, reply)
	if admin(history).EventCursor != afterReply {
		t.Fatal("worker replay signaled twice")
	}
	conditional := history
	conditional.Op = "history-v1:"
	conditional.Op += admin(conditional).HistoryVersion
	if v := admin(conditional); !v.Unchanged || len(v.Posts) > 0 {
		t.Fatal("idle workers poll fetched history")
	}
	worker(remote, second, core.CoordinationRequest{Action: "read", Read: posts[1].Seq})
	if v := admin(conditional); v.Unchanged || len(v.Posts) != 3 || v.Posts[0].ReadBy == 0 {
		t.Fatal("worker read did not refresh the administrator's receipt")
	}
	if v := worker(remote, second, inbox).(map[string]any); v["unread"] != 0 {
		t.Fatal("unread cursor changed for own post", v)
	}
	received := worker(host, first, inbox).(map[string]any)["messages"].([]broker.ChatPost)
	if len(received) != 3 || received[2].CoordinatorIdentity.Role != "worker" || received[2].ReplyTo != posts[1].Seq {
		t.Fatal("worker reply was missing or duplicated", received)
	}
	coordInbox := coord(core.CoordinationRequest{Action: "workers_inbox", Room: "workers"})["messages"].([]broker.ChatPost)
	if len(coordInbox) != 2 || coordInbox[1].Seq != received[2].Seq {
		t.Fatal("coordinator did not receive the worker reply in the workers room", coordInbox)
	}
	if v := admin(history); len(v.Posts) != 3 || !strings.Contains(v.Posts[2].Name, "Воркер") || v.Posts[2].Text != reply.Text {
		t.Fatal("administrator did not see worker reply", v.Posts)
	}
	host.networkRound(ctx)
	firstID, secondID := firstInbox["self"].(string), secondInbox["self"].(string)
	for _, id := range []string{firstID, secondID} {
		q := history
		q.Action, q.Target = "worker_task", id
		ref, err := host.TeamChat(ctx, encode(q))
		check(err)
		link := ref.(core.WorkerTaskLink)
		task, err := host.store.TaskByID(link.ID)
		check(err)
		if link.Project != "Game" || task.Title != link.Title || (id == firstID) != (task.ID == first.TaskID) {
			t.Fatal("wrong task", link)
		}
		q.Room = "w:" + strings.Repeat("a", 32)
		if _, err := host.TeamChat(ctx, encode(q)); err == nil {
			t.Fatal("wrong project allowed")
		}
	}
	worker(host, first, core.CoordinationRequest{Action: "read", Read: received[2].Seq})
	coord(core.CoordinationRequest{Action: "workers_read", Room: "workers", Read: received[2].Seq})
	directed := core.CoordinationRequest{Action: "workers_send_directed", Room: "workers", Audience: room.Audience, Op: "hold", Text: "Hold check-ins", Mention: secondID}
	coord(directed)
	if v := worker(host, first, inbox).(map[string]any); v["unread"] != 0 || len(v["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("unrelated worker woken", v)
	}
	target := worker(remote, second, inbox).(map[string]any)
	directPosts := target["messages"].([]broker.ChatPost)
	if target["unread"] != 1 || len(directPosts) != 1 || directPosts[0].Mention != secondID || directPosts[0].MentionName == "" {
		t.Fatal("missing directed message", target)
	}
	if v := worker(host, first, core.CoordinationRequest{Action: "history"}).(map[string]any); len(v["messages"].([]broker.ChatPost)) != 4 {
		t.Fatal("missing public history")
	}
	answer := core.CoordinationRequest{Action: "send", Text: "Done", Op: "answer", Reply: directPosts[0].Seq}
	if _, err := host.WorkerConversation(ctx, first.ID, first.Receipt, encode(answer)); err == nil {
		t.Fatal("another worker answered")
	}
	worker(remote, second, answer)
	if v := coord(core.CoordinationRequest{Action: "workers_inbox", Room: "workers"}); v["unread"] != 1 {
		t.Fatal("answer lost", v)
	}
	if v := worker(host, first, inbox).(map[string]any); v["unread"] != 0 {
		t.Fatal("reply woke unrelated worker", v)
	}
	worker(remote, second, core.CoordinationRequest{Action: "send", Op: "need", Text: "Please review", Mention: view.Self})
	worker(remote, second, core.CoordinationRequest{Action: "send", Op: "resume", Text: "Released"})
	if r := admin(history).Rooms[1].Workers; r.Direct == nil || r.Direct.Text != "Please review" || r.Latest.Text != "Released" {
		t.Fatal("direct notification lost", r)
	}
	last := admin(history).Rooms[1].Workers.Latest.Seq
	worker(host, first, core.CoordinationRequest{Action: "read", Read: last})
	coord(core.CoordinationRequest{Action: "workers_read", Room: "workers", Read: last})
	send.Action, send.Op, send.Text, send.Mention = "send_linked", strings.Repeat("4", 32), "Please hold this change", firstID
	if _, err := host.TeamChat(ctx, encode(send)); err != nil || host.flushTeamChat(ctx) {
		t.Fatal("linked outbox", err)
	}
	directedInbox := worker(host, first, inbox).(map[string]any)
	if directedInbox["unread"] != 1 || directedInbox["messages"].([]broker.ChatPost)[0].Mention != firstID || coord(observe)["unread"] != 0 {
		t.Fatal("administrator mention did not reach just one worker", directedInbox)
	}
	if _, err := host.WorkerConversation(ctx, first.ID, first.Receipt, encode(core.CoordinationRequest{Action: "send", Op: "stale", Text: "Question", Mention: broker.WorkerChatAuthor("missing")})); err == nil {
		t.Fatal("unknown recipient became a broadcast")
	}
	folder := filepath.Join(host.root, "other")
	check(os.Mkdir(folder, 0o700))
	check(host.store.CreateProject("Other", folder))
	other := start(host, "Other", "", "isolated", "019a0000-0000-7000-8000-000000000313")
	if v := worker(host, other, inbox).(map[string]any); len(v["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("worker received a different project's messages", v)
	}
	for _, invalid := range []struct {
		receipt string
		input   core.CoordinationRequest
	}{{"wrong-receipt", inbox}, {other.Receipt, core.CoordinationRequest{Action: "history", Room: room.ID}}} {
		if _, err := host.WorkerConversation(ctx, other.ID, invalid.receipt, encode(invalid.input)); !errors.Is(err, core.ErrRejected) {
			t.Fatal("worker request escaped its assignment", err)
		}
	}
}
