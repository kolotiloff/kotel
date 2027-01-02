package broker

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

func chatPNG(t *testing.T, width int) ChatImage {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, 1))); err != nil {
		t.Fatal(err)
	}
	return ChatImage{MIME: "image/png", Data: buf.Bytes()}
}
func TestTeamChatImages(t *testing.T) {
	good := chatPNG(t, 2)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	if !validChatImages([]ChatImage{good, {MIME: "image/jpeg", Data: buf.Bytes()}}) {
		t.Fatal("valid picture rejected")
	}
	for _, bad := range [][]ChatImage{{good, good, good, good, good}, {chatPNG(t, 2049)}, {{MIME: "image/png", Data: good.Data[:34]}}, {{MIME: "image/webp", Data: good.Data}}, {{MIME: "image/png", Data: append(good.Data, make([]byte, 112<<10)...)}}, {{MIME: "image/svg+xml", Data: []byte("<svg/>")}}} {
		if validChatImages(bad) {
			t.Fatal("accepted invalid picture")
		}
	}
}

func TestOfflineSessionArchive(t *testing.T) {
	service := newService(t, t.TempDir())
	if err := service.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	tx, err := service.broker.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	const owner, project, now = "owner", "project", 1000
	sessions := map[string]chatSession{"online": {Name: "Online", Seen: now}}
	group := chatGroup{ID: project, Seats: map[string]chatSeat{owner: {Sessions: sessions}}}
	for i := 1; i <= 43; i++ {
		id := fmt.Sprintf("session-%02d", i)
		session := chatSession{Name: id, OwnerRead: 43}
		if i == 1 {
			session.OwnerRead = 0
		}
		sessions[id] = session
		if _, err := tx.Exec("INSERT INTO chat_posts(seq,room,author,name,op,audience,text,at) VALUES (?,?,'agent','Agent',?,'private','Saved message',?)", i, id, id, now-200+i); err != nil {
			t.Fatal(err)
		}
	}
	load := func(target string) ChatRoom {
		t.Helper()
		var room ChatRoom
		if err := room.loadSessions(tx, group, owner, owner, now, sessionArchive(target, "")); err != nil {
			t.Fatal(err)
		}
		return room
	}
	check := func(target string, total, hidden int) ChatRoom {
		t.Helper()
		room := load(target)
		if len(room.Sessions) != total || room.HiddenOfflineSessions == nil || *room.HiddenOfflineSessions != hidden {
			t.Fatalf("unexpected page for %q: %d sessions, hidden %v", target, len(room.Sessions), room.HiddenOfflineSessions)
		}
		if newest, oldest := room.Sessions[1], room.Sessions[total-1]; newest.ID != "session-43" || oldest.ID != "session-01" || oldest.Unread != 1 || oldest.LatestPost == nil || oldest.LatestPost.Text != "Saved message" {
			t.Fatal("lost order or unread preview", newest, oldest)
		}
		return room
	}
	check("session-archive-v1:0::", 22, 22)
	check("session-archive-v1:20:another-project:", 22, 22)
	check("session-archive-v1:20:project:", 42, 2)
	check("session-archive-v1:40:project:", 44, 0)
	pinned := check("session-archive-v1:0:project:session-02", 23, 21)
	if pinned.Sessions[21].ID != "session-02" {
		t.Fatal("open session was dropped")
	}
	if legacy := load(""); len(legacy.Sessions) != 44 || legacy.HiddenOfflineSessions != nil {
		t.Fatal("changed the directory for an earlier client")
	}
	if sessionArchive("session-archive-v1:0::", "team") != nil || sessionArchive("forwarded-session-archive-v1:0::", "team") == nil {
		t.Fatal("paged a team directory without a compatible forwarding host")
	}
}

