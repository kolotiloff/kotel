package broker

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Session threads have a separate storage address. Older gateways cannot
// mistake these posts for messages in the shared project room.
type chatSession struct {
	Name, Client                            string
	Seen, OwnerRead, AgentRead, SessionRead int64
}

type ChatSession struct {
	activity   int64
	lastPost   int64
	Worker     string    `json:"worker,omitempty"`
	Audience   string    `json:"audience"`
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Client     string    `json:"client"`
	Online     bool      `json:"online"`
	SeenAt     int64     `json:"seenAt,omitempty"`
	Unread     int       `json:"unread"`
	Latest     int64     `json:"latestSeq"`
	LatestPost *ChatPost `json:"latest,omitempty"`
}

const (
	offlineSessionPageSize        = 20
	sessionArchivePrefix          = "session-archive-v1:"
	forwardedSessionArchivePrefix = "forwarded-" + sessionArchivePrefix
)

// chatSessionArchive opts a desktop into a bounded offline directory.
// Extra expands only the named project. Keep preserves an open private thread.
type chatSessionArchive struct {
	project string
	extra   int
	keep    string
}

// Read requests can use their existing Target field so an older host can
// still forward them through its strict JSON decoder.
func sessionArchive(target, team string) *chatSessionArchive {
	payload, ok := strings.CutPrefix(target, sessionArchiveTargetPrefix(team))
	if !ok {
		return nil
	}
	fields := strings.SplitN(payload, ":", 3)
	if len(fields) != 3 {
		return nil
	}
	extra, err := strconv.Atoi(fields[0])
	if err != nil {
		return nil
	}
	return &chatSessionArchive{project: fields[1], extra: extra, keep: fields[2]}
}

func sessionArchiveTargetPrefix(team string) string {
	if team != "" {
		return forwardedSessionArchivePrefix
	}
	return sessionArchivePrefix
}

func SessionRoom(project, person, token string) string {
	return "s:" + project + ":" + hash(person+"/"+token)
}

func sessionRoom(id string) bool {
	return len(id) == 99 && strings.HasPrefix(id, "s:") && id[34] == ':' &&
		hexKey.MatchString(id[2:34]+id[2:34]) && hexKey.MatchString(id[35:])
}

func IsProjectSessionRoom(project, id string) bool {
	return sessionRoom(id) && id[2:34] == project
}

