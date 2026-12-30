package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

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
				if prev.Mention != q.Mention || prev.ReplyTo != q.ReplyTo || prev.Text != q.Text || prev.Audience != q.Audience || prev.Room != q.Room || !broker.EqualChatImages(prev.Images, q.Images) {
					return ErrRejected
				}
				return nil
			}
			if len(items) >= 64 {
				return ErrRejected
			}
			items = append(items, ChatEnvelope{Request: broker.ChatRequest{Action: "send", SentAt: time.Now().Unix(), Self: q.Self, Scope: q.Scope, Room: q.Room, Audience: q.Audience, Op: q.Op, Text: q.Text, Images: q.Images, Mention: q.Mention, ReplyTo: q.ReplyTo}})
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

// ChatProject is a desktop shortcut. The random key survives a title change.
// Never use a matching name or checkout path as proof of shared membership.
type ChatProject struct {
	Local   string           `json:"-"`
	Session string           `json:"-"`
	Route   ProjectChatRoute `json:"-"`
	Key     string           `json:"key"`
	Name    string           `json:"name"`
}

const chatProjectPrefix = "team_chat_project:"

func (s *Store) ChatProjects() ([]ChatProject, error) {
	computer, err := s.ComputerID()
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT p.name,COALESCE(NULLIF(p.title,''),p.name),COALESCE(m.value,''),COALESCE(c.chat,''),coalesce(b.value,'')
 FROM projects p JOIN project_folders f ON f.project=p.name AND f.computer=?
 LEFT JOIN coordinator_chats c ON c.project=p.name
 LEFT JOIN meta b ON b.key=?||p.name LEFT JOIN meta m ON m.key=?||p.name WHERE p.removed_at IS NULL AND f.folder<>'' ORDER BY p.created_at,p.name`, computer, chatBindingPrefix, chatProjectPrefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []ChatProject
	missing := map[int]string{}
	for rows.Next() {
		var name, route string
		var project ChatProject
		if err := rows.Scan(&name, &project.Name, &project.Key, &project.Session, &route); err != nil {
			return nil, err
		}
		project.Local = name
		if route != "" && json.Unmarshal([]byte(route), &project.Route) != nil {
			return nil, ErrRejected
		}
		if project.Route.Key != project.Key {
			project.Route = ProjectChatRoute{}
		}
		if project.Key == "" {
			missing[len(projects)] = name
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(missing) == 0 {
		return projects, nil
	}
	err = s.tx(func(tx *sql.Tx) error {
		for i, name := range missing {
			id, e := newID()
			if e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT OR IGNORE INTO meta(key,value) SELECT ?,? FROM projects WHERE name=? AND removed_at IS NULL`, chatProjectPrefix+name, id, name); e != nil {
				return e
			}
			projects[i].Key, e = metaValue(tx, chatProjectPrefix+name)
			if e != nil {
				return e
			}
			if projects[i].Key == "" {
				return ErrRejected
			}
		}
		return nil
	})
	return projects, err
}

const chatBindingPrefix = "team_chat_binding:"

// The route never leaves this computer. Only a random verifier is shared
// with the gateway. Session identifies the last advertised coordinator.
// An empty session keeps the project mapping ready for its first coordinator.
type ProjectChatRoute struct {
	Scope, Self, Room, Key, Session, Verifier, Computer string
}

func (s *Store) SetProjectChatRoute(project string, r ProjectChatRoute) error {
	return s.tx(func(tx *sql.Tx) error {
		if r.Key == "" {
			_, err := tx.Exec("DELETE FROM meta WHERE key=?", chatBindingPrefix+project)
			return err
		}
		var ok bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM meta m WHERE m.key=? AND m.value=? AND COALESCE((SELECT chat FROM coordinator_chats WHERE project=?),'')=?)", chatProjectPrefix+project, r.Key, project, r.Session).Scan(&ok); e != nil {
			return e
		}
		if !ok {
			return ErrRejected
		}
		data, e := json.Marshal(r)
		if e != nil {
			return e
		}
		return setMeta(tx, chatBindingPrefix+project, string(data))
	})
}
func (s *Store) ProjectChatRoute(project, session string) (r ProjectChatRoute, ok bool) {
	if session == "" {
		return r, false
	}
	var raw, key string
	e := s.db.QueryRow("SELECT b.value,k.value FROM coordinator_chats c JOIN meta b ON b.key=? JOIN meta k ON k.key=? WHERE c.project=? AND c.chat=?", chatBindingPrefix+project, chatProjectPrefix+project, project, session).Scan(&raw, &key)
	// Only the current owner can discover a route. The supervisor must
	// rotate its verifier before serving a different session.
	ok = e == nil && json.Unmarshal([]byte(raw), &r) == nil && key == r.Key && r.Verifier != ""
	return
}

type CoordinationRequest struct {
	Files    []string `json:"files,omitempty"`
	Index    int      `json:"index,omitempty"`
	SaveAs   string   `json:"save_as,omitempty"`
	Room     string   `json:"room,omitempty"`
	Thread   string   `json:"thread,omitempty"`
	Mention  string   `json:"mention,omitempty"`
	Seq      int64    `json:"seq,omitempty"`
	Action   string   `json:"action"`
	Op       string   `json:"op_id,omitempty"`
	Text     string   `json:"text,omitempty"`
	Audience string   `json:"audience,omitempty"`
	Before   int64    `json:"before,omitempty"`
	Read     int64    `json:"through,omitempty"`
	Reply    int64    `json:"reply_to,omitempty"`
}

