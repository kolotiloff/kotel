package supervisor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
)

func TestTeamChatOutbox(t *testing.T) {
	isolateUser(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, _ := netComputer(t, ctx, "A")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(a.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	check(a.server.EnrollTeam(ctx, "", "Studio", ""))
	v, err := a.server.TeamChat(ctx, broker.ChatRequest{Action: "state"})
	check(err)
	v, err = a.server.TeamChat(ctx, broker.ChatRequest{Action: "enroll", Name: "Alice", Scope: v.Scope})
	check(err)
	q := broker.ChatRequest{Action: "send", Self: v.Self, Scope: v.Scope, Room: "all", Op: strings.Repeat("a", 32), Text: "offline", Audience: v.Rooms[0].Audience}
	enqueue := func() {
		t.Helper()
		payload, e := json.Marshal(q)
		check(e)
		_, e = a.TeamChat(ctx, payload)
		check(e)
	}
	a.server.Close()
	enqueue()
	enqueue()
	if !a.flushTeamChat(ctx) {
		t.Fatal("offline item dropped")
	}
	pending, err := a.store.ChatOutbox()
	check(err)
	if len(pending) != 1 || pending[0].Problem != "" {
		t.Fatal("queue not idempotent")
	}
	a.server.Start()
	if a.flushTeamChat(ctx) {
		t.Fatal("delivery did not resume")
	}
	q.Text = "lost response"
	q.Op = strings.Repeat("b", 32)
	enqueue()
	recorded, err := a.server.TeamChat(ctx, q)
	check(err)
	if !recorded.Recorded || a.flushTeamChat(ctx) {
		t.Fatal("receipt reconciliation")
	}
	q.Op = strings.Repeat("c", 32)
	q.Audience = strings.Repeat("f", 64)
	enqueue()
	if a.flushTeamChat(ctx) {
		t.Fatal("must not retry stale audience")
	}
	read, _ := json.Marshal(broker.ChatRequest{Action: "history", Self: v.Self, Scope: v.Scope})
	result, err := a.TeamChat(ctx, read)
	check(err)
	history := result.(chatWindow)
	if len(history.Posts) != 2 || history.Posts[0].Text != "offline" || history.Posts[1].Text != "lost response" || len(history.Outbox) != 1 || history.Outbox[0].Problem != "audience" {
		t.Fatal("delivery evidence")
	}
	q.Action = "dismiss"
	payload, _ := json.Marshal(q)
	_, err = a.TeamChat(ctx, payload)
	check(err)
	pending, err = a.store.ChatOutbox()
	check(err)
	if len(pending) != 0 {
		t.Fatal("unresolved queue")
	}
}

func TestTeamChatProjectShortcut(t *testing.T) {
	isolateUser(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a, folder := netComputer(t, ctx, "A")
	b, _ := netComputer(t, ctx, "B")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	networkName := "North"
	a.server.SetTeamNetworkName(func() string { return networkName }, nil)
	b.server.SetTeamNetworkName(func() string { return "South" }, nil)
	check(a.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	check(b.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	check(a.server.EnrollTeam(ctx, "", "Studio", ""))
	c, e := a.server.TeamConnection()
	check(e)
	check(b.server.EnrollTeam(ctx, "", "", c.Link()))
	call := func(s *Supervisor, q broker.ChatRequest) chatWindow {
		t.Helper()
		v, e := s.server.TeamChat(ctx, broker.ChatRequest{Action: "state"})
		check(e)
		q.Self, q.Scope = v.Self, v.Scope
		data, e := json.Marshal(q)
		check(e)
		resp, e := s.TeamChat(ctx, data)
		check(e)
		return resp.(chatWindow)
	}
	owner := call(a, broker.ChatRequest{Action: "enroll", Name: "Alice", NetworkName: "Spoof"})
	other := call(b, broker.ChatRequest{Action: "enroll"})
	if owner.NetworkName != "North" || len(owner.People) != 1 || owner.People[0].Name != "North" || other.NetworkName != "South" {
		t.Fatal("host label not used")
	}
	history := broker.ChatRequest{Action: "history", Room: "all"}
	local := call(a, history)
	if len(local.Projects) != 1 || local.Projects[0].Name != "Game" || len(local.Rooms) != 1 {
		t.Fatal("missing shortcut")
	}
	key := local.Projects[0].Key
	open := broker.ChatRequest{Action: "open_project", Op: key, Name: "Spoof"}
	created := call(a, open)
	room := created.Room
	if room == "" || room == "all" || len(created.Rooms) != 2 || created.Rooms[1].Name != "Game" || created.Rooms[1].ProjectKey != key {
		t.Fatal("wrong project")
	}
	if v := call(a, open); v.Room != room || len(v.Rooms) != 2 {
		t.Fatal("repeat open created another room")
	}
	if v := call(b, history); len(v.Rooms) != 1 || len(v.Projects) != 1 || v.Projects[0].Key == key {
		t.Fatal("joined by name")
	}
	if v := call(b, broker.ChatRequest{Action: "history", Room: room}); v.State != "rejected" {
		t.Fatal("uninvited access")
	}
	if v := call(a, broker.ChatRequest{Action: "invite", Room: room, Target: other.Self}); len(v.Rooms[1].InvitedByMe) != 1 {
		t.Fatal("missing invitation")
	}
	if v := call(b, broker.ChatRequest{Action: "history", Room: room}); v.State != "rejected" {
		t.Fatal("unaccepted invitation")
	}
	if v := call(b, broker.ChatRequest{Action: "accept", Room: room}); len(v.Rooms[1].People) != 2 || v.Rooms[1].ProjectKey != "" {
		t.Fatal("membership")
	}
	networkName = "New network"
	renamed := call(a, broker.ChatRequest{Action: "history", Room: room})
	if renamed.Self != owner.Self || renamed.Room != room || renamed.NetworkName != networkName {
		t.Fatal("lost membership on rename")
	}
	found := false
	for _, p := range call(b, history).People {
		if p.ID == owner.Self && p.Name == networkName {
			found = true
		}
	}
	if !found {
		t.Fatal("peer still sees stale label")
	}
	check(a.store.SetProjectTitle("Game", "New"))
	if v := call(a, history); len(v.Projects) != 0 || v.Rooms[1].Name != "New" || v.Rooms[1].ID != room {
		t.Fatal("rename lost project")
	}
	check(a.store.RemoveProject("Game"))
	check(a.store.CreateProject("Game", folder))
	if v := call(a, history); len(v.Projects) != 1 || v.Projects[0].Key == key {
		t.Fatal("reused old project binding")
	}
}
