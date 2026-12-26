package broker

import (
	"database/sql"
	"time"
)

// LocalChatScope is reserved for the desktop's private database. The supervisor
// must never forward requests with this scope to a team or a network host.
func LocalChatScope() string { return hash("local-project-coordinators") }

// LocalCoordinatorChat shares the conversation and receipt logic with team
// rooms. Its tables live in the machine store outside the transferable gateway.
func LocalCoordinatorChat(tx *sql.Tx, name string, q ChatRequest) (*ChatView, error) {
	switch q.Action {
	case "state", "enter", "open_project", "bind", "unbind":
	case "history":
		if q.Room != "all" && !boardRoom(q.Room) {
			return nil, errTeam
		}
	case "images", "read", "lookup", "send", "agent_images", "agent_status", "agent_history", "agent_read", "agent_inbox", "agent_send":
		if !boardRoom(q.Room) {
			return nil, errTeam
		}
	default:
		return nil, errTeam
	}
	if q.Action == "enter" {
		if _, err := tx.Exec(chatSchema); err != nil {
			return nil, err
		}
	}
	q.NetworkName = name
	return chatDirectory(tx, "", "local", LocalChatScope(), q, time.Now().Unix())
}
