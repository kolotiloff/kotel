package broker

import (
	"database/sql"
	"strings"
)

// These entries use the same timeline, membership boundary and transfer
// path as posts. Only the gateway can use this reserved author.
const coordinatorChange = "system:coordinator_changed"
const ordinaryPost = " AND author<>'" + coordinatorChange + "'"

// A binding is specific to one approved device, local project and active
// coordinator. Its opaque verifier never appears in history or the roster.
type chatBinding struct {
	Device, Verifier string
	Computer         string `json:",omitempty"`
	ChangedAt        int64  `json:",omitempty"`
	InheritedThrough int64  `json:",omitempty"`
	Seen             int64  `json:",omitempty"`
	Read             int64
	WorkerRead       int64 `json:",omitempty"`
	TeamRead         int64 `json:",omitempty"`
	TeamSince        int64 `json:",omitempty"`
}

func boardRoom(id string) bool { return len(id) == 34 && strings.HasPrefix(id, "c:") }

// The two conversations share membership intervals but never read cursors.
// Human participants and their coordinators have distinct author addresses.
func boardGroup(g chatGroup) chatGroup {
	b := chatGroup{ID: "c:" + g.ID, Name: g.Name, Seats: map[string]chatSeat{}}
	for id, s := range g.Seats {
		if s.Since < 0 {
			continue
		}
		b.Seats[id] = chatSeat{Since: s.Since, Read: max(s.BoardRead, s.Since)}
		if s.Agent != nil {
			b.Seats["c:"+id] = chatSeat{Since: s.Since, Read: s.Agent.Read}
		}
	}
	return b
}

func roomSummary(tx *sql.Tx, g chatGroup, who string) (ChatRoom, error) {
	s := g.Seats[who]
	r := ChatRoom{ID: g.ID, Name: g.Name, Read: s.Read}
	r.People, r.Audience = chatAudience(g)
	where := " WHERE room=? AND seq>? AND author<>?" + ordinaryPost
	args := []any{g.ID, s.Read, who}
	if boardRoom(who) || workerChatID(who) {
		where += agentDelivery
		args = append(args, who, who)
	}
	if err := tx.QueryRow("SELECT count(*) FROM chat_posts"+where, args...).Scan(&r.Unread); err != nil {
		return r, err
	}
	if r.Unread != 0 {
		p := &ChatPost{Room: g.ID}
		if err := tx.QueryRow("SELECT seq,name,author,text,at FROM chat_posts"+where+" ORDER BY seq DESC LIMIT 1", args...).Scan(&p.Seq, &p.Name, &p.Author, &p.Text, &p.At); err != nil {
			return r, err
		}
		r.Latest = p
		// A later ambient post in the same batch must not hide a mention
		// or a reply to this person. Never expose the quoted message here.
		if !boardRoom(who) && !workerChatID(who) {
			var direct ChatPost
			direct.Room = g.ID
			err := tx.QueryRow(`SELECT seq,name,author,text,at FROM chat_posts`+where+`
                AND EXISTS (SELECT 1 FROM chat_refs ref WHERE ref.seq=chat_posts.seq
                    AND (ref.mention=? OR (ref.mention='' AND EXISTS (
                        SELECT 1 FROM chat_posts parent WHERE parent.seq=ref.reply_to
                        AND parent.room=chat_posts.room AND parent.seq>? AND parent.author=?))))
                ORDER BY seq DESC LIMIT 1`, g.ID, s.Read, who, who, s.Since, who).Scan(&direct.Seq, &direct.Name, &direct.Author, &direct.Text, &direct.At)
			if err == nil {
				r.Direct = &direct
			} else if err != sql.ErrNoRows {
				return r, err
			}
		}
	}
	return r, nil
}

func boardName(book chatBook, id string) string {
	if boardRoom(id) {
		return "Координатор сети «" + book.People[id[2:]] + "»"
	}
	return book.adminLabel(id)
}
