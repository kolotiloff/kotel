package supervisor

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestAdministratorSessionThread(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	s, _ := netComputer(t, ctx, "admin-session")
	const project, coordinator = "Game", "current"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, _, err := s.store.ClaimCoordinator(project, coordinator, platform.Observation{})
	must(err)
	payload := func(v any) json.RawMessage {
		t.Helper()
		data, err := json.Marshal(v)
		must(err)
		return data
	}
	type view struct {
		Scope, Self string
		Room        string `json:"project_room"`
		Rooms       []broker.ChatRoom
		Messages    []broker.ChatPost
		Recorded    bool
	}
	one, two := strings.Repeat("1", 32), strings.Repeat("2", 32)
	call := func(token string, bound view, req core.CoordinationRequest, success bool) view {
		t.Helper()
		raw, err := s.AdministratorSession(ctx, project, token, payload(core.AdministratorSessionRequest{
			CoordinationRequest: req, Scope: bound.Scope, Self: bound.Self, ProjectRoom: bound.Room, Client: "Codex",
		}))
		if !success {
			if err == nil {
				t.Fatal("administrator session call unexpectedly succeeded", req.Action)
			}
			return view{}
		}
		must(err)
		var out view
		must(json.Unmarshal(payload(raw), &out))
		return out
	}
	agent := func(req core.CoordinationRequest, success bool) map[string]any {
		t.Helper()
		result, err := s.ProjectConversation(ctx, project, coordinator, payload(req))
		if !success {
			if err == nil {
				t.Fatal("coordinator call unexpectedly succeeded", req)
			}
			return nil
		}
		must(err)
		return result.(map[string]any)
	}
	first := call(one, view{}, core.CoordinationRequest{Action: "join"}, true)
	second := call(two, view{}, core.CoordinationRequest{Action: "join"}, true)
	if first.Rooms[0].Name != "Codex 1" || second.Rooms[0].Name != "Codex 2" || first.Rooms[0].ID == second.Rooms[0].ID {
		t.Fatal("sessions should appear separately", first.Rooms, second.Rooms)
	}
	thread := first.Rooms[0].ID
	q := core.CoordinationRequest{Action: "send", Op: "first", Text: "Who is editing the importer?"}
	if !call(one, first, q, true).Recorded || !call(one, first, q, true).Recorded {
		t.Fatal("missing idempotent send receipt")
	}
	state := agent(core.CoordinationRequest{Action: "status"}, true)
	if state["unread"] != 1 || state["latest"] == int64(0) {
		t.Fatal("coordinator watch cannot see the session message", state)
	}
	inbox := agent(core.CoordinationRequest{Action: "inbox"}, true)
	if len(inbox["messages"].([]broker.ChatPost)) != 0 || len(inbox["sessions"].([]broker.ChatSession)) != 2 {
		t.Fatal("session posts leaked into the public board or missing sessions", inbox)
	}
	in := agent(core.CoordinationRequest{Action: "inbox", Thread: thread}, true)["messages"].([]broker.ChatPost)
	if len(in) != 1 || in[0].Text != q.Text || in[0].Role != "administrator_session" || in[0].IsMyOwner {
		t.Fatal("unexpected message identity", in)
	}
	reply := core.CoordinationRequest{Action: "send", Thread: thread, Reply: in[0].Seq, Op: "answer", Text: "You can work on it."}
	invalid := reply
	invalid.Thread = second.Rooms[0].ID
	agent(invalid, false)
	agent(reply, true)
	messages := call(one, first, core.CoordinationRequest{Action: "inbox"}, true).Messages
	if len(messages) != 1 || messages[0].Text != reply.Text || messages[0].ReplyTo != in[0].Seq || messages[0].Quote == nil {
		t.Fatal("missing linked reply", messages)
	}
	if len(call(two, second, core.CoordinationRequest{Action: "inbox"}, true).Messages) != 0 {
		t.Fatal("one session received another session's reply")
	}
	broadcast := core.CoordinationRequest{Action: "workers_send", Text: "Shared note", Op: "team-note"}
	if !call(one, first, broadcast, true).Recorded || !call(one, first, broadcast, true).Recorded {
		t.Fatal("missing shared receipt")
	}
	group := call(two, second, core.CoordinationRequest{Action: "workers_inbox"}, true).Messages
	if len(group) != 1 || group[0].Text != broadcast.Text || group[0].Author != broker.WorkerChatAuthor(thread) {
		t.Fatal("shared messages should only include the explicit broadcast", group)
	}
	call(strings.Repeat("3", 32), first, broadcast, false)
	forged := first
	forged.Room = strings.Repeat("a", 32)
	call(one, forged, broadcast, false)
	broadcast.Reply = in[0].Seq
	broadcast.Op = "quote-private"
	call(one, first, broadcast, false)
	if len(call(two, second, core.CoordinationRequest{Action: "history"}, true).Messages) != 0 {
		t.Fatal("broadcast leaked into a private thread")
	}
	agent(core.CoordinationRequest{Action: "read", Room: "workers", Read: group[0].Seq}, true)
	agent(core.CoordinationRequest{Action: "read", Thread: thread, Read: in[0].Seq}, true)
	if state := agent(core.CoordinationRequest{Action: "status"}, true); state["unread"] != 0 {
		t.Fatal("thread read did not clear the watch", state)
	}
	qView := broker.ChatRequest{Action: "history", Room: thread, Scope: first.Scope, Self: first.Self}
	result, err := s.TeamChat(ctx, payload(qView))
	must(err)
	owner := result.(chatWindow)
	if len(owner.Posts) != 2 || owner.Room != thread || len(owner.Rooms[1].Board.Sessions) != 2 {
		t.Fatal("owner did not see thread in project roster")
	}
	ownerReply := broker.ChatRequest{Action: "send", Room: thread, Scope: first.Scope, Self: first.Self,
		Audience: owner.Rooms[1].Board.Sessions[0].Audience, Op: strings.Repeat("3", 32), Text: "Also check the importer tests.", ReplyTo: in[0].Seq}
	_, err = s.TeamChat(ctx, payload(ownerReply))
	must(err)
	if s.flushTeamChat(ctx) {
		t.Fatal("owner reply is stuck in the outbox")
	}
	if posts := call(one, first, core.CoordinationRequest{Action: "inbox"}, true).Messages; len(posts) != 2 || posts[1].Text != ownerReply.Text {
		t.Fatal("human administrator's reply did not reach the session", posts)
	}
	call(one, first, core.CoordinationRequest{Action: "leave"}, true)
	again := call(one, view{}, core.CoordinationRequest{Action: "join"}, true)
	if again.Rooms[0].ID != thread || len(call(one, again, core.CoordinationRequest{Action: "history"}, true).Messages) != 3 {
		t.Fatal("reconnection lost the thread")
	}
}
