package broker

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// LocalChatScope is reserved for the desktop's private database. The supervisor
// must never forward requests with this scope to a team or a network host.
func LocalChatScope() string { return hash("local-project-coordinators") }

// A network conversation uses a distinct wire scope. Never forward a queued
// personal post to the team gateway or to a different personal network.
func networkChatScope(id string) string     { return "network:" + id }
func (n Network) PersonalChatScope() string { return networkChatScope(n.BrokerID) }
func IsNetworkChat(scope string) bool {
	id, ok := strings.CutPrefix(scope, "network:")
	return ok && brokerID.MatchString(id)
}
func IsPersonalChat(scope string) bool { return scope == LocalChatScope() || IsNetworkChat(scope) }

// The host supplies the authenticated peer, never a project title or a
// device chosen in the request. An empty source denotes the host itself.
type PersonalChatHandler func(ctx context.Context, name, source string, q ChatRequest) (*ChatView, error)

func (s *Service) SetPersonalChatHandler(fn PersonalChatHandler) { s.personalChat = fn }

// LocalCoordinatorChat runs in the host's machine store. All of its paired
// desktops share one human seat but only a project's source can bind an agent.
func LocalCoordinatorChat(tx *sql.Tx, name, source string, q ChatRequest) (*ChatView, error) {
	if sessionRoom(q.Room) || WorkerChatRoom(q.Room) {
		q.NetworkName = name
		return chatDirectory(tx, "", "local", LocalChatScope(), source, q, time.Now().Unix())
	}
	switch q.Action {
	case "state", "watch", "enter", "open_project", "bind", "unbind", "set_admin_name":
	case "history":
		if q.Room != "all" && !boardRoom(q.Room) {
			return nil, errTeam
		}
	case "images", "read", "lookup", "send", "agent_images", "agent_status", "agent_watch", "agent_history", "agent_read", "agent_inbox", "agent_send":
		if !boardRoom(q.Room) {
			return nil, errTeam
		}
	default:
		return nil, errTeam
	}
	if q.Action == "enter" || q.Action == "set_admin_name" {
		if _, err := tx.Exec(chatSchema); err != nil {
			return nil, err
		}
	}
	q.NetworkName = name
	return chatDirectory(tx, "", "local", LocalChatScope(), source, q, time.Now().Unix())
}
