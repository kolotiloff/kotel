package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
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
	port := freeLocalPort(t)
	check(host.server.Enable(broker.ScopeLocal, port))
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
	check(host.store.SetComputerName("Studio"))
	check(remote.store.SetComputerName("Laptop"))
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
	// The lifecycle keeps both addresses visible before any model reads its inbox.
	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	go host.maintainWorkerChat(workerCtx, first.ID, first.Receipt)
	go remote.maintainWorkerChat(workerCtx, second.ID, second.Receipt)
	deadline := time.Now().Add(5 * time.Second)
	for {
		current := admin(history).Rooms[1].Workers
		if current.Presence[broker.WorkerChatAuthor(first.TaskID)].Online &&
			current.Presence[broker.WorkerChatAuthor(second.TaskID)].Online {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("workers absent before opening their inboxes: %+v", current.Presence)
		}
		time.Sleep(20 * time.Millisecond)
	}
	stopWorkers()
	for _, worker := range []core.TaskRun{first, second} {
		result, err := host.TeamChat(ctx, encode(broker.ChatRequest{Action: "worker_address", Name: "Game", Target: worker.TaskID}))
		check(err)
		address := result.(map[string]string)
		if address["room"] != room.ID || address["target"] != broker.WorkerChatAuthor(worker.TaskID) ||
			address["scope"] != view.Scope || address["self"] != view.Self {
			t.Fatalf("wrong worker chat address: %+v", address)
		}
	}
	if _, err := host.TeamChat(ctx, encode(broker.ChatRequest{Action: "worker_address", Name: "Other", Target: first.TaskID})); err == nil {
		t.Fatal("address resolved outside the task project")
	}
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
	roster := admin(history)
	presence := roster.Rooms[1].Workers.Presence
	if presence[firstID].Computer != "Studio" || presence[secondID].Computer != "Laptop" || presence["c:"+view.Self].Computer != "Studio" {
		t.Fatalf("wrong computer in project roster: %+v", presence)
	}
	for _, id := range []string{firstID, secondID} {
		q := history
		q.Action, q.Target = "worker_task", id
		ref, err := host.TeamChat(ctx, encode(q))
		check(err)
		link := ref.(core.WorkerTaskLink)
		task, err := host.store.TaskByID(link.ID)
		check(err)
		if link.Project != "Game" || task.Title != link.Title || roster.WorkerTitles[id] != task.Title || task.Title == "" || (id == firstID) != (task.ID == first.TaskID) {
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
	t.Run("attachments across active workers and coordinator", func(t *testing.T) {
		coordinatorFolder := filepath.Join(host.root, "game")
		workerFolder := filepath.Join(remote.root, "game")
		contents := []byte("fixture handoff")
		check(os.WriteFile(filepath.Join(coordinatorFolder, "handoff.txt"), contents, 0o600))
		check(os.WriteFile(filepath.Join(remote.root, "outside.txt"), contents, 0o600))
		coord(core.CoordinationRequest{Action: "workers_send_attachments", Room: "workers", Audience: room.Audience,
			Op: "handoff", Mention: secondID, Files: []string{"handoff.txt"}})
		post := admin(history).Posts
		seq := post[len(post)-1].Seq
		fetch := core.CoordinationRequest{Action: "images", Seq: seq, Index: 1, SaveAs: "received.txt"}
		worker(remote, second, fetch)
		saved, err := os.ReadFile(filepath.Join(workerFolder, "received.txt"))
		check(err)
		if string(saved) != string(contents) {
			t.Fatal("download changed the file")
		}
		if _, err := remote.WorkerConversation(ctx, second.ID, second.Receipt, encode(fetch)); err == nil {
			t.Fatal("existing file could be overwritten")
		}
		if _, err := host.WorkerConversation(ctx, other.ID, other.Receipt, encode(fetch)); err == nil {
			t.Fatal("attachment read outside its project")
		}
		worker(remote, second, core.CoordinationRequest{Action: "send_attachments", Op: "file-reply", Mention: firstID, Files: []string{"received.txt"}})
		post = admin(history).Posts
		seq = post[len(post)-1].Seq
		fetch = core.CoordinationRequest{Action: "images", Seq: seq}
		if received := worker(host, first, fetch).(map[string]any); received["files"] == nil {
			t.Fatal("worker attachment was not delivered", received)
		}
		if received := coord(core.CoordinationRequest{Action: "workers_images", Room: "workers", Seq: seq}); received["files"] == nil {
			t.Fatal("coordinator could not access the attachment in the shared room", received)
		}
		if _, err := remote.WorkerConversation(ctx, second.ID, second.Receipt, encode(core.CoordinationRequest{
			Action: "send_attachments", Op: "out-of-project", Files: []string{"../outside.txt"},
		})); err == nil {
			t.Fatal("attachment send escaped the project folder")
		}
	})

	t.Run("a broadcast signals both active workers", func(t *testing.T) {
		last := admin(history).Rooms[1].Workers.Latest.Seq
		for _, fixture := range []struct {
			supervisor *Supervisor
			run        core.TaskRun
		}{{host, first}, {remote, second}} {
			worker(fixture.supervisor, fixture.run, core.CoordinationRequest{Action: "read", Read: last})
		}
		firstLive := host.tasks.started(first.ID, first.TaskID)
		secondLive := remote.tasks.started(second.ID, second.TaskID)
		defer host.tasks.exited(first.ID)
		defer remote.tasks.exited(second.ID)
		watch, stop := context.WithCancel(ctx)
		defer stop()
		go host.maintainWorkerChat(watch, first.ID, first.Receipt)
		go remote.maintainWorkerChat(watch, second.ID, second.Receipt)
		send.Action, send.Op, send.Text, send.Mention = "send", strings.Repeat("5", 32), "Please hold all check-ins", ""
		_, err := host.TeamChat(ctx, encode(send))
		check(err)
		if host.flushTeamChat(ctx) {
			t.Fatal("administrator broadcast was not delivered")
		}
		for _, live := range []*liveRun{firstLive, secondLive} {
			select {
			case <-live.steerWake:
			case <-time.After(4 * time.Second):
				t.Fatal("the broadcast did not signal an active worker")
			}
			if !live.claimChatHint() || live.claimChatHint() {
				t.Fatal("expected one advisory hint")
			}
		}
		for _, fixture := range []struct {
			supervisor *Supervisor
			run        core.TaskRun
		}{{host, first}, {remote, second}} {
			received := worker(fixture.supervisor, fixture.run, inbox).(map[string]any)["messages"].([]broker.ChatPost)
			if len(received) != 1 || received[0].Text != send.Text {
				t.Fatal("the advisory hint consumed the inbox", received)
			}
			worker(fixture.supervisor, fixture.run, core.CoordinationRequest{Action: "read", Read: received[0].Seq})
		}
	})
	t.Run("conditional roster and confirmed reads across reconnect", func(t *testing.T) {
		var client adapters.ProjectChatSession
		remoteCall := func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
			v, err := remote.WorkerConversation(ctx, second.ID, second.Receipt, args)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		}
		call := func(args any) map[string]json.RawMessage {
			t.Helper()
			raw, err := client.Call(ctx, encode(args), remoteCall)
			if err != nil {
				t.Fatal(err)
			}
			var result map[string]json.RawMessage
			if err = json.Unmarshal(raw, &result); err != nil {
				t.Fatal(err)
			}
			return result
		}
		if call(inbox)["people"] == nil || call(inbox)["people"] != nil ||
			call(map[string]any{"action": "history", "include_people": true})["people"] == nil {
			t.Fatal("expected initial and explicitly refreshed rosters only")
		}
		_, _, err := host.store.ClaimCoordinator("Game", "replacement", platform.Observation{})
		check(err)
		replacement := func(q core.CoordinationRequest) {
			t.Helper()
			_, err := host.ProjectConversation(ctx, "Game", "replacement", encode(q))
			if err != nil {
				t.Fatal(err)
			}
		}
		replacement(core.CoordinationRequest{Action: "inbox"})
		if _, err := host.ProjectConversation(ctx, "Game", "coordinator", encode(core.CoordinationRequest{Action: "workers_inbox", Room: "workers"})); err == nil {
			t.Fatal("previous coordinator retained room access")
		}
		if call(inbox)["people"] == nil || call(inbox)["people"] != nil {
			t.Fatal("replacement with the same public seat must refresh the roster once")
		}
		currentRoom := admin(history).Rooms[1].Workers
		sendToRemote := func(op string) {
			replacement(core.CoordinationRequest{Action: "workers_send_directed", Room: "workers", Audience: currentRoom.Audience, Op: op, Text: op, Mention: secondID})
		}
		sendToRemote("before-disconnect")
		var pending []broker.ChatPost
		result := call(inbox)
		check(json.Unmarshal(result["messages"], &pending))
		if len(pending) == 0 || pending[len(pending)-1].Text != "before-disconnect" || pending[len(pending)-1].Mention != secondID || result["people"] != nil {
			t.Fatal("directed post missing from conditional inbox")
		}
		seq := pending[len(pending)-1].Seq
		sendToRemote("after-first-cursor")
		read := core.CoordinationRequest{Action: "read", Read: seq}
		check(host.server.Disable())
		if _, err := client.Call(ctx, encode(read), remoteCall); err == nil {
			t.Fatal("gateway outage acknowledged a read")
		}
		check(host.server.Enable(broker.ScopeLocal, port))
		result = call(inbox)
		check(json.Unmarshal(result["messages"], &pending))
		if len(pending) < 2 || pending[len(pending)-2].Seq != seq || result["people"] == nil {
			t.Fatal("offline read advanced the cursor or lost the roster")
		}
		ack := call(read)
		if len(ack) != 3 || string(ack["unread"]) != "1" || string(ack["more"]) != "true" || string(ack["through"]) != string(encode(seq)) {
			t.Fatal("incomplete receipt", ack)
		}
		if !reflect.DeepEqual(call(read), ack) {
			t.Fatal("replayed receipt changed the cursor")
		}
		result = call(inbox)
		check(json.Unmarshal(result["messages"], &pending))
		if result["people"] != nil || len(pending) != 1 || pending[0].Text != "after-first-cursor" || pending[0].Mention != secondID {
			t.Fatal("remaining mention was lost or replayed")
		}
		for _, p := range worker(host, first, inbox).(map[string]any)["messages"].([]broker.ChatPost) {
			if p.Seq == seq || p.Seq == pending[0].Seq {
				t.Fatal("mention woke an unrelated worker")
			}
		}
		read.Read = pending[0].Seq
		ack = call(read)
		if len(ack) != 3 || string(ack["unread"]) != "0" || string(ack["more"]) != "false" {
			t.Fatal("room not drained", ack)
		}
	})

}
