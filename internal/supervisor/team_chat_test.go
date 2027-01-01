package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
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
	var imageData bytes.Buffer
	check(png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	q.Images = []broker.ChatImage{{MIME: "image/png", Data: imageData.Bytes()}}
	queuedAfter := time.Now().Unix()
	a.server.Close()
	enqueue()
	enqueue()
	other := q
	other.Images = nil
	if err := a.store.ChangeChatOutbox(other, "queue"); err == nil {
		t.Fatal("outbox reused operation without picture")
	}
	if !a.flushTeamChat(ctx) {
		t.Fatal("offline item dropped")
	}
	pending, err := a.store.ChatOutbox()
	check(err)
	if len(pending) != 1 || pending[0].Request.SentAt < queuedAfter || pending[0].Request.SentAt > time.Now().Unix() || pending[0].Problem != "" {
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
	if len(history.Posts) != 2 || history.Posts[0].At != pending[0].Request.SentAt || history.Posts[0].ImageCount != 1 || history.Posts[0].Text != "offline" || history.Posts[1].Text != "lost response" || len(history.Outbox) != 1 || history.Outbox[0].Problem != "audience" {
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

func TestTeamChatOutboxReconnect(t *testing.T) {
	for _, via := range []string{"desktop", "team sync"} {
		t.Run(via, func(t *testing.T) {
			isolateUser(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			gateway := broker.NewService(ctx, t.TempDir())
			defer gateway.Close()
			check(gateway.Enable(broker.ScopeLocal, freeLocalPort(t)))
			check(gateway.EnrollTeam(ctx, "", "Studio", ""))
			link, err := gateway.TeamConnection()
			check(err)
			a, _ := netComputer(t, ctx, "A")
			a.chatWake = make(chan struct{}, 1)
			check(a.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
			check(a.server.EnrollTeam(ctx, "", "", link.Link()))
			conn, err := a.server.TeamConnection()
			check(err)
			v, err := a.server.TeamChat(ctx, broker.ChatRequest{Action: "state"})
			check(err)
			v, err = a.server.TeamChat(ctx, broker.ChatRequest{Action: "enroll", Name: "Alice", Scope: v.Scope})
			check(err)
			post := broker.ChatRequest{Action: "send", Self: v.Self, Scope: v.Scope, Room: "all", Audience: v.Rooms[0].Audience, Op: strings.Repeat("a", 32), Text: "recorded"}
			// A persisted queue may contain both a lost receipt and an unsent post.
			check(a.store.ChangeChatOutbox(post, "queue"))
			_, err = a.server.TeamChat(ctx, post)
			check(err)
			gateway.Close()
			post.Op, post.Text = strings.Repeat("b", 32), "offline"
			check(a.store.ChangeChatOutbox(post, "queue"))
			// Restart with the gateway still down. Both original operations
			// must survive closing the database, including the lost receipt.
			check(a.store.Close())
			a.store = mustStore(t, a.root)
			defer a.store.Close()
			pending, err := a.store.ChatOutbox()
			check(err)
			if len(pending) != 2 || pending[0].Request.Op != strings.Repeat("a", 32) || pending[1].Request.Op != post.Op {
				t.Fatal("restart changed the pending operations")
			}
			done := make(chan struct{})
			go func() { defer close(done); a.runTeamChat(ctx) }()
			defer func() { cancel(); <-done }()
			wait := func(ready func() bool) {
				t.Helper()
				until := time.Now().Add(4 * time.Second)
				for !ready() {
					if time.Now().After(until) {
						t.Fatal("outbox did not follow gateway connectivity")
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			wait(a.chatRetryPending.Load)
			gateway.Start()
			if via == "desktop" {
				_, err = a.TeamChat(ctx, []byte(`{"action":"state"}`))
				check(err)
			} else {
				check(a.teamRound(ctx, conn))
			}
			wait(func() bool {
				items, err := a.store.ChatOutbox()
				check(err)
				return len(items) == 0
			})
			history, err := a.server.TeamChat(ctx, broker.ChatRequest{Action: "history", Scope: v.Scope, Self: v.Self, Room: "all"})
			check(err)
			if len(history.Posts) != 2 || history.Posts[0].Text != "recorded" || history.Posts[1].Text != "offline" {
				t.Fatal("recovery lost, reordered or duplicated a post")
			}
		})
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
	// No coordinator yet. A first claim should discover the existing room
	// without any manual connection or an open desktop.
	if humanRoom := call(a, history).Rooms[1]; humanRoom.Board.Bound || len(humanRoom.Board.People) != 2 {
		t.Fatal("phantom coordinator")
	}
	_, _, err := a.store.ClaimCoordinator("Game", "later", platform.Observation{})
	check(err)
	if _, err := a.ProjectConversation(ctx, "Game", "later", []byte(`{"action":"status"}`)); err != nil {
		t.Fatal(err)
	}
	if board := call(b, history).Rooms[1].Board; len(board.People) != 3 || len(board.Offline) != 0 {
		t.Fatal("first coordinator did not appear")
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
	if board := call(b, history).Rooms[1].Board; len(board.People) != 2 {
		t.Fatal("removed project left a coordinator")
	}
	if chat, e := a.store.CoordinatorChat("Game"); e != nil || chat != "" {
		t.Fatal("new project inherited the retired session")
	}
}

func TestTeamChatProjectCoordinators(t *testing.T) {
	isolateUser(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a, _ := netComputer(t, ctx, "A")
	b, _ := netComputer(t, ctx, "B")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	sessions := map[*Supervisor]string{a: "North", b: "South"}
	for s, name := range sessions {
		s.server.SetTeamNetworkName(func() string { return name }, nil)
		check(s.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
		_, _, err := s.store.ClaimCoordinator("Game", name, platform.Observation{})
		check(err)
	}
	check(a.server.EnrollTeam(ctx, "", "Studio", ""))
	conn, err := a.server.TeamConnection()
	check(err)
	check(b.server.EnrollTeam(ctx, "", "", conn.Link()))
	human := func(s *Supervisor, q broker.ChatRequest) chatWindow {
		t.Helper()
		state, e := s.server.TeamChat(ctx, broker.ChatRequest{Action: "state"})
		check(e)
		q.Self, q.Scope = state.Self, state.Scope
		data, _ := json.Marshal(q)
		v, e := s.TeamChat(ctx, data)
		check(e)
		out := v.(chatWindow)
		if out.State != "active" {
			t.Fatal(q.Action, out.State, out.Problem)
		}
		return out
	}
	human(a, broker.ChatRequest{Action: "enroll"})
	south := human(b, broker.ChatRequest{Action: "enroll"})
	general := broker.ChatRequest{Action: "history", Room: "all"}
	key := human(a, general).Projects[0].Key
	id := human(a, broker.ChatRequest{Action: "open_project", Op: key}).Room
	human(a, broker.ChatRequest{Action: "invite", Room: id, Target: south.Self})
	southKey := human(b, general).Projects[0].Key
	joined := human(b, broker.ChatRequest{Action: "accept", Room: id, Op: southKey})
	if !joined.Rooms[1].Board.Bound || joined.Rooms[1].ProjectKey != southKey || len(human(b, general).Projects) != 0 {
		t.Fatal("invited project did not follow its coordinator")
	}
	board := "c:" + id
	agent := func(s *Supervisor, q core.CoordinationRequest, accept bool) map[string]any {
		t.Helper()
		data, _ := json.Marshal(q)
		out, e := s.ProjectConversation(ctx, "Game", sessions[s], data)
		if !accept {
			if e == nil {
				t.Fatal("unexpected access", q.Action)
			}
			return nil
		}
		check(e)
		return out.(map[string]any)
	}
	inbox := core.CoordinationRequest{Action: "inbox"}
	t.Run("administrator session stays in its own network", func(t *testing.T) {
		token := strings.Repeat("d", 32)
		q := core.AdministratorSessionRequest{CoordinationRequest: core.CoordinationRequest{Action: "join"}, ProjectRoom: id, Client: "MCP", Name: "Editor"}
		encoded, _ := json.Marshal(q)
		opened, err := a.AdministratorSession(ctx, "", token, encoded)
		check(err)
		bound := opened.(map[string]any)
		q.Scope, q.Self = bound["scope"].(string), bound["self"].(string)
		thread := bound["rooms"].([]broker.ChatRoom)[0].ID
		observe := core.CoordinationRequest{Action: "status", Op: "events-v1"}
		local, peer := agent(a, observe, true)["eventCursor"], agent(b, observe, true)["eventCursor"]
		q.Action, q.Text, q.Op = "send", "Private coordination question", "one"
		encoded, _ = json.Marshal(q)
		_, err = a.AdministratorSession(ctx, "", token, encoded)
		check(err)
		if local == agent(a, observe, true)["eventCursor"] || peer != agent(b, observe, true)["eventCursor"] {
			t.Fatal("wrong private thread wake")
		}
		if v := human(b, general); len(v.Rooms[1].Board.Sessions) != 0 {
			t.Fatal("another network saw the session in its roster")
		}
		archived := human(a, broker.ChatRequest{Action: "history", Room: thread, Target: "session-archive-v1:0::"})
		sessionBoard := archived.Rooms[1].Board
		if sessionBoard.HiddenOfflineSessions == nil || *sessionBoard.HiddenOfflineSessions != 0 ||
			len(sessionBoard.Sessions) != 1 || sessionBoard.Sessions[0].ID != thread || len(archived.Posts) != 1 {
			t.Fatal("the paged directory lost the open private thread")
		}
		if out := agent(b, inbox, true); out["sessions"] != nil || len(out["messages"].([]broker.ChatPost)) != 0 {
			t.Fatal("another network saw the session's message", out)
		}
		read := core.CoordinationRequest{Action: "inbox", Thread: thread}
		agent(b, read, false)
		other := broker.ChatRequest{Action: "history", Scope: south.Scope, Self: south.Self, Room: thread}
		if v, err := b.chatExchange(ctx, other); err != nil || v.State != "rejected" {
			t.Fatal("another network could open the private thread", err)
		}
		own := agent(a, read, true)["messages"].([]broker.ChatPost)
		if len(own) != 1 || own[0].Text != q.Text {
			t.Fatal("own coordinator did not receive the question", own)
		}
		agent(a, core.CoordinationRequest{Action: "read", Thread: thread, Read: own[0].Seq}, true)
	})
	if !human(a, general).Rooms[1].Board.Bound {
		t.Fatal("origin missing automatic coordinator")
	}
	if _, err := a.TeamChat(ctx, []byte(`{"action":"bind"}`)); err == nil {
		t.Fatal("manual binding still exposed")
	}
	history := core.CoordinationRequest{Action: "history"}
	info := agent(a, history, true)
	if len(info["people"].([]broker.ChatPerson)) != 4 {
		t.Fatal("missing coordinator address")
	}
	owners := 0
	for _, p := range info["people"].([]broker.ChatPerson) {
		if p.CoordinatorIdentity == nil || p.Network != strings.TrimPrefix(p.ID, "c:") || (p.Role == "coordinator") != strings.HasPrefix(p.ID, "c:") {
			t.Fatal("missing participant role")
		}
		if p.IsMyOwner {
			owners++
			if p.Role != "owner" || "c:"+p.ID != info["self"] {
				t.Fatal("wrong owner")
			}
		}
	}
	if owners != 1 {
		t.Fatal("expected one owner")
	}
	send := core.CoordinationRequest{Action: "send", Audience: info["audience"].(string), Text: "I can take the layout. Who handles logic?", Op: "proposal"}
	agent(a, send, true)
	agent(a, send, true)
	send.Text = "changed"
	agent(a, send, false)
	if agent(a, inbox, true)["unread"] != 0 {
		t.Fatal("self wake")
	}
	if len(human(b, broker.ChatRequest{Action: "history", Room: id}).Posts) != 0 {
		t.Fatal("leaked into human room")
	}
	view := human(b, broker.ChatRequest{Action: "history", Room: board})
	if len(view.Posts) != 1 || !strings.Contains(view.Posts[0].Name, "North") {
		t.Fatal("wrong human view", view.Posts)
	}
	seq := view.Posts[0].Seq
	human(b, broker.ChatRequest{Action: "read", Room: board, Read: seq})
	posts := agent(b, inbox, true)["messages"].([]broker.ChatPost)
	if len(posts) != 1 || posts[0].CoordinatorIdentity == nil || posts[0].Role != "coordinator" || posts[0].IsMyOwner {
		t.Fatal("peer role")
	}
	if len(posts) != 1 || posts[0].Seq != seq {
		t.Fatal("human consumed coordinator message")
	}
	send.Op = "reply"
	send.Reply = seq
	send.Text = "I will handle logic."
	agent(b, send, true)
	agent(b, core.CoordinationRequest{Action: "read", Read: seq}, true)
	if agent(b, inbox, true)["unread"] != 0 {
		t.Fatal("agent cursor")
	}
	replies := agent(a, inbox, true)["messages"].([]broker.ChatPost)
	if len(replies) != 1 || !strings.Contains(replies[0].Name, "South") || !strings.Contains(replies[0].Text, send.Text) {
		t.Fatal("no reply")
	}
	if _, err := a.TeamChat(ctx, []byte(`{"action":"agent_send"}`)); err == nil {
		t.Fatal("desktop agent impersonation")
	}
	if _, err := a.ProjectConversation(ctx, "Other", "North", []byte(`{"action":"history"}`)); err == nil {
		t.Fatal("cross-project read")
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	images := []broker.ChatImage{{MIME: "image/png", Data: buf.Bytes()}}
	var fetch core.CoordinationRequest
	for _, room := range []string{id, board} {
		v := human(a, broker.ChatRequest{Action: "history", Room: room})
		audience := v.Rooms[1].Audience
		if room == board {
			audience = v.Rooms[1].Board.Audience
		}
		post := broker.ChatRequest{Action: "send", Self: v.Self, Scope: v.Scope, Room: room, Audience: audience, Op: strings.Repeat("a", 32), Images: images}
		if room == board {
			post.Op = strings.Repeat("b", 32)
		}
		raw, _ := json.Marshal(post)
		_, err := a.TeamChat(ctx, raw)
		check(err)
		if a.flushTeamChat(ctx) {
			t.Fatal("picture send")
		}
		latest := human(b, broker.ChatRequest{Action: "history", Room: room}).Posts
		fetch = core.CoordinationRequest{Action: "images", Seq: latest[len(latest)-1].Seq}
		out := agent(b, fetch, room == board)
		if room == board {
			received := agent(b, inbox, true)["messages"].([]broker.ChatPost)
			if len(received) != 1 || received[0].Name != "Администратор сети «North»" || received[0].ImageCount != 1 {
				t.Fatal("missing human network label or picture count")
			}
		}
		if room == board && !broker.EqualChatImages(out["images"].([]broker.ChatImage), images) {
			t.Fatal("coordinator pictures")
		}
	}
	// All members see the request. Only the selected coordinator receives
	// an inbox item, an active wait signal and permission to answer it.
	agent(a, core.CoordinationRequest{Action: "read", Read: fetch.Seq}, true)
	agent(b, core.CoordinationRequest{Action: "read", Read: fetch.Seq}, true)
	state := human(a, broker.ChatRequest{Action: "history", Room: board})
	dest := "c:" + south.Self
	post := broker.ChatRequest{Action: "send_linked", Scope: state.Scope, Self: state.Self, Room: board, Op: strings.Repeat("c", 32), Audience: state.Rooms[1].Board.Audience, Mention: dest, Text: "Check this", Images: images, ReplyTo: seq}
	queue := func(q broker.ChatRequest) error {
		raw, _ := json.Marshal(q)
		_, err := a.TeamChat(ctx, raw)
		return err
	}
	check(queue(post))
	other := post
	other.Mention = "c:" + state.Self
	if queue(other) == nil {
		t.Fatal("outbox redirected recipient")
	}
	observe := core.CoordinationRequest{Action: "status", Op: "events-v1"}
	northCursor, _ := agent(a, observe, true)["eventCursor"].(string)
	southCursor, _ := agent(b, observe, true)["eventCursor"].(string)
	if northCursor == "" || southCursor == "" {
		t.Fatal("missing coordinator event cursor")
	}
	watchData, _ := json.Marshal(core.CoordinationRequest{Action: "watch", Op: southCursor})
	waitCtx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	woke := make(chan any, 1)
	go func() {
		res, _ := b.ProjectConversation(waitCtx, "Game", sessions[b], watchData)
		woke <- res
	}()
	select {
	case <-woke:
		t.Fatal("unexpected wake before delivery")
	case <-time.After(75 * time.Millisecond):
	}
	started := time.Now()
	if a.flushTeamChat(ctx) {
		t.Fatal("directed send")
	}
	if v, ok := (<-woke).(map[string]bool); !ok || !v["changed"] {
		t.Fatal("missing directed wake", v)
	}
	t.Log("coordinator wake after flush started", time.Since(started))
	if agent(a, observe, true)["eventCursor"] != northCursor || agent(b, observe, true)["eventCursor"] == southCursor {
		t.Fatal("incorrect directed event recipients")
	}
	timeline := human(b, broker.ChatRequest{Action: "history", Room: board})
	request := timeline.Posts[len(timeline.Posts)-1]
	if request.Mention != dest || request.MentionName != "South" || request.ImageCount != 1 || request.Quote == nil || request.Quote.Author != "c:"+state.Self || request.ReplyTo != seq {
		t.Fatal("lost recipient, picture or quote")
	}
	status := core.CoordinationRequest{Action: "status"}
	if agent(a, status, true)["latest"] != int64(0) || agent(a, inbox, true)["unread"] != 0 || agent(b, status, true)["latest"] != request.Seq {
		t.Fatal("incorrect coordinator signal")
	}
	all := agent(a, history, true)["messages"].([]broker.ChatPost)
	if all[len(all)-1].Mention != dest || len(agent(a, inbox, true)["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("history is shared, inbox is directed")
	}
	messages := agent(b, inbox, true)["messages"].([]broker.ChatPost)
	if len(messages) != 1 || messages[0].Seq != request.Seq || messages[0].Mention != dest {
		t.Fatal("missing directed question")
	}
	if messages[0].CoordinatorIdentity == nil || messages[0].IsMyOwner || messages[0].Role != "owner" || messages[0].Network != state.Self {
		t.Fatal("peer mistaken for owner")
	}
	answer := core.CoordinationRequest{Action: "send", Op: "directed-answer", Reply: request.Seq, Text: "Checked", Audience: post.Audience}
	agent(a, answer, false)
	agent(b, answer, true)
	agent(b, answer, true)
	if agent(a, status, true)["latest"] != int64(0) {
		t.Fatal("directed response woke peer")
	}
	shared := human(a, broker.ChatRequest{Action: "history", Room: board}).Posts
	response := shared[len(shared)-1]
	if len(shared) != len(timeline.Posts)+1 || response.ReplyTo != request.Seq || response.Quote == nil || response.Quote.Text != post.Text || response.Author != dest {
		t.Fatal("missing public answer")
	}
	other.Action = "send"
	if v, e := a.server.TeamChat(ctx, other); e != nil || v.Problem != "conflict" {
		t.Fatal("accepted changed recipient")
	}
	other.Op = strings.Repeat("d", 32)
	other.Mention = "c:" + strings.Repeat("0", 32)
	if v, e := a.server.TeamChat(ctx, other); e != nil || v.Problem != "recipient" {
		t.Fatal("unknown recipient")
	}
	other.Mention = dest
	other.ReplyTo = request.Seq
	other.Room = id
	other.Audience = state.Rooms[1].Audience
	if v, e := a.server.TeamChat(ctx, other); e != nil || v.State != "rejected" {
		t.Fatal("mention in human room")
	}
	other.Mention = ""
	if v, e := a.server.TeamChat(ctx, other); e != nil || v.Problem != "reply" {
		t.Fatal("cross-room reference")
	}
	beforeSwitch := human(a, general).Rooms[1].Board.Unread
	discussionSize := len(human(a, broker.ChatRequest{Action: "history", Room: id}).Posts)
	post.Op = strings.Repeat("e", 32)
	check(queue(post))
	// Switch sessions without opening either window. Preserve the address,
	// the unread question, the read cursor and an already queued mention.
	previous, ok := b.store.ProjectChatRoute("Game", sessions[b])
	if !ok {
		t.Fatal("missing route")
	}
	_, _, err = b.store.ClaimCoordinator("Game", "next", platform.Observation{})
	check(err)
	agent(b, inbox, false)
	sessions[b] = "next"
	received := agent(b, inbox, true)
	if !received["messages"].([]broker.ChatPost)[0].BeforeTakeover || received["self"] != dest || received["audience"] != post.Audience || received["through"] != fetch.Seq || received["unread"] != 1 || received["messages"].([]broker.ChatPost)[0].Seq != request.Seq {
		t.Fatal("takeover lost identity or cursor")
	}
	stale, e := b.server.TeamChat(ctx, broker.ChatRequest{Action: "agent_inbox", Room: board, Self: previous.Self, Scope: previous.Scope, Link: previous.Verifier})
	check(e)
	if stale.State != "rejected" {
		t.Fatal("old verifier retained access")
	}
	changeView := human(a, broker.ChatRequest{Action: "history", Room: board})
	if len(changeView.Posts) != len(shared)+1 || changeView.Rooms[1].Board.Unread != beforeSwitch {
		t.Fatal("missing or counted coordinator change")
	}
	change := changeView.Posts[len(shared)]
	if change.Author != "system:coordinator_changed" || change.Name != "South" || change.At != changeView.Rooms[1].Board.ChangedAt[dest] {
		t.Fatal("incorrect coordinator change")
	}
	again := human(b, broker.ChatRequest{Action: "history", Room: board})
	if len(again.Posts) != len(changeView.Posts) || again.Posts[len(shared)].Seq != change.Seq || len(human(a, broker.ChatRequest{Action: "history", Room: id}).Posts) != discussionSize {
		t.Fatal("change duplicated or visible in another room")
	}
	if len(agent(a, history, true)["messages"].([]broker.ChatPost)) != len(shared) || agent(a, status, true)["latest"] != int64(0) {
		t.Fatal("coordinator received a system notice")
	}
	replyNotice := post
	replyNotice.Action, replyNotice.ReplyTo = "send", change.Seq
	if v, err := a.server.TeamChat(ctx, replyNotice); err != nil || v.Problem != "reply" {
		t.Fatal("accepted a reply to a system notice")
	}
	if a.flushTeamChat(ctx) {
		t.Fatal("delivery delayed")
	}
	catchup := agent(b, inbox, true)
	if catchup["unread"] != 2 || catchup["messages"].([]broker.ChatPost)[1].BeforeTakeover {
		t.Fatal("queued mention lost on takeover")
	}
	after := human(a, general).Rooms[1].Board
	if len(after.People) != 4 || len(after.Offline) != 0 || len(after.ChangedAt) != 1 || after.ChangedAt[dest] == 0 {
		t.Fatal("duplicate or stale coordinator")
	}
	directed := core.CoordinationRequest{Action: "send_directed", Op: "directed", Text: "Please review", Audience: post.Audience, Mention: dest}
	agent(a, directed, true)
	directedPosts := agent(b, inbox, true)["messages"].([]broker.ChatPost)
	if len(directedPosts) != 3 || directedPosts[2].Mention != dest || agent(a, status, true)["unread"] != 0 {
		t.Fatal("wrong addressed agent inbox")
	}
	directed.Mention = "c:" + state.Self
	agent(a, directed, false)
	post.Op = strings.Repeat("f", 32)
	check(queue(post))
	human(a, broker.ChatRequest{Action: "exclude", Room: id, Target: south.Self})
	if a.flushTeamChat(ctx) {
		t.Fatal("unbound recipient retry")
	}
	pending, e := a.store.ChatOutbox()
	check(e)
	if len(pending) != 1 || pending[0].Problem != "audience" || pending[0].Request.Mention != dest {
		t.Fatal("expanded a stale directed send")
	}
	agent(b, fetch, false)
	agent(b, inbox, false)
	send.Op = "stale"
	agent(a, send, false)
	_, _, err = a.store.ClaimCoordinator("Game", "replacement", platform.Observation{})
	check(err)
	agent(a, inbox, false)
	sessions[a] = "replacement"
	agent(a, inbox, true)
	// Rejoining as a human alone must not resurrect the removed route.
	human(a, broker.ChatRequest{Action: "invite", Room: id, Target: south.Self})
	rejoined := human(b, broker.ChatRequest{Action: "accept", Room: id})
	if rejoined.Rooms[1].Board.Bound || len(agent(b, inbox, true)["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("human-only rejoin exposed the shared project to its team coordinator")
	}
	mapped := human(b, broker.ChatRequest{Action: "map_project", Room: id, Op: southKey})
	if !mapped.Rooms[1].Board.Bound || agent(b, inbox, true)["unread"] != 0 || len(human(b, broker.ChatRequest{Action: "history", Room: board}).Posts) != 0 {
		t.Fatal("rejoin exposed an earlier membership")
	}
	check(b.store.RemoveProject("Game"))
	if room := human(b, general).Rooms[1]; room.Mapped || room.Board.Bound || room.ProjectKey != "" {
		t.Fatal("removed invited project retained its mapping")
	}
}

func TestTeamChatFirstOpen(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	a, _ := netComputer(t, ctx, "Host")
	b, _ := netComputer(t, ctx, "Laptop")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a.server.SetTeamNetworkName(func() string { return "North" }, nil)
	check(a.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	invite, err := a.server.Invite(a.server.Status().Host.Addresses[0])
	check(err)
	check(b.server.Connect(ctx, invite.Code, "Laptop"))
	check(a.server.EnrollTeam(ctx, "", "Studio", ""))
	call := func(s *Supervisor, q broker.ChatRequest) chatWindow {
		t.Helper()
		data, _ := json.Marshal(q)
		res, err := s.TeamChat(ctx, data)
		check(err)
		return res.(chatWindow)
	}
	open := broker.ChatRequest{Action: "open"}
	state := broker.ChatRequest{Action: "state"}
	v := call(a, state)
	if v.State != "join" || v.Self != "" {
		t.Fatal("poll created a membership")
	}
	// Upgrade the orphaned request made from the old first-run screen.
	if call(a, broker.ChatRequest{Action: "request_link", Scope: v.Scope}).State != "pending" {
		t.Fatal("fixture link")
	}
	a1 := call(a, open)
	if a1.State != "active" || a1.Team != "Studio" || a1.Self == "" || len(a1.People) != 1 || a1.People[0].Name != "North" || call(a, open).Self != a1.Self {
		t.Fatal("first open", a1.State)
	}
	b1 := call(b, open)
	if b1.State != "link" || b1.Self != "" || len(b1.Rooms) > 0 || len(call(a, state).Devices) != 0 {
		t.Fatal("unexpected access or unsolicited request", b1.State)
	}
	req := call(b, broker.ChatRequest{Action: "request_link", Scope: b1.Scope})
	if req.State != "pending" || call(b, open).Device != req.Device || call(b, open).State != "pending" {
		t.Fatal("lost approval request")
	}
	call(a, broker.ChatRequest{Action: "approve", Scope: a1.Scope, Self: a1.Self, Link: a1.Self, Target: req.Device})
	if seen := call(b, open); seen.Self != a1.Self || len(seen.People) != 1 {
		t.Fatal("duplicate profile")
	}
	call(a, broker.ChatRequest{Action: "remove", Scope: a1.Scope, Self: a1.Self, Target: req.Device})
	if call(b, open).State != "link" {
		t.Fatal("restored removed device")
	}
}

func TestTeamChatLocalCoordinator(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	a, _ := netComputer(t, ctx, "A")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	call := func(q broker.ChatRequest) chatWindow {
		t.Helper()
		data, _ := json.Marshal(q)
		res, err := a.TeamChat(ctx, data)
		check(err)
		return res.(chatWindow)
	}
	open := broker.ChatRequest{Action: "open"}
	if v := call(broker.ChatRequest{Action: "state"}); v.State != "standalone" || v.Self != "" {
		t.Fatal("provisioned on background poll")
	}
	v := call(open)
	if !v.Local || v.Team != "" || v.State != "active" {
		t.Fatal("missing standalone chat", v.State)
	}
	history := broker.ChatRequest{Action: "history", Scope: v.Scope, Self: v.Self, Room: "all"}
	if len(call(history).Projects) != 0 {
		t.Fatal("offered project with no coordinator")
	}
	_, _, err := a.store.ClaimCoordinator("Game", "one", platform.Observation{})
	check(err)
	projects := call(history).Projects
	if len(projects) != 1 {
		t.Fatal("missing project")
	}
	room := call(broker.ChatRequest{Action: "open_project", Scope: v.Scope, Self: v.Self, Op: projects[0].Key})
	if len(room.Rooms) != 2 || !room.Rooms[1].Board.Bound {
		t.Fatal("missing personal board")
	}
	history.Room = "c:" + room.Room
	q := broker.ChatRequest{Action: "send", Scope: v.Scope, Self: v.Self, Room: history.Room, Text: "private", Audience: room.Rooms[1].Board.Audience, Op: strings.Repeat("3", 32)}
	data, _ := json.Marshal(q)
	_, err = a.TeamChat(ctx, data)
	check(err)
	if a.flushTeamChat(ctx) {
		t.Fatal("queue blocked")
	}
	inbox, err := a.ProjectConversation(ctx, "Game", "one", []byte(`{"action":"inbox"}`))
	check(err)
	if inbox.(map[string]any)["local"] != true {
		t.Fatal("missing local audience")
	}
	messages := inbox.(map[string]any)["messages"].([]broker.ChatPost)
	if len(messages) != 1 || messages[0].Text != "private" {
		t.Fatal("private message not delivered")
	}
	answer, _ := json.Marshal(core.CoordinationRequest{Action: "send", Text: "reply", Op: "answer", Audience: q.Audience, Reply: messages[0].Seq})
	_, err = a.ProjectConversation(ctx, "Game", "one", answer)
	check(err)
	if posts := call(history).Posts; len(posts) != 2 || posts[1].Text != "reply" {
		t.Fatal("missing reply")
	}
	a.server.SetTeamNetworkName(func() string { return "North" }, nil)
	a.server.SetPersonalChatHandler(a.store.LocalCoordinatorChat)
	check(a.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	history.Scope = call(open).Scope
	if h := call(history); h.NetworkName != "North" || len(h.Posts) != 2 {
		t.Fatal("network without a team", h.State, h.Problem, h.NetworkName, len(h.Posts))
	}
	check(a.server.EnrollTeam(ctx, "", "Studio", ""))
	if h := call(history); h.State != "rejected" || len(h.Posts) != 0 {
		t.Fatal("private route persisted after team join")
	}
	if _, err = a.ProjectConversation(ctx, "Game", "one", answer); err == nil {
		t.Fatal("local coordinator crossed scopes")
	}
	next := call(open)
	if next.Local || next.Team != "Studio" || len(next.Rooms) != 1 || next.Self == v.Self {
		t.Fatal("private history shared with team")
	}
}

func TestTeamChatNetworkProjects(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	host, _ := netComputer(t, ctx, "Host")
	source, _ := netComputer(t, ctx, "Source")
	reader, _ := netComputer(t, ctx, "Reader")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	host.server.SetTeamNetworkName(func() string { return "North" }, nil)
	host.server.SetPersonalChatHandler(host.store.LocalCoordinatorChat)
	check(host.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	pair := func(s *Supervisor, name string) {
		t.Helper()
		invite, e := host.server.Invite(host.server.Status().Host.Addresses[0])
		check(e)
		check(s.server.Connect(ctx, invite.Code, name))
	}
	call := func(s *Supervisor, q broker.ChatRequest) chatWindow {
		t.Helper()
		data, _ := json.Marshal(q)
		res, e := s.TeamChat(ctx, data)
		check(e)
		return res.(chatWindow)
	}
	pair(source, "Source")
	_, _, err := source.store.ClaimCoordinator("Game", "one", platform.Observation{})
	check(err)
	source.publishChatProjects(ctx)
	open := broker.ChatRequest{Action: "open"}
	v := call(host, open)
	if !v.Local || !broker.IsNetworkChat(v.Scope) || v.NetworkName != "North" || len(v.Rooms) != 2 {
		t.Fatalf("missing published project: %s (%d rooms)", v.State, len(v.Rooms))
	}
	room := v.Rooms[1]
	if room.ProjectKey != "" || room.Origin || room.Board == nil || !room.Board.Bound {
		t.Fatal("unexpected remote board")
	}
	history := broker.ChatRequest{Action: "history", Scope: v.Scope, Self: v.Self, Room: room.Board.ID}
	post := func(s *Supervisor, op, text string) {
		t.Helper()
		q := history
		q.Action, q.Audience, q.Text, q.Op = "send", room.Board.Audience, text, strings.Repeat(op, 32)
		data, _ := json.Marshal(q)
		_, e := s.TeamChat(ctx, data)
		check(e)
		if s.flushTeamChat(ctx) {
			t.Fatal("queue blocked")
		}
	}
	post(host, "1", "question")
	inbox, err := source.ProjectConversation(ctx, "Game", "one", []byte(`{"action":"inbox"}`))
	check(err)
	messages := inbox.(map[string]any)["messages"].([]broker.ChatPost)
	if len(messages) != 1 || messages[0].Text != "question" || inbox.(map[string]any)["local"] != true {
		t.Fatal("missing question")
	}
	answer, _ := json.Marshal(core.CoordinationRequest{Action: "send", Text: "reply", Op: "answer", Audience: room.Board.Audience, Reply: messages[0].Seq})
	_, err = source.ProjectConversation(ctx, "Game", "one", answer)
	check(err)
	// A newly paired computer can open existing history without local setup.
	pair(reader, "Reader")
	if r := call(reader, open); !r.Local || r.Self != v.Self || r.Scope != v.Scope || r.NetworkName != "North" {
		t.Fatal("different identity")
	}
	conditional := history
	conditional.Op = "history-v1:"
	h := call(reader, conditional)
	if h.HistoryVersion == "" || len(h.Posts) != 2 || h.Posts[1].Text != "reply" || h.Rooms[1].Board.Unread != 1 {
		t.Fatal("missing earlier history or unread")
	}
	read := history
	read.Action, read.Read = "read", h.Posts[1].Seq
	call(reader, read)
	conditional.Op += h.HistoryVersion
	if r := call(source, conditional); !r.Unchanged || len(r.Posts) != 0 || r.Rooms[1].Board.Unread != 0 || r.Rooms[1].Board.Read != read.Read {
		t.Fatal("conditional network poll lost the shared cursor")
	}
	latest := call(source, history)
	if latest.EventCursor == "" {
		t.Fatal("paired computer missing event cursor")
	}
	watch, _ := json.Marshal(broker.ChatRequest{Action: "watch", Scope: latest.Scope, Self: latest.Self, Op: latest.EventCursor})
	watching, stopWatch := context.WithTimeout(ctx, 4*time.Second)
	defer stopWatch()
	result := make(chan any, 1)
	go func() { v, _ := source.TeamChat(watching, watch); result <- v }()
	select {
	case <-result:
		t.Fatal("idle network watch returned before a change")
	case <-time.After(75 * time.Millisecond):
	}
	start := time.Now()
	post(reader, "2", "follow-up")
	if hint, ok := (<-result).(*broker.ChatView); !ok || hint == nil || hint.State != "changed" {
		t.Fatal("paired watch missed another computer's message")
	}
	t.Log("paired watch including outbox delivery", time.Since(start))
	if r := call(source, conditional); r.Unchanged || len(r.Posts) != 3 || r.Posts[2].Text != "follow-up" {
		t.Fatal("conditional network poll missed a linked desktop post")
	}
	for _, s := range []*Supervisor{host, source, reader} {
		h := call(s, history)
		if len(h.Posts) != 3 || h.Posts[2].Text != "follow-up" || h.Rooms[1].Board.Unread != 0 || h.Rooms[1].Board.Read != read.Read {
			t.Fatal("divergent history or read state")
		}
	}
	route, ok := source.store.ProjectChatRoute("Game", "one")
	if !ok {
		t.Fatal("missing source binding")
	}
	for _, q := range []broker.ChatRequest{
		{Action: "unbind", Scope: v.Scope, Self: v.Self, Room: room.ID},
		{Action: "agent_inbox", Scope: v.Scope, Self: v.Self, Room: room.Board.ID, Link: route.Verifier},
		{Action: "history", Scope: "network:brk-0000000000000000", Self: v.Self, Room: room.Board.ID},
	} {
		r, e := reader.server.TeamChat(ctx, q)
		check(e)
		if r.State != "rejected" {
			t.Fatal("unauthorized", q.Action)
		}
	}
	// A separate checkout with the same title must not seize the first route.
	_, _, err = reader.store.ClaimCoordinator("Game", "other", platform.Observation{})
	check(err)
	reader.publishChatProjects(ctx)
	if h := call(host, history); len(h.Rooms) != 3 || h.Rooms[1].Name != h.Rooms[2].Name || len(h.Posts) != 3 {
		t.Fatal("merged projects by name")
	}
	if current, ok := source.store.ProjectChatRoute("Game", "one"); !ok || current != route {
		t.Fatal("changed prior coordinator")
	}
	other, err := reader.ProjectConversation(ctx, "Game", "other", []byte(`{"action":"inbox"}`))
	check(err)
	if len(other.(map[string]any)["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("shared messages with another project")
	}
	n, _ := reader.server.Network()
	check(host.server.Revoke(n.Self))
	if r, e := reader.server.TeamChat(ctx, history); e == nil && (r.State == "active" || len(r.Posts) > 0) {
		t.Fatal("revoked reader")
	}
}

func TestTeamCoordinatorsAcrossProjects(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	s, _ := netComputer(t, ctx, "Host")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.server.SetTeamNetworkName(func() string { return "North" }, nil)
	check(s.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	check(s.server.EnrollTeam(ctx, "", "Studio", ""))
	check(s.store.CreateProject("Website", t.TempDir()))
	check(s.store.CreateProject("Radio", t.TempDir()))
	for _, project := range []string{"Game", "Website", "Radio"} {
		_, _, err := s.store.ClaimCoordinator(project, project, platform.Observation{})
		check(err)
	}
	out, err := s.TeamChat(ctx, []byte(`{"action":"open"}`))
	check(err)
	window := out.(chatWindow)
	if len(window.Rooms) != 1 || window.Rooms[0].TeamCoordinators == nil || len(window.Rooms[0].TeamCoordinators.People) != 4 {
		t.Fatalf("expected one administrator and three coordinators without opening project rooms: %+v", window.Rooms)
	}
	call := func(project, session string, req core.CoordinationRequest) (map[string]any, error) {
		data, err := json.Marshal(req)
		check(err)
		out, err := s.ProjectConversation(ctx, project, session, data)
		if err != nil {
			return nil, err
		}
		return out.(map[string]any), nil
	}
	agent := func(project string, req core.CoordinationRequest) map[string]any {
		t.Helper()
		v, err := call(project, project, req)
		check(err)
		return v
	}
	inbox := core.CoordinationRequest{Room: "team", Action: "inbox"}
	game, website := agent("Game", inbox), agent("Website", inbox)
	if game["self"] == website["self"] {
		t.Fatal("two project coordinators on one network share an address")
	}
	status := core.CoordinationRequest{Action: "status", Op: "events-v1"}
	websiteCursor := agent("Website", status)["eventCursor"]
	radioCursor := agent("Radio", status)["eventCursor"]
	send := core.CoordinationRequest{
		Room: "team", Action: "send", Op: "cross-project", Text: "Can Website review the shared commit?",
		Audience: game["audience"].(string), Mention: website["self"].(string),
	}
	if agent("Game", send)["recorded"] != true {
		t.Fatal("team send failed")
	}
	if after := agent("Website", status); after["unread"] != 1 || after["eventCursor"] == websiteCursor {
		t.Fatal("addressed coordinator did not receive a wake", after)
	}
	if after := agent("Radio", status); after["unread"] != 0 || after["eventCursor"] != radioCursor {
		t.Fatal("team message woke an unrelated coordinator", after)
	}
	if projectInbox := agent("Website", core.CoordinationRequest{Action: "inbox"}); projectInbox["team_unread"] != 1 || len(projectInbox["messages"].([]broker.ChatPost)) != 0 {
		t.Fatal("team message leaked into the project inbox", projectInbox)
	}
	posts := agent("Website", inbox)["messages"].([]broker.ChatPost)
	if len(posts) != 1 || posts[0].Text != send.Text || posts[0].Author != game["self"] {
		t.Fatal(posts)
	}
	agent("Website", core.CoordinationRequest{Room: "team", Action: "read", Read: posts[0].Seq})
	agent("Website", core.CoordinationRequest{
		Room: "team", Action: "send", Op: "reply", Audience: website["audience"].(string),
		Text: "I can review it.", Reply: posts[0].Seq,
	})
	if got := agent("Game", inbox)["messages"].([]broker.ChatPost); len(got) != 1 || got[0].ReplyTo != posts[0].Seq {
		t.Fatal("reply did not reach the asker", got)
	}
	if got := agent("Radio", inbox)["messages"].([]broker.ChatPost); len(got) != 0 {
		t.Fatal("directed reply reached an unrelated inbox", got)
	}
	_, _, err = s.store.ClaimCoordinator("Website", "Replacement", platform.Observation{})
	check(err)
	if _, err := call("Website", "Website", inbox); err == nil {
		t.Fatal("retired project coordinator retained team access")
	}
	replacement, err := call("Website", "Replacement", inbox)
	check(err)
	if replacement["self"] != website["self"] || replacement["unread"] != 0 {
		t.Fatal("replacement lost the address or read cursor", replacement)
	}
	desktop := func(req broker.ChatRequest) chatWindow {
		t.Helper()
		req.Scope, req.Self = window.Scope, window.Self
		data, err := json.Marshal(req)
		check(err)
		out, err := s.TeamChat(ctx, data)
		check(err)
		return out.(chatWindow)
	}
	if v := desktop(broker.ChatRequest{Action: "history", Room: broker.TeamCoordinatorsRoom}); len(v.Posts) != 2 || v.Rooms[0].Unread != 0 {
		t.Fatal("team conversation was unavailable to the administrator or appeared in Administrators", v.Posts)
	}
	websiteRoute, ok := s.store.ProjectChatRoute("Website", "Replacement")
	if !ok {
		t.Fatal("missing replacement route")
	}
	if v := desktop(broker.ChatRequest{Action: "open_project", Op: websiteRoute.Key}); len(v.Rooms) != 2 || v.Rooms[1].ID != websiteRoute.Room {
		t.Fatal("opening the project did not reuse its registration")
	}
	replacement, err = call("Website", "Replacement", inbox)
	check(err)
	if replacement["self"] != website["self"] || replacement["unread"] != 0 {
		t.Fatal("opening a project changed its team address or read position", replacement)
	}
}

func TestTeamCoordinatorsAcrossNetworks(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	north, _ := netComputer(t, ctx, "North")
	south, _ := netComputer(t, ctx, "South")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for s, name := range map[*Supervisor]string{north: "North", south: "South"} {
		s.server.SetTeamNetworkName(func() string { return name }, nil)
		check(s.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	}
	check(north.server.EnrollTeam(ctx, "", "Studio", ""))
	conn, err := north.server.TeamConnection()
	check(err)
	check(south.server.EnrollTeam(ctx, "", "", conn.Link()))
	check(south.store.CreateProject("Website", t.TempDir()))
	_, _, err = north.store.ClaimCoordinator("Game", "north", platform.Observation{})
	check(err)
	_, _, err = south.store.ClaimCoordinator("Website", "south", platform.Observation{})
	check(err)
	for _, s := range []*Supervisor{north, south} {
		out, err := s.TeamChat(ctx, []byte(`{"action":"open"}`))
		check(err)
		if len(out.(chatWindow).Rooms) != 1 {
			t.Fatal("joining team chat opened a project room")
		}
	}
	call := func(s *Supervisor, project, session string, req core.CoordinationRequest) map[string]any {
		t.Helper()
		payload, err := json.Marshal(req)
		check(err)
		result, err := s.ProjectConversation(ctx, project, session, payload)
		check(err)
		return result.(map[string]any)
	}
	inbox := core.CoordinationRequest{Action: "inbox", Room: "team"}
	game := call(north, "Game", "north", inbox)
	website := call(south, "Website", "south", inbox)
	gameID, websiteID := game["self"].(string), website["self"].(string)
	seen := map[string]broker.ChatPerson{}
	for _, person := range game["people"].([]broker.ChatPerson) {
		seen[person.ID] = person
	}
	for id, name := range map[string]string{gameID: "Game («North»)", websiteID: "Website («South»)"} {
		person := seen[id]
		if person.CoordinatorIdentity == nil || person.Name != name || person.Role != "coordinator" {
			t.Fatalf("wrong cross-network roster identity for %s: %+v", name, person)
		}
		owner := seen[person.Network]
		if owner.CoordinatorIdentity == nil || owner.Role != "owner" {
			t.Fatalf("missing network participant for %s", name)
		}
	}
	if seen[gameID].Network == seen[websiteID].Network {
		t.Fatal("separate team networks shared a roster identity")
	}
	send := core.CoordinationRequest{
		Action: "send", Room: "team", Mention: websiteID, Op: "handoff",
		Audience: game["audience"].(string), Text: "When can Website take the shared assets?",
	}
	if call(north, "Game", "north", send)["recorded"] != true {
		t.Fatal("cross-network post failed")
	}
	messages := call(south, "Website", "south", inbox)["messages"].([]broker.ChatPost)
	if len(messages) != 1 || messages[0].Author != gameID || messages[0].Mention != websiteID || messages[0].Network != seen[gameID].Network {
		t.Fatalf("website did not get the directed cross-network message: %+v", messages)
	}
	reply := core.CoordinationRequest{
		Action: "send", Room: "team", Reply: messages[0].Seq, Op: "reply",
		Audience: website["audience"].(string), Text: "After the next build.",
	}
	call(south, "Website", "south", reply)
	messages = call(north, "Game", "north", inbox)["messages"].([]broker.ChatPost)
	if len(messages) != 1 || messages[0].Author != websiteID || messages[0].ReplyTo != reply.Reply ||
		messages[0].Network != seen[websiteID].Network {
		t.Fatalf("game did not get the linked cross-network reply: %+v", messages)
	}
}
