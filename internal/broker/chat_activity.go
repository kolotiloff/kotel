package broker

import (
	"slices"
	"sync"
)

// Presence and typing ride on existing desktop history reads. Neither
// enters the chat book, outbox, transcript, unread counters or agent inbox.
// Keep one hint per authenticated device, even with multiple linked devices.
type chatActivity struct {
	mu      sync.Mutex
	online  map[string]int64 // per person, including linked desktops only once
	devices map[string]typingHint
}

type typingHint struct {
	author, room, audience string
	until                  int64
}

func (t *chatActivity) observe(q ChatRequest, v *ChatView, now int64) {
	if v.State != "active" || v.Self == "" || v.Scope == "" || (q.Action != "history" && q.Action != "send") {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for device, hint := range t.devices {
		if hint.until <= now || device == v.Scope {
			delete(t.devices, device)
		}
	}
	if q.Action != "history" || v.Room == "" || q.Before != 0 || q.After != 0 {
		return
	}
	// Background state probes and coordinator requests cannot make a
	// person appear online. Only count people in each current audience.
	if t.online == nil {
		t.online = make(map[string]int64)
	}
	for id, until := range t.online {
		if until <= now {
			delete(t.online, id)
		}
	}
	t.online[v.Self] = now + 15
	for i := range v.Rooms {
		room := &v.Rooms[i]
		t.countOnline(room)
		if room.TeamCoordinators != nil {
			t.countOnline(room.TeamCoordinators)
		}
		if room.Board != nil {
			t.countOnline(room.Board)
		}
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

func (t *chatActivity) countOnline(room *ChatRoom) {
	if room.Invited {
		return
	}
	for _, id := range room.People {
		if t.online[id] != 0 || (boardRoom(id) && !slices.Contains(room.Offline, id)) {
			room.Online++
		}
	}
}
