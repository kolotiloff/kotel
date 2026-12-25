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
	enroll := func(s *Service, name string) *ChatView {
		t.Helper()
		v := call(s, ChatRequest{Action: "enroll", Name: name})
		if v.State != "active" || v.Self == "" || len(v.Rooms) != 1 || v.Rooms[0].ID != "all" {
			t.Fatal("team enrollment", v.State)
		}
		return v
	}
	// The first member does not need to be on the gateway.
	bv := enroll(b, "Alex")
	cv := enroll(c, "Alex")
	av := enroll(a, "A")
	if bv.Self == cv.Self {
		t.Fatal("display name linked two people")
	}
	if call(second, ChatRequest{Action: "enroll", Name: "A", Link: av.Self}).State != "rejected" {
		t.Fatal("implicit profile link")
	}
	request := call(second, ChatRequest{Action: "request_link", Name: "A"})
	if request.State != "pending" || len(request.Rooms) != 0 || call(second, ChatRequest{Action: "history"}).State != "rejected" {
		t.Fatal("unconfirmed access")
	}
	if call(b, ChatRequest{Action: "approve", Target: request.Device, Link: av.Self}).Problem != "permission" || call(a, ChatRequest{Action: "approve", Target: request.Device, Link: bv.Self}).Problem != "permission" {
		t.Fatal("linked foreign profile")
	}
	call(a, ChatRequest{Action: "approve", Target: request.Device, Link: av.Self})
	if call(second, ChatRequest{Action: "state"}).Self != av.Self {
		t.Fatal("linked device has another identity")
	}
	if call(b, ChatRequest{Action: "remove", Target: av.Device}).Problem != "permission" || len(call(b, ChatRequest{Action: "state"}).Devices) != 0 {
		t.Fatal("foreign device management")
	}
	if call(a, ChatRequest{Action: "claim"}).State != "rejected" {
		t.Fatal("unexpected administrator privilege")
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
	if call(a, hist).Posts[0].ReadBy != 0 {
		t.Fatal("delivery or own device counted as a read")
	}
	if call(b, ChatRequest{Action: "read", Read: x.Posts[0].Seq, Room: g.ID}).Rooms[1].Unread != 0 {
		t.Fatal("read cursor")
	}
	for _, client := range []*Service{a, second} {
		if call(client, hist).Posts[0].ReadBy != 1 {
			t.Fatal("missing participant receipt")
		}
	}
	if call(b, hist).Posts[0].ReadBy != 0 {
		t.Fatal("reader count exposed to another member")
	}
	if call(b, ChatRequest{Action: "exclude", Room: g.ID, Target: av.Self}).Problem != "permission" {
		t.Fatal("removed another person's invitation")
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
	if call(a, ChatRequest{Action: "remove", Target: cv.Device}).Problem != "permission" {
		t.Fatal("gateway controls a peer")
	}
	call(c, ChatRequest{Action: "remove", Target: cv.Device})
	if call(c, ChatRequest{Action: "history"}).State != "rejected" {
		t.Fatal("revoked access")
	}
	if cv2 := enroll(c, "Alex"); cv2.Self == cv.Self || cv2.Rooms[0].Unread != 0 || len(call(c, ChatRequest{Action: "history"}).Posts) != 0 {
		t.Fatal("membership period revived")
	}
	n, _ := second.Network()
	if call(a, ChatRequest{Action: "history"}).Posts[0].ReadBy != 0 {
		t.Fatal("later membership received an old receipt")
	}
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
	if after.Self != bv.Self || len(after.Posts) != 1 || after.Rooms[0].Unread != 1 {
		t.Fatal("lost membership, history or cursor during handoff", after.State)
	}
	if v := call(c, ChatRequest{Action: "project", Name: "New", People: []string{bv.Self}}); v.State != "active" || len(v.Rooms) != 2 {
		t.Fatal("a member cannot invite after handoff")
	}
	if call(a, ChatRequest{Action: "state"}).State == "active" {
		t.Fatal("old host retained chat")
	}
}
