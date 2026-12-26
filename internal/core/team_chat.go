package core

import (
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/kolotiloff/agent-messenger/internal/broker"
)

// The machine outbox has no worker, project DB or task mailbox credentials.
type ChatEnvelope struct {
	Request broker.ChatRequest `json:"request"`
	Problem string             `json:"problem,omitempty"`
}

const chatQueueKey = "team_chat_outbox_v1"

func chatQueue(raw string) (items []ChatEnvelope, err error) {
	if raw != "" {
		err = json.Unmarshal([]byte(raw), &items)
	}
	return
}
func (s *Store) ChatOutbox() ([]ChatEnvelope, error) {
	raw, e := metaValue(s.db, chatQueueKey)
	if e != nil {
		return nil, e
	}
	return chatQueue(raw)
}
func (s *Store) ChangeChatOutbox(q broker.ChatRequest, result string) error {
	return s.tx(func(tx *sql.Tx) error {
		raw, e := metaValue(tx, chatQueueKey)
		if e != nil {
			return e
		}
		items, e := chatQueue(raw)
		if e != nil {
			return e
		}
		idx := slices.IndexFunc(items, func(x ChatEnvelope) bool {
			return x.Request.Op == q.Op && x.Request.Scope == q.Scope && x.Request.Self == q.Self
		})
		switch result {
		case "queue":
			if q.Action != "send" || !q.ValidPost() {
				return ErrRejected
			}
			if idx >= 0 {
				prev := items[idx].Request
				if prev.Text != q.Text || prev.Audience != q.Audience || prev.Room != q.Room {
					return ErrRejected
				}
				return nil
			}
			if len(items) >= 64 {
				return ErrRejected
			}
			items = append(items, ChatEnvelope{Request: broker.ChatRequest{Action: "send", Self: q.Self, Scope: q.Scope, Room: q.Room, Audience: q.Audience, Op: q.Op, Text: q.Text}})
		case "sent", "dismiss":
			if idx < 0 {
				return nil
			}
			if result == "dismiss" && items[idx].Problem == "" {
				return ErrRejected
			}
			items = slices.Delete(items, idx, idx+1)
		default:
			if idx < 0 {
				return nil
			}
			items[idx].Problem = result
		}
		data, e := json.Marshal(items)
		if e != nil {
			return e
		}
		return setMeta(tx, chatQueueKey, string(data))
	})
}
