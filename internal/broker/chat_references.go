package broker

import (
	"database/sql"
	"errors"
)

// Everyone can read history. Only the addressee sees a directed request
// in the inbox. In the workers room its reply also returns to the asker.
const agentDelivery = ` AND NOT EXISTS (
 SELECT 1 FROM chat_refs r LEFT JOIN chat_refs parent ON parent.seq=r.reply_to
 WHERE r.seq=chat_posts.seq AND ((r.mention<>'' AND r.mention<>?) OR
 (r.mention='' AND parent.mention<>'' AND chat_posts.author=parent.mention
 AND NOT ((chat_posts.room LIKE 'w:%' OR chat_posts.room='team-coordinators') AND EXISTS (
 SELECT 1 FROM chat_posts original WHERE original.seq=r.reply_to AND original.author=?)))))`

type ChatQuote struct {
	Author     string `json:"author"`
	Name       string `json:"name"`
	Text       string `json:"text"`
	ImageCount int    `json:"imageCount,omitempty"`
}

const chatReferenceFields = `,coalesce(r.mention,''),coalesce(r.label,''),coalesce(r.reply_to,0) FROM chat_posts LEFT JOIN chat_refs r USING(seq) `

func chatRecipient(id string) bool {
	return boardRoom(id) || workerChatID(id) || (len(id) == 32 && hexKey.MatchString(id+id))
}

func storeChatReference(tx *sql.Tx, seq int64, mention, label string, reply int64) error {
	if mention == "" && reply == 0 {
		return nil
	}
	if reply < 0 || reply >= seq || (mention != "" && !chatRecipient(mention)) {
		return errTeam
	}
	_, err := tx.Exec("INSERT INTO chat_refs(seq,mention,label,reply_to) VALUES(?,?,?,?)", seq, mention, label, reply)
	return err
}

// A later member can read a reply without gaining access to older messages.
// Resolve only one level and never include picture bytes in a quote.
func chatQuote(tx *sql.Tx, room string, since, seq int64) (*ChatQuote, error) {
	if seq <= since {
		return nil, nil
	}
	var q ChatQuote
	err := tx.QueryRow(`SELECT author,name,substr(text,1,160),coalesce((SELECT n FROM chat_images WHERE seq=chat_posts.seq),0)
 FROM chat_posts WHERE room=? AND seq=?`, room, seq).Scan(&q.Author, &q.Name, &q.Text, &q.ImageCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &q, err
}