type WorkerTaskLink struct {
	Project string `json:"project"`
	ID      string `json:"id"`
	Title   string `json:"title"`
}

// A task launched on a paired machine may be registered under its mirror ID.
func (s *Store) WorkerTaskAuthors(ctx context.Context, project, id string) ([]string, error) {
	store, err := s.projectStore(project)
	if err != nil {
		return nil, err
	}
	authors := []string{broker.WorkerChatAuthor(id)}
	var mirror string
	err = store.db.QueryRowContext(ctx, `SELECT coalesce(remote_task,'') FROM tasks WHERE project=? AND id=?`, project, id).Scan(&mirror)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if mirror != "" {
		authors = append(authors, broker.WorkerChatAuthor(mirror))
	}
	return authors, nil
}

// Resolve on demand. A worker on another computer uses the mirror ID.
// Never match a short display suffix or trust a task ID supplied by chat.
func (s *Store) WorkerTaskLink(ctx context.Context, q broker.ChatRequest) (WorkerTaskLink, error) {
	if !broker.WorkerChatRoom(q.Target) {
		return WorkerTaskLink{}, ErrRejected
	}
	projects, err := s.ChatProjects()
	if err != nil {
		return WorkerTaskLink{}, err
	}
	links, err := s.WorkerTaskLinks(ctx, projects, q, []string{q.Target})
	if err != nil {
		return WorkerTaskLink{}, err
	}
	if link, ok := links[q.Target]; ok {
		return link, nil
	}
	return WorkerTaskLink{}, ErrRejected
}

// WorkerTaskLinks resolves visible participants in one local scan. Never send
// the task title or a local task ID to the chat gateway.
func (s *Store) WorkerTaskLinks(ctx context.Context, projects []ChatProject, q broker.ChatRequest, people []string) (map[string]WorkerTaskLink, error) {
	if !broker.WorkerChatRoom(q.Room) || q.Scope == "" || q.Self == "" {
		return nil, ErrRejected
	}
	wanted := make(map[string]bool)
	for _, id := range people {
		if broker.WorkerChatRoom(id) {
			wanted[id] = true
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	for _, p := range projects {
		route := p.Route
		if route.Scope != q.Scope || route.Self != q.Self || "w:"+route.Room != q.Room {
			continue
		}
		store, err := s.projectStore(p.Local)
		if err != nil {
			return nil, err
		}
		rows, err := store.db.QueryContext(ctx, `SELECT id,coalesce(remote_task,''),title FROM tasks WHERE project=? ORDER BY rowid DESC`, p.Local)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		links := make(map[string]WorkerTaskLink)
		for len(wanted) > 0 && rows.Next() {
			var id, mirror, title string
			if err := rows.Scan(&id, &mirror, &title); err != nil {
				return nil, err
			}
			for _, key := range []string{id, mirror} {
				if key == "" {
					continue
				}
				author := broker.WorkerChatAuthor(key)
				if wanted[author] {
					links[author] = WorkerTaskLink{Project: p.Local, ID: id, Title: title}
					delete(wanted, author)
				}
			}
		}
		return links, rows.Err()
	}
	return nil, ErrRejected
}

type WorkerChatAssignment struct {
	Task, Project, Provider, Origin, Broker, Folder string
}

// WorkerChatAssignment resolves the project from the active run. The tool
// caller supplies neither a project name nor a room ID.
func (s *Store) WorkerChatAssignment(run, receipt string) (WorkerChatAssignment, error) {
	var a WorkerChatAssignment
	store, err := s.storeForRun(run)
	if err != nil {
		return a, err
	}
	err = store.db.QueryRow(`SELECT t.id,t.project,t.provider,COALESCE(t.origin_peer,''),COALESCE(t.origin_broker,''),COALESCE(t.folder,'')
 FROM task_runs r JOIN tasks t ON t.id=r.task_id
 WHERE r.id=? AND r.receipt=? AND r.receipt<>'' AND r.state='running' AND r.identity_bound=1
 AND t.cancel_requested=0 AND COALESCE(r.disposition,'')=''`, run, receipt).Scan(&a.Task, &a.Project, &a.Provider, &a.Origin, &a.Broker, &a.Folder)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrRejected
	}
	return a, err
}

type AdministratorSessionRequest struct {
	CoordinationRequest
	ProjectRoom string `json:"project_room,omitempty"`
	Scope       string `json:"scope,omitempty"`
	Self        string `json:"self,omitempty"`
	Client      string `json:"client,omitempty"`
	Name        string `json:"name,omitempty"`
}

// LocalCoordinatorChat uses the same durable machine storage as the outbox.
// Leave a never-opened desktop untouched during notification polling.
func (s *Store) LocalCoordinatorChat(ctx context.Context, name, source string, q broker.ChatRequest) (*broker.ChatView, error) {
	if q.Action == "state" {
		raw, err := metaValue(s.db, "chat_book")
		if err != nil {
			return nil, err
		}
		if raw == "" {
			empty := ""
			return &broker.ChatView{State: "standalone", Scope: broker.LocalChatScope(), NetworkName: name, AdminName: &empty}, nil
		}
	}
	before := s.chatEvents.Snapshot()
	var v *broker.ChatView
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		v, err = broker.LocalCoordinatorChat(tx, name, source, q)
		return err
	})
	if err == nil {
		err = s.chatEvents.Finish(ctx, before, q, v)
	}
	return v, err
}
