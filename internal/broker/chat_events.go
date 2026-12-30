package broker

import (
	"context"
	"crypto/rand"
	"maps"
	"net/http"
	"sync"
	"time"
)

// ChatEvents belongs to one gateway or personal store. Only a change hint
// travels over a watch. Reading content always requires a fresh authorized query.
type ChatEvents struct {
	mu      sync.Mutex
	current ChatSnapshot
	wake    chan struct{}
}

// Snapshots are immutable. Take one before reading SQLite so a commit between
// the read and the next watch cannot be mistaken for an already seen change.
type ChatSnapshot struct {
	initial  string
	versions map[string]string
}

func (s ChatSnapshot) cursor(person string) string {
	if v := s.versions[person]; v != "" {
		return v
	}
	return s.initial
}

func (e *ChatEvents) Snapshot() ChatSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.wake == nil {
		e.wake = make(chan struct{})
		e.current = ChatSnapshot{rand.Text(), make(map[string]string)}
	}
	return e.current
}

func (v *ChatView) notifyRoom(g chatGroup, except string) {
	for person, seat := range g.Seats {
		if seat.Since >= 0 && person != except {
			v.notify = append(v.notify, person)
		}
	}
}

// Coordinator inboxes are scoped to one project and person. Only a post
// can change the signal. The normal inbox query still decides eligibility.
func inboxKey(project, person string) string { return project + "/" + person }

func (v *ChatView) notifyPost(g chatGroup, author, mention string) {
	for person, seat := range g.Seats {
		if seat.Since >= 0 && seat.Agent != nil && author != "c:"+person && (mention == "" || mention == "c:"+person) {
			v.notify = append(v.notify, inboxKey(g.ID, person))
		}
	}
}

func (v *ChatView) notifyWorkers(room chatGroup, author, recipient string) {
	for id := range room.Seats {
		if workerChatID(id) && id != author && (recipient == "" || recipient == id) {
			v.notify = append(v.notify, inboxKey(room.ID, id))
		}
	}
}

func (q ChatRequest) watching() bool {
	return q.Action == "watch" || q.Action == "agent_watch" || q.Action == "worker_watch"
}

func (e *ChatEvents) publish(people []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	// Bound old identities across repeated departures and enrollments.
	if len(e.current.versions) > 128*32+128 {
		e.current = ChatSnapshot{rand.Text(), make(map[string]string)}
	} else {
		e.current.versions = maps.Clone(e.current.versions)
	}
	token := rand.Text()
	for _, person := range people {
		e.current.versions[person] = token
	}
	close(e.wake)
	e.wake = make(chan struct{})
}

const chatWatchTime = 12 * time.Second

// Finish runs after commit, outside the database transaction and project sync
// lock. One commit can wake every linked desktop without consuming the event.
func (e *ChatEvents) Finish(ctx context.Context, before ChatSnapshot, q ChatRequest, v *ChatView) error {
	if v == nil {
		return nil
	}
	if len(v.notify) > 0 {
		e.publish(v.notify)
		v.notify = nil
	}
	if v.State != "active" || v.Self == "" {
		return nil
	}
	target := v.Self
	if (q.Action == "agent_status" || q.Action == "agent_watch") && boardRoom(q.Room) {
		target = inboxKey(q.Room[2:], q.Self)
	}
	if q.Action == "worker_status" || q.Action == "worker_watch" {
		target = inboxKey(q.Room, v.Self)
	}
	switch q.Action {
	case "state", "history", "enter", "enroll", "agent_status", "worker_status":
		v.EventCursor = before.cursor(target)
	case "watch", "agent_watch", "worker_watch":
		timer := time.NewTimer(chatWatchTime)
		defer timer.Stop()
		for {
			e.mu.Lock()
			changed := e.current.cursor(target) != q.Op
			wake := e.wake
			e.mu.Unlock()
			if changed {
				v.State = "changed"
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				v.State = "timeout"
				return nil
			case <-wake:
			}
		}
	}
	return nil
}

// Only the authenticated chat watch needs a longer header deadline.
func chatClient(fp string, q *ChatRequest) *http.Client {
	client := pinnedClient(fp)
	if q != nil && q.watching() {
		client.Timeout = chatWatchTime + 6*time.Second
		client.Transport.(*http.Transport).ResponseHeaderTimeout = client.Timeout
	}
	return client
}
