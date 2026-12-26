package broker

import (
	"context"
	"database/sql"
	"encoding/json"
)

const chatBatch = 64

type chatTransfer struct {
	ChatPost
	Audience string
	Images   []ChatImage `json:"images,omitempty"`
}

func readChatPage(tx *sql.Tx, owner string, after int64) (*transferPage, error) {
	page := new(transferPage)
	if after == 0 {
		b, e := loadChat(tx)
		if e != nil {
			return nil, e
		}
		b.withoutNetwork(owner)
		page.Book = &b
	}
	rows, e := tx.Query("SELECT seq,room,author,name,op,audience,text,at,(SELECT data FROM chat_images WHERE seq=chat_posts.seq)"+chatReferenceFields+"WHERE seq>? ORDER BY seq LIMIT ?", after, chatBatch)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		var data []byte
		var p chatTransfer
		if e = rows.Scan(&p.Seq, &p.Room, &p.Author, &p.Name, &p.Op, &p.Audience, &p.Text, &p.At, &data, &p.Mention, &p.MentionName, &p.ReplyTo); e != nil {
			return nil, e
		}
		total += len(data)
		if total > 1<<20 {
			page.MoreChat = true
			break
		}
		if data != nil && json.Unmarshal(data, &p.Images) != nil {
			return nil, errTeam
		}
		page.Posts = append(page.Posts, p)
	}
	return page, rows.Err()
}
func importChat(ctx context.Context, tx *sql.Tx, c TeamConnection, m teamMove) error {
	var after int64
	for {
		r, e := c.Call(ctx, TeamCall{Action: "chat-page", After: after, MoveID: m.ID})
		if e != nil {
			return e
		}
		if r.Page == nil || len(r.Page.Posts) > chatBatch || (r.Page.MoreChat && len(r.Page.Posts) == 0) {
			return errTeam
		}
		if after == 0 {
			b := r.Page.Book
			if b == nil || len(b.Groups) == 0 {
				return errTeam
			}
			if e = saveTeamValue(tx, "chat_book", b); e != nil {
				return e
			}
		}
		for _, p := range r.Page.Posts {
			if p.Seq <= after || len(p.Text) > 4096 || !validChatImages(p.Images) {
				return errTeam
			}
			if _, e = tx.Exec("INSERT INTO chat_posts(seq,room,author,name,op,audience,text,at) VALUES (?,?,?,?,?,?,?,?)", p.Seq, p.Room, p.Author, p.Name, p.Op, p.Audience, p.Text, p.At); e != nil {
				return e
			}
			if e = storeChatReference(tx, p.Seq, p.Mention, p.MentionName, p.ReplyTo); e != nil {
				return e
			}
			if e = storeChatImages(tx, p.Seq, p.Images); e != nil {
				return e
			}
			after = p.Seq
		}
		if len(r.Page.Posts) < chatBatch && !r.Page.MoreChat {
			return nil
		}
	}
}
