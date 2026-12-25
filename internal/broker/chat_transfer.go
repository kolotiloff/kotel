package broker

import (
	"context"
	"database/sql"
)

const chatBatch = 64

type chatTransfer struct {
	ChatPost
	Audience string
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
	rows, e := tx.Query("SELECT seq,room,author,name,op,audience,text,at FROM chat_posts WHERE seq>? ORDER BY seq LIMIT ?", after, chatBatch)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var p chatTransfer
		if e = rows.Scan(&p.Seq, &p.Room, &p.Author, &p.Name, &p.Op, &p.Audience, &p.Text, &p.At); e != nil {
			return nil, e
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
		if r.Page == nil || len(r.Page.Posts) > chatBatch {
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
			if p.Seq <= after || len(p.Text) > 4096 {
				return errTeam
			}
			if _, e = tx.Exec("INSERT INTO chat_posts(seq,room,author,name,op,audience,text,at) VALUES (?,?,?,?,?,?,?,?)", p.Seq, p.Room, p.Author, p.Name, p.Op, p.Audience, p.Text, p.At); e != nil {
				return e
			}
			after = p.Seq
		}
		if len(r.Page.Posts) < chatBatch {
			return nil
		}
	}
}
