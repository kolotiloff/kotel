package broker

import (
	"strings"
	"testing"
)

func TestTeamChatAudience(t *testing.T) {
	host := func() *Service {
		s := newService(t, t.TempDir())
		if err := s.Enable(ScopeLocal, freePort(t)); err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := host(), host()
	pair := func(server *Service, name string) *Service {
		link, err := server.Invite(server.Status().Host.Addresses[0])
		if err != nil {
			t.Fatal(err)
		}
		s := newService(t, t.TempDir())
		if err = s.Connect(ctx(t), link.Code, name); err != nil {
			t.Fatal(err)
		}
		return s
	}
	c, second, worker := pair(b, "C"), pair(a, "Laptop"), pair(b, "Worker")
	if err := a.EnrollTeam(ctx(t), "", "Studio", ""); err != nil {
		t.Fatal(err)
	}
	conn, _ := a.TeamConnection()
	if err := b.EnrollTeam(ctx(t), "", "", conn.Link()); err != nil {
		t.Fatal(err)
	}
	call := func(s *Service, q ChatRequest) *ChatView {
		t.Helper()
		v, err := s.TeamChat(ctx(t), ChatRequest{Action: "state"})
		if err != nil {
			t.Fatal(err)
		}
		q.Self, q.Scope = v.Self, v.Scope
		v, err = s.TeamChat(ctx(t), q)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	enroll := func(s *Service, name, link string) *ChatView {
		t.Helper()
		v := call(s, ChatRequest{Action: "enroll", Name: name})
		if s != a {
			if v.State != "pending" || len(v.Rooms) != 0 {
				t.Fatal("unapproved access")
			}
			call(a, ChatRequest{Action: "approve", Target: v.Device, Link: link})
			v = call(s, ChatRequest{Action: "state"})
		}
		if v.State != "active" {
			t.Fatal(v.State)
		}
		return v
	}
	if call(second, ChatRequest{Action: "state"}).State != "join" {
		t.Fatal("paired computer can create administrator")
	}
	av := enroll(a, "A", "")
	bv := enroll(b, "Alex", "")
	cv := enroll(c, "Alex", "")
	if enroll(second, "A", av.Self).Self != av.Self {
		t.Fatal("linked device has another identity")
	}
	if call(b, ChatRequest{Action: "remove", Target: av.Device}).Problem != "permission" {
		t.Fatal("non-admin management")
	}
	project := func(person string) ChatRoom {
		v := call(a, ChatRequest{Action: "project", Name: "Same", People: []string{person}})
		return v.Rooms[len(v.Rooms)-1]
	}
	g, h := project(bv.Self), project(cv.Self)
	if g.ID == h.ID {
		t.Fatal("same-name projects collided")
	}
	if v := call(b, ChatRequest{Action: "history", Room: g.ID}); v.State != "rejected" {
		t.Fatal("invitation exposed history")
	}
	call(b, ChatRequest{Action: "accept", Room: g.ID})
	call(c, ChatRequest{Action: "accept", Room: h.ID})
	v := call(a, ChatRequest{Action: "state"})
	q := ChatRequest{Action: "send", Room: g.ID, Text: "review", Audience: g.Audience, Op: strings.Repeat("a", 32)}
	if call(a, q).Problem != "audience" {
		t.Fatal("expanded a stale audience")
	}
	q.Audience = v.Rooms[1].Audience
	if !call(second, q).Recorded {
		t.Fatal("post failed")
	}
	q.Action = "lookup"
	if !call(second, q).Recorded {
		t.Fatal("could not recover lost receipt")
	}
	q.Action = "send"
	if !call(a, q).Recorded {
		t.Fatal("duplicate not reconciled")
	}
	q.Text = "other"
	if call(a, q).Problem != "conflict" {
		t.Fatal("changed operation accepted")
	}
	hist := ChatRequest{Action: "history", Room: g.ID}
	for _, client := range []*Service{c, worker} {
		x := call(client, hist)
		if x.State != "rejected" || len(x.Posts) != 0 {
			t.Fatal("foreign history")
		}
	}
	if rooms := call(c, ChatRequest{Action: "state"}).Rooms; len(rooms) != 2 || rooms[1].Unread != 0 || rooms[1].Latest != nil {
		t.Fatal("cross-room notice")
	}
	x := call(b, hist)
	if len(x.Posts) != 1 || x.Posts[0].Author != av.Self || x.Rooms[1].Unread != 1 {
		t.Fatal("incorrect delivery")
	}
	if call(b, ChatRequest{Action: "read", Read: x.Posts[0].Seq, Room: g.ID}).Rooms[1].Unread != 0 {
		t.Fatal("read cursor")
	}
	call(a, ChatRequest{Action: "exclude", Room: g.ID, Target: bv.Self})
	if call(b, hist).State != "rejected" {
		t.Fatal("excluded user retained access")
	}
	q.Room = "all"
	q.Op = strings.Repeat("b", 32)
	q.Audience = v.Rooms[0].Audience
	if !call(a, q).Recorded {
		t.Fatal("team room")
	}
	a.Close()
	a.Start()
	x = call(c, ChatRequest{Action: "history"})
	if len(x.Posts) != 1 || x.Rooms[0].Unread != 1 {
		t.Fatal("missing durable post")
	}
	call(a, ChatRequest{Action: "remove", Target: cv.Device})
	if call(c, ChatRequest{Action: "history"}).State != "rejected" {
		t.Fatal("revoked access")
	}
	if cv2 := enroll(c, "Alex", ""); cv2.Self == cv.Self || cv2.Rooms[0].Unread != 0 || len(call(c, ChatRequest{Action: "history"}).Posts) != 0 {
		t.Fatal("membership period revived")
	}
	n, _ := second.Network()
	if err := a.Revoke(n.Self); err != nil {
		t.Fatal(err)
	}
	if v, err := second.TeamChat(ctx(t), ChatRequest{Action: "state"}); err == nil && v.State == "active" {
		t.Fatal("revoked computer")
	}

	follower, err := b.TeamConnection()
	if err != nil {
		t.Fatal(err)
	}
	sync := TeamCall{Action: "sync", Offer: TeamOffer{Name: "B", Network: "Office"}}
	if _, _, err = b.TeamSync(ctx(t), follower, sync); err != nil {
		t.Fatal(err)
	}
	if err = a.LeaveTeam(ctx(t), conn.ID()); err != nil {
		t.Fatal(err)
	}
	if _, moved, err := b.TeamSync(ctx(t), follower, sync); err != nil || !moved {
		t.Fatal("handoff", moved, err)
	}
	after := call(b, ChatRequest{Action: "history"})
	if after.Admin != "" || !after.CanClaim || after.Self != bv.Self || len(after.Posts) != 1 || after.Rooms[0].Unread != 1 {
		t.Fatal("lost membership, history or cursor during handoff", after.State)
	}
	if call(c, ChatRequest{Action: "claim"}).Problem != "permission" {
		t.Fatal("paired computer claimed chat")
	}
	if call(b, ChatRequest{Action: "claim"}).Admin != bv.Self {
		t.Fatal("successor could not claim chat")
	}
	if call(a, ChatRequest{Action: "state"}).State == "active" {
		t.Fatal("old host retained chat")
	}
}