func (room *ChatRoom) loadSessions(tx *sql.Tx, group chatGroup, person, viewer string, now int64, archive *chatSessionArchive) error {
	const unread = "SELECT count(*),coalesce(max(seq),0) FROM chat_posts WHERE room=? AND seq>? AND author<>?"
	const unreadAndActivity = `
		SELECT unread.count, unread.latest, coalesce(last.seq,0), coalesce(last.at,0)
		FROM (SELECT count(*) AS count, coalesce(max(seq),0) AS latest
		      FROM chat_posts WHERE room=? AND seq>? AND author<>?) AS unread
		LEFT JOIN (SELECT seq,at FROM chat_posts WHERE room=? AND seq>? ORDER BY seq DESC LIMIT 1) AS last ON 1`
	member := group.Seats[person]
	out := make([]ChatSession, 0, len(member.Sessions))
	for id, session := range member.Sessions {
		rc := ChatSession{ID: id, Audience: hash(id), Name: session.Name, Client: session.Client, Online: session.Seen > now-90, SeenAt: session.Seen}
		through := session.OwnerRead
		if viewer != person {
			through = session.AgentRead
		}
		var err error
		if archive != nil && !rc.Online {
			var lastAt int64
			err = tx.QueryRow(unreadAndActivity, id, max(through, member.Since), viewer, id, member.Since).
				Scan(&rc.Unread, &rc.Latest, &rc.lastPost, &lastAt)
			rc.activity = max(session.Seen, lastAt)
		} else {
			err = tx.QueryRow(unread, id, max(through, member.Since), viewer).Scan(&rc.Unread, &rc.Latest)
		}
		if err != nil {
			return err
		}
		out = append(out, rc)
	}
	slices.SortFunc(out, func(a, b ChatSession) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		if archive != nil && !a.Online {
			if order := cmp.Compare(b.activity, a.activity); order != 0 {
				return order
			}
			if order := cmp.Compare(b.lastPost, a.lastPost); order != 0 {
				return order
			}
		}
		if order := strings.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	if archive != nil {
		extra := 0
		if archive.project == group.ID {
			extra = min(max(archive.extra, 0), len(out))
		}
		offline := 0
		hidden := 0
		out = slices.DeleteFunc(out, func(session ChatSession) bool {
			if session.Online {
				return false
			}
			if offline < offlineSessionPageSize {
				offline++
				return false
			}
			if session.Unread > 0 || session.ID == archive.keep {
				return false
			}
			if extra > 0 {
				extra--
				return false
			}
			hidden++
			return true
		})
		room.HiddenOfflineSessions = &hidden
	}
	for i := range out {
		session := &out[i]
		if viewer == person && session.Latest > 0 {
			p := &ChatPost{Seq: session.Latest, Room: session.ID}
			if err := tx.QueryRow("SELECT author,name,text,at FROM chat_posts WHERE room=? AND seq=?", session.ID, session.Latest).Scan(&p.Author, &p.Name, &p.Text, &p.At); err != nil {
				return err
			}
			session.LatestPost = p
		}
	}
	room.Sessions = out
	return nil
}

func exchangeSession(tx *sql.Tx, book chatBook, device ChatDevice, source string, q ChatRequest, view *ChatView, now int64) (*ChatView, error) {
	reject := func(problem string) (*ChatView, error) { return &ChatView{State: "rejected", Problem: problem}, nil }
	project := q.Room[2:34]
	var group chatGroup
	for _, g := range book.Groups {
		if g.ID == project {
			group = g
			break
		}
	}
	member, allowed := group.Seats[device.Person]
	if group.TeamOnly || !allowed || member.Since < 0 {
		return reject("membership")
	}

	who, name := device.Person, book.adminLabel(device.Person)
	worker := strings.HasPrefix(q.Action, "session_")
	agent := strings.HasPrefix(q.Action, "agent_")
	session, exists := member.Sessions[q.Room]
	action := q.Action
	switch {
	case worker:
		if !hexKey.MatchString(q.Link+q.Link) || q.Room != SessionRoom(project, who, q.Link) {
			return reject("permission")
		}
		action = strings.TrimPrefix(action, "session_")
		who = "s:" + q.Room[35:]
		if !exists && action == "join" {
			if len(member.Sessions) >= 128 || !validDeviceName(q.Name) || q.Target != "" && !validDeviceName(q.Target) {
				return reject("invalid")
			}
			label := q.Target
			if label == "" {
				label = q.Name + " 1"
			}
			for n := 2; sessionNameUsed(member.Sessions, label); n++ {
				base := q.Target
				if base == "" {
					base = q.Name
				}
				label = base + " " + strconv.Itoa(n)
			}
			session = chatSession{Name: label, Client: q.Name, OwnerRead: member.Since, AgentRead: member.Since, SessionRead: member.Since}
			exists = true
		}
		name = session.Name
	case agent:
		if group.Source != source || member.Agent == nil || member.Agent.Device != device.ID || member.Agent.Verifier != q.Link {
			return reject("permission")
		}
		action = strings.TrimPrefix(action, "agent_")
		who, name = "c:"+who, boardName(book, "c:"+who)
	default:
		if action != "history" && action != "read" && action != "send" && action != "lookup" {
			return reject("action")
		}
	}
	if !exists {
		return reject("session")
	}
	view.Room, view.Self = q.Room, who
	through := &session.OwnerRead
	if worker {
		through = &session.SessionRead
	} else if agent {
		through = &session.AgentRead
	}
	changed := false
	if worker {
		switch {
		case action == "leave":
			var hasPosts bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM chat_posts WHERE room=? AND seq>?)", q.Room, member.Since).Scan(&hasPosts); err != nil {
				return nil, err
			}
			if !hasPosts {
				delete(member.Sessions, q.Room)
				group.Seats[device.Person] = member
				return view, saveTeamValue(tx, "chat_book", book)
			}
			session.Seen, changed = 0, true
		case action == "join" || now-session.Seen >= 20:
			session.Seen, changed = now, true
		}
	}
	switch action {
	case "join", "leave", "heartbeat":
	case "send", "lookup":
		if !worker && !agent && !q.ValidPost() {
			return reject("invalid")
		}
		if len(q.Text) > 4096 || strings.TrimSpace(q.Text) == "" || !utf8.ValidString(q.Text) || !hexKey.MatchString(q.Op+q.Op) || q.ReplyTo < 0 || q.Mention != "" || len(q.Images) != 0 {
			return reject("invalid")
		}
		var seq, oldReply int64
		var oldRoom, oldText string
		err := tx.QueryRow("SELECT seq,room,text,coalesce(reply_to,0) FROM chat_posts LEFT JOIN chat_refs USING(seq) WHERE author=? AND op=?", who, q.Op).Scan(&seq, &oldRoom, &oldText, &oldReply)
		if err == nil {
			if oldRoom != q.Room || seq <= member.Since || oldText != q.Text || oldReply != q.ReplyTo {
				return reject("conflict")
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		} else if action == "lookup" {
			return view, nil
		} else {
			if agent && q.ReplyTo == 0 {
				return reject("reply")
			}
			if q.ReplyTo != 0 {
				var author string
				err = tx.QueryRow("SELECT author FROM chat_posts WHERE room=? AND seq=? AND seq>?", q.Room, q.ReplyTo, member.Since).Scan(&author)
				if errors.Is(err, sql.ErrNoRows) {
					return reject("reply")
				}
				if err != nil {
					return nil, err
				}
				if agent && author != "s:"+q.Room[35:] && author != device.Person || worker && author != "c:"+device.Person && author != device.Person {
					return reject("reply")
				}
			}
			res, err := tx.Exec("INSERT INTO chat_posts(room,author,name,op,audience,text,at) SELECT ?,?,?,?,?,?,? WHERE (SELECT coalesce(max(seq),0) FROM chat_posts)<100000", q.Room, who, name, q.Op, hash(q.Room), q.Text, q.postTime(now))
			if err != nil {
				return nil, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return reject("full")
			}
			seq, err = res.LastInsertId()
			if err != nil {
				return nil, err
			}
			view.notify = []string{device.Person}
			if !agent && member.Agent != nil {
				view.notify = append(view.notify, inboxKey(project, device.Person))
			}
			if err = storeChatReference(tx, seq, "", "", q.ReplyTo); err != nil {
				return nil, err
			}
		}
		view.Recorded = true
		if !agent && !worker {
			return view, nil
		}
	case "read":
		if q.Read > *through {
			var ok bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM chat_posts WHERE room=? AND seq=?)", q.Room, q.Read).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return reject("cursor")
			}
			*through, changed = q.Read, true
			view.notify = []string{device.Person}
		}
	case "history", "inbox":
		var rows *sql.Rows
		var err error
		const fields = "SELECT seq,author,name,text,at,op,coalesce(reply_to,0) FROM chat_posts LEFT JOIN chat_refs USING(seq) WHERE room=? AND seq>?"
		if !worker && !agent && action == "history" && q.Before == 0 && q.After == 0 {
			anchor := q.Seq
			if q.FromUnread && anchor == 0 {
				err = tx.QueryRow("SELECT coalesce(min(seq),0) FROM chat_posts WHERE room=? AND seq>? AND author<>?", q.Room, *through, who).Scan(&view.FirstUnread)
				if err != nil {
					return nil, err
				}
				anchor = view.FirstUnread
			}
			if anchor > 0 {
				err = tx.QueryRow("SELECT coalesce((SELECT seq FROM chat_posts WHERE room=? AND seq>? AND seq<? ORDER BY seq DESC LIMIT 1 OFFSET 8),0)", q.Room, member.Since, anchor).Scan(&q.After)
				if err != nil {
					return nil, err
				}
			}
		}
		forward := action == "history" && !agent && !worker && (q.After > 0 || q.Seq > 0 || view.FirstUnread > 0)
		switch {
		case action == "inbox":
			rows, err = tx.Query(fields+" AND author<>? ORDER BY seq LIMIT 41", q.Room, max(member.Since, *through), who)
		case forward:
			view.More = q.After > 0
			rows, err = tx.Query(fields+" ORDER BY seq LIMIT 41", q.Room, max(member.Since, q.After))
		default:
			rows, err = tx.Query(fields+" AND (?=0 OR seq<?) ORDER BY seq DESC LIMIT 41", q.Room, member.Since, q.Before, q.Before)
		}
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			if len(view.Posts) == 40 {
				if forward {
					view.Newer = true
				} else {
					view.More = true
				}
				break
			}
			p := ChatPost{Room: q.Room}
			if err := rows.Scan(&p.Seq, &p.Author, &p.Name, &p.Text, &p.At, &p.Op, &p.ReplyTo); err != nil {
				return nil, err
			}
			if agent {
				p.BeforeTakeover = p.Seq <= member.Agent.InheritedThrough
			}
			if p.Author == who {
				for reader, read := range map[string]int64{
					device.Person: session.OwnerRead, "c:" + device.Person: session.AgentRead, "s:" + q.Room[35:]: session.SessionRead,
				} {
					if reader != who && read >= p.Seq {
						p.ReadBy++
					}
				}
			}
			view.Posts = append(view.Posts, p)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if action == "history" && !forward {
			slices.Reverse(view.Posts)
		}
		for i := range view.Posts {
			p := &view.Posts[i]
			if p.ReplyTo != 0 {
				p.Quote, err = chatQuote(tx, q.Room, member.Since, p.ReplyTo)
				if err != nil {
					return nil, err
				}
			}
		}
	default:
		return reject("action")
	}
	if changed {
		if member.Sessions == nil {
			member.Sessions = make(map[string]chatSession)
		}
		member.Sessions[q.Room] = session
		group.Seats[device.Person] = member
		if err := saveTeamValue(tx, "chat_book", book); err != nil {
			return nil, err
		}
	}
	if worker || agent {
		room := ChatRoom{ID: q.Room, Name: session.Name, Audience: hash(q.Room), Read: *through}
		if action == "inbox" || action == "history" {
			if err := tx.QueryRow("SELECT count(*) FROM chat_posts WHERE room=? AND seq>? AND author<>?", q.Room, *through, who).Scan(&room.Unread); err != nil {
				return nil, err
			}
		}
		view.Rooms = []ChatRoom{room}
		return view, nil
	}
	// The desktop still needs the ordinary project directory while viewing a thread.
	target := q.Target
	if archive := sessionArchive(target, view.Team); archive != nil {
		target = sessionArchiveTargetPrefix(view.Team) + strconv.Itoa(archive.extra) + ":" + archive.project + ":" + q.Room
	}
	current, err := chatDirectory(tx, view.Team, device.Network, view.Scope, source, ChatRequest{
		Action: "state", Scope: view.Scope, NetworkName: view.NetworkName, Target: target,
	}, now)
	if err != nil {
		return nil, err
	}
	current.notify = view.notify
	current.Room, current.Posts, current.More = q.Room, view.Posts, view.More
	current.FirstUnread, current.Newer = view.FirstUnread, view.Newer
	return current, nil
}

func sessionNameUsed(sessions map[string]chatSession, name string) bool {
	for _, session := range sessions {
		if session.Name == name {
			return true
		}
	}
	return false
}
