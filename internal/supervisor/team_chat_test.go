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
