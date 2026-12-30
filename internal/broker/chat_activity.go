package broker

import (
	"slices"
	"strings"
	"sync"
)

// Presence and typing ride on existing desktop history reads. Neither
// enters the chat book, outbox, transcript, unread counters or agent inbox.
// Keep one hint per authenticated device, even with multiple linked devices.
type chatActivity struct {
	mu      sync.Mutex
	seen    map[string]int64 // per person, including linked desktops only once
	devices map[string]typingHint
}

type typingHint struct {
	author, room, audience string
	until                  int64
}

func (t *chatActivity) observe(q ChatRequest, v *ChatView, now int64) {
	if v.State != "active" || v.Self == "" || v.Scope == "" || strings.Contains(v.Self, ":") {
		return
	}
	switch q.Action {
	case "open", "state", "read", "history", "send":
	default:
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for device, hint := range t.devices {
		if hint.until <= now || device == v.Scope && (q.Action == "history" || q.Action == "send") {
			delete(t.devices, device)
		}
	}
	if q.Action == "send" {
		return
	}
	// Only a foreground history read refreshes the person's presence.
	foreground := q.Action == "history" && v.Room != "" && q.Before == 0 && q.After == 0
	if foreground {
		if t.seen == nil {
			t.seen = make(map[string]int64)
		}
		for id, at := range t.seen {
			if now-at >= 24*60*60 {
				delete(t.seen, id)
			}
		}
		t.seen[v.Self] = now
	}
	for i := range v.Rooms {
		room := &v.Rooms[i]
		t.addPresence(room, now)
		if room.TeamCoordinators != nil {
			t.addPresence(room.TeamCoordinators, now)
		}
		if room.Board != nil {
			t.addPresence(room.Board, now)
		}
		if room.Workers != nil {
			t.addPresence(room.Workers, now)
		}
	}
	if !foreground {
		return
	}
	for i := range v.Rooms {
		room := &v.Rooms[i]
		if v.Room == TeamCoordinatorsRoom {
			room = room.TeamCoordinators
		} else if room.ID != v.Room {
			room = room.Board
		}
		if room == nil || room.ID != v.Room || room.Invited || room.Audience == "" || !slices.Contains(room.People, v.Self) {
			continue
		}
		// Older gateways ignore this optional history operation marker.
		// Match the exact room audience before advertising or showing a hint.
		if q.Op == "typing-v1" && q.Audience == room.Audience {
			if t.devices == nil {
				t.devices = make(map[string]typingHint)
			}
			t.devices[v.Scope] = typingHint{v.Self, room.ID, room.Audience, now + 6}
		}
		for _, id := range room.People {
			if id == v.Self {
				continue
			}
			for _, hint := range t.devices {
				if hint.author == id && hint.room == room.ID && hint.audience == room.Audience {
					v.Typing = id
					return
				}
			}
		}
		return
	}
}

func (r *ChatRoom) setPresence(id string, p ChatPresence) {
	if r.Presence == nil {
		r.Presence = make(map[string]ChatPresence)
	}
	r.Presence[id] = p
}

func (r *ChatRoom) recordAgentPresence(id string, seen, now int64, info ChatAgentInfo) {
	r.setPresence(id, ChatPresence{ChatAgentInfo: info, Online: seen != 0 && now-seen <= 90, SeenAt: seen})
}

func (t *chatActivity) addPresence(room *ChatRoom, now int64) {
	if room.Invited {
		return
	}
	for _, id := range room.People {
		p, ok := room.Presence[id]
		if !ok {
			at := t.seen[id]
			if now-at >= 24*60*60 {
				at = 0
			}
			p = ChatPresence{Online: at != 0 && now-at < 15, SeenAt: at}
			if boardRoom(id) {
				p.Online = !slices.Contains(room.Offline, id)
			}
			room.setPresence(id, p)
		}
		if p.Online {
			room.Online++
		}
	}
}
