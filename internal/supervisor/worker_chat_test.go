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
