package broker

import (
	"encoding/json"
	"strings"
)

// An older gateway ignores the marker and returns its full worker response.
const WorkerRosterOp = "worker-roster-v1:"

// People is sorted by chatAudience. Read cursors and heartbeats do not
// change the roster. A replacement coordinator retains the public seat ID.
func workerRosterVersion(q ChatRequest, parent, room chatGroup, people []ChatPerson) string {
	type member struct {
		ChatPerson
		Device, Binding string
		Since           int64
	}
	list := make([]member, 0, len(people))
	for _, p := range people {
		id := p.ID
		m := member{ChatPerson: p, Since: room.Seats[id].Since}
		if person, ok := strings.CutPrefix(id, "c:"); ok {
			agent := parent.Seats[person].Agent
			m.Device, m.Binding = agent.Device, agent.Verifier
		}
		list = append(list, m)
	}
	data, _ := json.Marshal([]any{q.Scope, q.Room, q.Target, q.Link, list})
	return hash(string(data))
}

type workerChatSeat struct {
	ChatAgentInfo
	Device, Source, Name string
	Seen, Read           int64
}

func WorkerChatRoom(id string) bool { return workerChatID(id) }

func workerChatID(id string) bool {
	return len(id) == 34 && strings.HasPrefix(id, "w:") && hexKey.MatchString(id[2:]+id[2:])
}

func WorkerProjectKey(peer, project string) string {
	return hash("worker-project/" + peer + "/" + project)
}

func WorkerChatAuthor(id string) string { return "w:" + hash("worker-task/" + id)[:32] }

func touchChatWorker(member *chatSeat, device, source, who, name string, info ChatAgentInfo, now int64) (allowed, changed bool) {
	worker, exists := member.Workers[who]
	if exists {
		if worker.Device != device || worker.Source != source {
			return false, false
		}
		if now-worker.Seen < 30 && worker.Name == name && worker.ChatAgentInfo == info {
			return true, false
		}
	} else {
		if len(member.Workers) >= 512 {
			var oldest string
			for id, seat := range member.Workers {
				if seat.Seen <= now-90 && (oldest == "" || seat.Seen < member.Workers[oldest].Seen) {
					oldest = id
				}
			}
			if oldest == "" {
				return false, false
			}
			delete(member.Workers, oldest)
		}
		worker = workerChatSeat{Device: device, Source: source, Read: member.Since}
	}
	if member.Workers == nil {
		member.Workers = map[string]workerChatSeat{}
	}
	worker.Name, worker.ChatAgentInfo, worker.Seen = name, info, now
	member.Workers[who] = worker
	return true, true
}

func workerGroup(g chatGroup, now int64) chatGroup {
	result := chatGroup{ID: "w:" + g.ID, Name: g.Name, Seats: map[string]chatSeat{}}
	for id, s := range g.Seats {
		if s.Since < 0 {
			continue
		}
		result.Seats[id] = chatSeat{Since: s.Since, Read: max(s.WorkerRead, s.Since)}
		if s.Agent != nil {
			result.Seats["c:"+id] = chatSeat{Since: s.Since, Read: max(s.Agent.WorkerRead, s.Since)}
		}
		for workerID, worker := range s.Workers {
			if worker.Seen > now-90 {
				result.Seats[workerID] = chatSeat{Since: s.Since, Read: max(worker.Read, s.Since)}
			}
		}
	}
	return result
}

func offlineWorkerReaders(g chatGroup, post ChatPost, now int64) int {
	count := 0
	for _, seat := range g.Seats {
		if seat.Since < 0 || seat.Since >= post.Seq {
			continue
		}
		for id, worker := range seat.Workers {
			if id != post.Author && worker.Seen <= now-90 && worker.Read >= post.Seq {
				count++
			}
		}
	}
	return count
}

func projectChatName(book chatBook, g chatGroup, id string) string {
	if workerChatID(id) {
		for person, seat := range g.Seats {
			if worker, ok := seat.Workers[id]; ok {
				return worker.Name + " («" + book.People[person] + "»)"
			}
		}
	}
	return boardName(book, id)
}