func TestTeamChatImagePages(t *testing.T) {
	s := newService(t, t.TempDir())
	if err := s.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	tx, err := s.broker.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Fill a byte-limited page with valid 96 KiB previews.
	bitmap := image.NewRGBA(image.Rect(0, 0, 180, 180))
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < len(bitmap.Pix); i += 4 {
		bitmap.Pix[i], bitmap.Pix[i+1], bitmap.Pix[i+2], bitmap.Pix[i+3] = byte(rng.Uint32()), byte(rng.Uint32()), byte(rng.Uint32()), 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, bitmap); err != nil {
		t.Fatal(err)
	}
	images := []ChatImage{{MIME: "image/png", Data: buf.Bytes()}}
	if !validChatImages(images) {
		t.Fatal("bad fixture")
	}
	for i := int64(1); i <= 12; i++ {
		if _, err := tx.Exec("INSERT INTO chat_posts(seq,room,author,name,op,audience,text,at) VALUES (?,'all','a','A',?,'all','',1)", i, i); err != nil {
			t.Fatal(err)
		}
		if err := storeChatImages(tx, i, images); err != nil {
			t.Fatal(err)
		}
	}
	first, err := readChatPage(tx, "", 0)
	if err != nil || !first.MoreChat || len(first.Posts) == 0 {
		t.Fatal("missing continuation", err)
	}
	last := first.Posts[len(first.Posts)-1].Seq
	rest, err := readChatPage(tx, "", last)
	if err != nil || rest.MoreChat || len(rest.Posts) == 0 || len(first.Posts)+len(rest.Posts) != 12 || rest.Posts[0].Seq != last+1 || !EqualChatImages(rest.Posts[0].Images, images) {
		t.Fatal("lost pictures between pages", err)
	}
}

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
	displayName := "Boris Volunteer"
	saved := call(b, ChatRequest{Action: "set_admin_name", Name: " " + displayName + " "})
	if saved.AdminName == nil || *saved.AdminName != displayName || saved.Self != "" {
		t.Fatal("saving a name before enrollment did not preserve the profile without joining", saved)
	}
	if _, _, err := a.TeamSync(ctx(t), conn, TeamCall{Action: "sync", Offer: TeamOffer{Network: "Design", Name: "Mac"}}); err != nil {
		t.Fatal(err)
	}
	bv := enroll(b, "Alex")
	if len(bv.Rooms[0].People) != 2 || len(bv.People) != 2 {
		t.Fatal("joined network missing before first chat open")
	}
	cv := enroll(c, "Alex")
	av := enroll(a, "A")
	if len(av.Rooms[0].People) != 3 || !slices.Contains(bv.Rooms[0].People, av.Self) {
		t.Fatal("first device did not inherit the network seat")
	}
	if bv.AdminName == nil || *bv.AdminName != displayName || cv.AdminName == nil || *cv.AdminName != "" {
		t.Fatal("administrator name was not carried to the correct enrollment", bv, cv)
	}
	found := false
	for _, p := range av.People {
		if p.ID == bv.Self && p.AdminName == displayName && p.Name != displayName {
			found = true
		}
	}
	if !found {
		t.Fatal("administrator display name did not arrive independently of the network label", av.People)
	}
	if v := call(b, ChatRequest{Action: "set_admin_name", Name: "first\nsecond"}); v.Problem != "invalid" {
		t.Fatal("accepted a multiline administrator name", v)
	}
	if v := call(b, ChatRequest{Action: "set_admin_name"}); v.AdminName == nil || *v.AdminName != "" {
		t.Fatal("failed to clear the administrator name", v)
	}
	history := ChatRequest{Action: "history", Room: "all"}
	signal := history
	signal.Op, signal.Audience = "typing-v1", av.Rooms[0].Audience
	if call(a, signal).Typing != "" {
		t.Fatal("own typing was echoed")
	}
	if v := call(b, history); v.Typing != av.Self || v.Rooms[0].Online != 2 || len(v.Posts) != 0 || v.Rooms[0].Unread != 0 {
		t.Fatal("missing typing or typing changed history")
	}
	signal.Audience = "stale"
	call(a, signal)
	if call(b, history).Typing != "" {
		t.Fatal("stale audience advertised typing")
	}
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
	call(second, ChatRequest{Action: "set_admin_name", Name: "Linked Name"})
	if v := call(a, ChatRequest{Action: "state"}); v.AdminName == nil || *v.AdminName != "Linked Name" || v.Self != av.Self {
		t.Fatal("linked device renamed a different profile or name failed to sync", v)
	}
	call(a, ChatRequest{Action: "set_admin_name"})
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
	// Once selected, another device cannot silently replace the local
	// project, even in a room with an identical title.
	localKey := strings.Repeat("9", 32)
	if call(a, ChatRequest{Action: "map_project", Room: g.ID, Op: localKey}).State != "active" ||
		call(a, ChatRequest{Action: "map_project", Room: h.ID, Op: localKey}).State != "rejected" ||
		call(second, ChatRequest{Action: "map_project", Room: g.ID, Op: strings.Repeat("8", 32)}).State != "rejected" {
		t.Fatal("local project collision")
	}
	if remote := call(second, ChatRequest{Action: "state"}).Rooms[1]; !remote.Mapped || remote.ProjectKey != "" {
		t.Fatal("device-private project association")
	}
	v := call(a, ChatRequest{Action: "state"})
	q := ChatRequest{Action: "send", Room: g.ID, Text: "review", Images: []ChatImage{chatPNG(t, 2)}, Audience: g.Audience, Op: strings.Repeat("a", 32)}
	if call(a, q).Problem != "audience" {
		t.Fatal("expanded a stale audience")
	}
	q.Audience = v.Rooms[1].Audience
	before := call(b, ChatRequest{Action: "state"})
	outside := call(c, ChatRequest{Action: "state"})
	if before.EventCursor == "" || outside.EventCursor == "" {
		t.Fatal("missing chat cursor")
	}
	waitCtx, stop := context.WithTimeout(t.Context(), 4*time.Second)
	defer stop()
	watched := make(chan *ChatView, 1)
	go func() {
		r, _ := b.TeamChat(waitCtx, ChatRequest{Action: "watch", Scope: before.Scope, Self: before.Self, Op: before.EventCursor})
		watched <- r
	}()
	select {
	case <-watched:
		t.Fatal("idle chat watch returned before a change")
	case <-time.After(75 * time.Millisecond):
	}
	q.SentAt = 1700000000
	start := time.Now()
	if !call(second, q).Recorded {
		t.Fatal("post failed")
	}
	if hint := <-watched; hint == nil || hint.State != "changed" || len(hint.Rooms) > 0 || len(hint.Posts) > 0 {
		t.Fatal("missing or nonempty chat wake")
	}
	t.Log("team watch including linked desktop send", time.Since(start))
	if call(c, ChatRequest{Action: "state"}).EventCursor != outside.EventCursor {
		t.Fatal("unrelated project woke another member")
	}
	afterSend := call(b, ChatRequest{Action: "state"}).EventCursor
	if afterSend == before.EventCursor {
		t.Fatal("watch consumed a change for other devices")
	}
	q.Action = "lookup"
	if !call(second, q).Recorded {
		t.Fatal("could not recover lost receipt")
	}
	q.Action = "send"
	if !call(a, q).Recorded {
		t.Fatal("duplicate not reconciled")
	}
	if call(b, ChatRequest{Action: "state"}).EventCursor != afterSend {
		t.Fatal("duplicate send woke watchers")
	}
	q.Images[0] = chatPNG(t, 3)
	if call(a, q).Problem != "conflict" {
		t.Fatal("changed image accepted")
	}
	q.Images[0] = chatPNG(t, 2)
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
	if len(x.Posts) != 1 || x.Posts[0].At != q.SentAt || x.Posts[0].Author != av.Self || x.Rooms[1].Unread != 1 {
		t.Fatal("incorrect delivery")
	}
	pic := ChatRequest{Action: "images", Room: g.ID, Seq: x.Posts[0].Seq}
	if len(x.Images) != 0 || x.Posts[0].ImageCount != 1 || !EqualChatImages(call(b, pic).Images, q.Images) {
		t.Fatal("picture delivery")
	}
	if call(c, pic).State != "rejected" || call(b, ChatRequest{Action: "images", Room: "all", Seq: pic.Seq}).State != "rejected" {
		t.Fatal("cross-room image")
	}
	conditional := hist
	conditional.Op = historyVersionOp
	first := call(a, conditional)
	if first.HistoryVersion == "" || first.Unchanged || len(first.Posts) != 1 {
		t.Fatal("missing initial versioned history")
	}
	conditional.Op += first.HistoryVersion
	if hit := call(a, conditional); !hit.Unchanged || len(hit.Posts) != 0 || len(hit.Rooms) == 0 {
		t.Fatal("unchanged page lost directory or fetched posts")
	}
	if call(a, hist).Posts[0].ReadBy != 0 {
		t.Fatal("delivery or own device counted as a read")
	}
	if call(b, ChatRequest{Action: "read", Read: x.Posts[0].Seq, Room: g.ID}).Rooms[1].Unread != 0 {
		t.Fatal("read cursor")
	}
	if v := call(a, conditional); v.Unchanged || v.HistoryVersion == first.HistoryVersion || len(v.Posts) != 1 || v.Posts[0].ReadBy != 1 {
		t.Fatal("stale peer receipt")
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
	beforeRemoval := call(b, ChatRequest{Action: "state"})
	call(a, ChatRequest{Action: "exclude", Room: g.ID, Target: bv.Self})
	if call(b, ChatRequest{Action: "state"}).EventCursor == beforeRemoval.EventCursor {
		t.Fatal("removal did not invalidate the directory")
	}
	if call(b, hist).State != "rejected" {
		t.Fatal("excluded user retained access")
	}
	if call(b, pic).State != "rejected" {
		t.Fatal("excluded image access")
	}
	q.Text = ""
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
	pic.Room = "all"
	pic.Seq = x.Posts[0].Seq
	if call(c, pic).State != "rejected" {
		t.Fatal("old image access")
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

	reply := ChatRequest{Action: "send", Room: "all", Op: strings.Repeat("c", 32), Text: "Looks good", Audience: call(a, ChatRequest{Action: "state"}).Rooms[0].Audience, ReplyTo: pic.Seq}
	if !call(a, reply).Recorded {
		t.Fatal("human reply")
	}
	newer := call(c, ChatRequest{Action: "history"})
	if len(newer.Posts) != 1 || newer.Posts[0].Quote != nil {
		t.Fatal("older content in new member quote")
	}
	reply.ReplyTo = 0
	if call(a, reply).Problem != "conflict" {
		t.Fatal("reply changed on retry")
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
	if after.Self != bv.Self || len(after.Posts) != 2 || after.Rooms[0].Unread != 2 {
		t.Fatal("lost membership, history or cursor during handoff", after.State)
	}
	if after.Posts[1].ReplyTo != pic.Seq || after.Posts[1].Quote == nil || after.Posts[1].Quote.ImageCount != 1 {
		t.Fatal("lost reply during handoff")
	}
	if !EqualChatImages(call(b, pic).Images, q.Images) {
		t.Fatal("lost pictures during handoff")
	}
	if v := call(c, ChatRequest{Action: "project", Name: "New", People: []string{bv.Self}}); v.State != "active" || len(v.Rooms) != 2 {
		t.Fatal("a member cannot invite after handoff")
	}
	if call(a, ChatRequest{Action: "state"}).State == "active" {
		t.Fatal("old host retained chat")
	}
}

func TestTeamChatHistoryWindow(t *testing.T) {
	s := newService(t, t.TempDir())
	if err := s.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.EnrollTeam(ctx(t), "", "Studio", ""); err != nil {
		t.Fatal(err)
	}
	tx, err := s.broker.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var self, scope string
	call := func(q ChatRequest) *ChatView {
		t.Helper()
		q.Scope, q.Self, q.Room = scope, self, "all"
		v, err := exchangeChat(tx, "network", "device", q, 1000)
		if err != nil || v.State == "rejected" || len(v.Posts) > 40 {
			t.Fatal(q.Action, err)
		}
		return v
	}
	scope = call(ChatRequest{Action: "state"}).Scope
	self = call(ChatRequest{Action: "enroll", Name: "Me"}).Self
	// Interleave rooms so page boundaries cannot rely on consecutive IDs.
	_, err = tx.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<4000)
	INSERT INTO chat_posts(seq,room,author,name,op,audience,text,at)
	SELECT i,CASE i%2 WHEN 0 THEN 'all' ELSE 'other' END,CASE WHEN i=2002 THEN ? ELSE 'peer' END,'Peer',i,'all','Post',i FROM n`, self)
	if err != nil {
		t.Fatal(err)
	}
	if ack := call(ChatRequest{Action: "read", Read: 2000}); len(ack.Posts) != 0 || ack.Rooms[0].Read != 2000 {
		t.Fatal("read acknowledgment fetched a page or lost its cursor")
	}
	open := call(ChatRequest{Action: "history", FromUnread: true})
	if open.FirstUnread != 2004 || !open.More || !open.Newer || len(open.Posts) != 40 || open.Posts[8].Seq != 2004 {
		t.Fatal("wrong unread window")
	}
	earlier := call(ChatRequest{Action: "history", Before: open.Posts[0].Seq})
	later := call(ChatRequest{Action: "history", After: open.Posts[39].Seq})
	if earlier.Posts[39].Seq != open.Posts[0].Seq-2 || later.Posts[0].Seq != open.Posts[39].Seq+2 || !later.Newer {
		t.Fatal("gap at page edge")
	}
	jump := call(ChatRequest{Action: "history", Seq: 6})
	if jump.More || !jump.Newer || jump.Posts[2].Seq != 6 {
		t.Fatal("jump to quote")
	}
	call(ChatRequest{Action: "read", Read: 4000})
	tail := call(ChatRequest{Action: "history", FromUnread: true})
	if tail.FirstUnread != 0 || !tail.More || tail.Newer || tail.Posts[39].Seq != 4000 {
		t.Fatal("missing latest page")
	}
	if tail.HistoryVersion != "" {
		t.Fatal("legacy request received a version")
	}
	probe := ChatRequest{Action: "history", Op: historyVersionOp}
	probe.Op += call(probe).HistoryVersion
	if v := call(probe); !v.Unchanged || len(v.Posts) != 0 {
		t.Fatal("idle poll returned history")
	}
	for _, q := range []ChatRequest{{Before: 2000}, {After: 2000}, {Seq: 6}, {FromUnread: true}} {
		q.Action, q.Op = "history", probe.Op
		if v := call(q); v.Unchanged || len(v.Posts) == 0 {
			t.Fatal("conditional poll suppressed explicit navigation")
		}
	}
	for _, room := range []string{"other", "all"} {
		if _, err := tx.Exec("INSERT INTO chat_posts(room,author,name,op,audience,text,at) VALUES(?,?,'Me',?,'all','Post',4001)", room, self, room); err != nil {
			t.Fatal(err)
		}
		v := call(probe)
		if room == "other" && !v.Unchanged {
			t.Fatal("another room invalidated the page")
		}
		if room == "all" && (v.Unchanged || len(v.Posts) != 40 || v.Posts[39].Seq != 4002 || v.Rooms[0].Unread != 0) {
			t.Fatal("missed a post from a linked device")
		}
	}
}

func TestTeamChatTypingLifetime(t *testing.T) {
	var hints chatActivity
	history := ChatRequest{Action: "history"}
	write := ChatRequest{Action: "history", Op: "typing-v1", Audience: "board"}
	view := func(id, room string) *ChatView {
		return &ChatView{State: "active", Scope: id, Self: id, Room: room, Rooms: []ChatRoom{
			{ID: "p", People: []string{"a", "b"}, Audience: "members", Board: &ChatRoom{ID: "c:p", People: []string{"a", "b"}, Audience: "board"}},
		}}
	}
	hints.observe(write, view("a", "c:p"), 100)
	for _, test := range []struct {
		room string
		now  int64
		want string
	}{{"p", 101, ""}, {"c:p", 105, "a"}, {"c:p", 106, ""}} {
		v := view("b", test.room)
		hints.observe(history, v, test.now)
		if v.Typing != test.want {
			t.Errorf("room %s at %d: %q", test.room, test.now, v.Typing)
		}
	}
	hints.observe(write, view("a", "c:p"), 110)
	hints.observe(ChatRequest{Action: "send"}, view("a", "c:p"), 111)
	v := view("b", "c:p")
	hints.observe(history, v, 112)
	if v.Typing != "" {
		t.Fatal("send left a typing hint")
	}
}

func TestTeamChatOnlineCounts(t *testing.T) {
	var hints chatActivity
	history := ChatRequest{Action: "history"}
	agent := "c:" + strings.Repeat("a", 32)
	offline := "c:" + strings.Repeat("b", 32)
	view := func(person, device string) *ChatView {
		return &ChatView{State: "active", Self: person, Scope: device, Room: "all", Rooms: []ChatRoom{
			{ID: "all", People: []string{"a", "b", "c"}, Audience: "everyone"},
			{ID: "p", People: []string{"a", "c"}, Audience: "project", Board: &ChatRoom{
				ID: "c:p", People: []string{"a", "c", agent, offline}, Offline: []string{offline}, Audience: "board",
			}},
		}}
	}
	hints.observe(history, view("a", "one"), 100)
	hints.observe(history, view("a", "two"), 102)
	hints.observe(ChatRequest{Action: "state"}, view("c", "four"), 103)
	v := view("b", "three")
	hints.observe(history, v, 116)
	if v.Rooms[0].Online != 2 || v.Rooms[1].Online != 1 || v.Rooms[1].Board.Online != 2 {
		t.Fatal("presence must respect room membership, linked identities and active coordinators")
	}
	v = view("b", "three")
	hints.observe(history, v, 117)
	if v.Rooms[0].Online != 1 || v.Rooms[1].Online != 0 || v.Rooms[1].Board.Online != 1 {
		t.Fatal("stale person counted as online")
	}
	if got := v.Rooms[0].Presence["a"]; got.Online || got.SeenAt != 102 {
		t.Fatalf("offline person lost last activity: %+v", got)
	}
	if got := v.Rooms[0].Presence["c"]; got.Online || got.SeenAt != 0 {
		t.Fatalf("background read appeared as activity: %+v", got)
	}
	if _, exposed := v.Rooms[1].Presence["b"]; exposed {
		t.Fatal("presence exposed to a room outside the participant's audience")
	}
}

func TestTeamChatWatchGapAndCancellation(t *testing.T) {
	var events ChatEvents
	before := events.Snapshot()
	q := ChatRequest{Action: "watch", Op: before.cursor("one")}
	post := &ChatView{State: "active", Self: "one", notify: []string{"one"}}
	if err := events.Finish(t.Context(), before, ChatRequest{Action: "send"}, post); err != nil {
		t.Fatal(err)
	}
	// A send between taking the snapshot and returning the page must wake
	// both watchers, including one reconnecting after the original request.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for range 2 {
		v := &ChatView{State: "active", Self: "one"}
		if err := events.Finish(ctx, before, ChatRequest{Action: "history"}, v); err != nil || v.EventCursor != q.Op {
			t.Fatal("lost snapshot cursor")
		}
		if err := events.Finish(ctx, events.Snapshot(), q, v); err != nil || v.State != "changed" {
			t.Fatal("missed committed event", err)
		}
	}
	cancel()
	if err := events.Finish(ctx, before, q, &ChatView{State: "active", Self: "other"}); err != context.Canceled {
		t.Fatal("unrelated member wake or ignored cancellation", err)
	}
}
