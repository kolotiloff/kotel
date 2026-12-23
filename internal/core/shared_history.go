package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Older titles travel only in response to a page request. The regular
// window snapshot carries just the peers that understand that request.
type HistoryPeer struct {
	Peer string `json:"peer"`
	Name string `json:"name"`
}

type SharedHistoryQuery struct {
	Project  string `json:"project"`
	Before   string `json:"before,omitempty"`
	Agent    string `json:"agent,omitempty"`
	Computer string `json:"computer,omitempty"`
}

func (q SharedHistoryQuery) Valid() bool {
	return ValidProjectName(q.Project) && (q.Agent == "" || TaskProviders[q.Agent]) &&
		(q.Before == "" || netRef.MatchString(q.Before)) && (q.Computer == "" || netRef.MatchString(q.Computer))
}

// A distinct wire type prevents accidentally sharing reports, messages,
// local file names or write capabilities in the archive index.
type SharedHistoryTitle struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Agent            string `json:"agent"`
	State            string `json:"state"`
	CreatedAt        string `json:"created_at"`
	FinishedAt       string `json:"finished_at,omitempty"`
	RunsOnPeer       string `json:"runs_on_peer,omitempty"`
	Archived         bool   `json:"archived,omitempty"`
	ActiveDurationMS *int64 `json:"active_duration_ms,omitempty"`
}

type SharedHistoryPage struct {
	State string               `json:"state"`
	Tasks []SharedHistoryTitle `json:"tasks,omitempty"`
	Next  string               `json:"next,omitempty"`
}

func historyPeers(tx *sql.Tx, project string) ([]HistoryPeer, error) {
	rows, err := tx.Query(`SELECT peer,name FROM net_peers WHERE missing_since='' AND ready<>'' AND
 json_extract(ready,'$.shared_history')=1 AND EXISTS (SELECT 1 FROM json_each(ready,'$.projects') WHERE value=?)
 ORDER BY name,peer`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var peers []HistoryPeer
	for rows.Next() {
		var p HistoryPeer
		if err := rows.Scan(&p.Peer, &p.Name); err != nil {
			return nil, err
		}
		peers = append(peers, p)
	}
	return peers, rows.Err()
}

func historyMember(tx *sql.Tx, broker, self, peer string) (NetPeer, bool, error) {
	current, err := currentBroker(tx)
	if err != nil || broker == "" || current != broker {
		return NetPeer{}, false, err
	}
	member, err := metaValue(tx, "net_self")
	if err != nil || member != self || peer == self {
		return NetPeer{}, false, err
	}
	p, found, err := netPeer(tx, peer)
	return p, found && !p.Reconnecting, err
}

func (s *Store) SharedHistorySource(broker, self, peer string, q SharedHistoryQuery) (string, error) {
	state := "unavailable"
	if !q.Valid() || !netRef.MatchString(peer) {
		return state, nil
	}
	err := s.readTx(func(tx *sql.Tx) error {
		p, ok, err := historyMember(tx, broker, self, peer)
		if err != nil || !ok || p.Ready == nil || !p.Ready.SharedHistory || !slices.Contains(p.Ready.Projects, q.Project) {
			return err
		}
		state = "offline"
		if p.Age >= 0 && p.Age < 45 || p.ContactAge != nil && *p.ContactAge < 45 {
			state = "ready"
		}
		return nil
	})
	return state, err
}

func attachedHistoryProject(tx *sql.Tx, project string) (bool, error) {
	var visible bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM projects p JOIN project_folders f ON f.project=p.name
 WHERE p.name=? AND p.removed_at IS NULL AND f.folder<>'' AND f.computer=(SELECT value FROM meta WHERE key='computer_id'))`, project).Scan(&visible)
	return visible, err
}

// Publish only visible completed tasks from this network. A page cannot
// confer access to an arbitrary ID or allow sending to an old conversation.
func (s *Store) ReadSharedHistory(broker, self, peer string, q SharedHistoryQuery) (SharedHistoryPage, error) {
	denied := SharedHistoryPage{State: "unavailable"}
	if !q.Valid() || !netRef.MatchString(peer) {
		return denied, nil
	}
	// A paired reader may request the same projects advertised by this
	// machine. A project that has been removed or detached is not a source.
	check := func(tx *sql.Tx) (bool, error) {
		_, ok, err := historyMember(tx, broker, self, peer)
		if err != nil || !ok {
			return false, err
		}
		return attachedHistoryProject(tx, q.Project)
	}
	var allowed bool
	var published []string
	err := s.readTx(func(tx *sql.Tx) error {
		ok, err := check(tx)
		if err != nil || !ok {
			return err
		}
		allowed = true
		published, err = publishedTaskIDs(tx)
		return err
	})
	if err != nil || !allowed {
		return denied, err
	}
	scope, err := s.projectStore(q.Project)
	if errors.Is(err, ErrRejected) {
		return denied, nil
	}
	if err != nil {
		return denied, err
	}
	// Seek by the stable local position even if the cursor row was hidden.
	exclude, err := json.Marshal(append([]string{}, published...))
	if err != nil {
		return denied, err
	}
	sqlText := `SELECT id,title,provider,state,created_at,COALESCE(finished_at,''),COALESCE(remote_peer,''),archive_state='archived',` + taskActiveDurationSQL + `
 FROM tasks t WHERE project=? AND hidden_at IS NULL AND state IN ` + finishedWindowStates + ` AND archive_state<>'removed'
 AND NOT ` + openConversation + ` AND origin_peer IS NULL AND (remote_peer IS NULL OR remote_broker=?)
 AND id NOT IN (SELECT value FROM json_each(?)) AND (?='' OR provider=?)
 AND (?='' OR COALESCE(remote_peer,?)=?)`
	args := []any{q.Project, broker, string(exclude), q.Agent, q.Agent, q.Computer, self, q.Computer}
	if q.Before != "" {
		sqlText += ` AND (created_at,rowid)<(SELECT created_at,rowid FROM tasks WHERE id=? AND project=?)`
		args = append(args, q.Before, q.Project)
	}
	rows, err := scope.db.Query(sqlText+` ORDER BY created_at DESC,rowid DESC LIMIT ?`, append(args, windowHistorySize+1)...)
	if err != nil {
		return denied, err
	}
	defer rows.Close()
	page := SharedHistoryPage{State: "ready"}
	for rows.Next() {
		var t SharedHistoryTitle
		if err := rows.Scan(&t.ID, &t.Title, &t.Agent, &t.State, &t.CreatedAt, &t.FinishedAt, &t.RunsOnPeer, &t.Archived, &t.ActiveDurationMS); err != nil {
			return denied, err
		}
		if len(page.Tasks) == windowHistorySize {
			page.Next = page.Tasks[windowHistorySize-1].ID
			break
		}
		t.Title = clip(t.Title, MaxSharedTitle)
		page.Tasks = append(page.Tasks, t)
	}
	if err := rows.Close(); err != nil {
		return denied, err
	}
	if err := rows.Err(); err != nil {
		return denied, err
	}
	if len(page.Tasks) == 0 {
		return page, nil
	}
	err = s.tx(func(tx *sql.Tx) error {
		ok, err := check(tx)
		allowed = ok
		if err != nil || !allowed {
			return err
		}
		for _, t := range page.Tasks {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO shared_chat_readers(broker,peer,task) VALUES(?,?,?)`, broker, peer, t.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || !allowed {
		return denied, err
	}
	return page, nil
}

// A negative check time marks an index entry. It must neither appear in
// every window snapshot nor generate background checks. The first actual
// transcript read promotes it to the ordinary retained-chat policy.
func (s *Store) RecordSharedHistory(broker, self, peer string, q SharedHistoryQuery, page SharedHistoryPage) (SharedHistoryPage, error) {
	denied := SharedHistoryPage{State: "unavailable"}
	if !q.Valid() || page.State != "ready" || len(page.Tasks) > windowHistorySize ||
		(page.Next != "" && (len(page.Tasks) == 0 || page.Next != page.Tasks[len(page.Tasks)-1].ID || page.Next == q.Before)) {
		return denied, nil
	}
	seen := map[string]bool{}
	for _, t := range page.Tasks {
		_, err := time.Parse(time.RFC3339Nano, t.CreatedAt)
		if err != nil || (q.Agent != "" && q.Agent != t.Agent) || !netRef.MatchString(t.ID) || t.ID == q.Before || seen[t.ID] || !finishedTask(t.State) || !TaskProviders[t.Agent] ||
			(t.RunsOnPeer != "" && !netRef.MatchString(t.RunsOnPeer)) || clip(t.Title, MaxSharedTitle) != t.Title {
			return denied, nil
		}
		if t.FinishedAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, t.FinishedAt); err != nil {
				return denied, nil
			}
		}
		executor := t.RunsOnPeer
		if executor == "" {
			executor = peer
		}
		if q.Computer != "" && q.Computer != executor {
			return denied, nil
		}
		seen[t.ID] = true
	}
	routes := "tasks"
	if s.split != nil {
		routes = "task_storage_routes"
	}
	out := denied
	err := s.tx(func(tx *sql.Tx) error {
		p, ok, err := historyMember(tx, broker, self, peer)
		if err != nil || !ok || p.Ready == nil || !p.Ready.SharedHistory || !slices.Contains(p.Ready.Projects, q.Project) {
			return err
		}
		out = SharedHistoryPage{State: "ready", Next: page.Next}
		for _, t := range page.Tasks {
			var skip bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM net_tasks_hidden WHERE peer=? AND task=?)
 OR EXISTS(SELECT 1 FROM `+routes+` WHERE origin_broker=? AND origin_peer=? AND origin_task=? AND project=?)`,
				peer, t.ID, broker, peer, t.ID, q.Project).Scan(&skip); err != nil {
				return err
			}
			if skip {
				continue
			}
			row := NetTask{ID: t.ID, Project: q.Project, Title: t.Title, Agent: t.Agent, State: t.State, CreatedAt: t.CreatedAt, FinishedAt: t.FinishedAt,
				RunsOnPeer: t.RunsOnPeer, Archived: t.Archived, ActiveDurationMS: t.ActiveDurationMS, Chat: true}
			raw, err := json.Marshal(row)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO shared_chat_catalog(broker,peer,task,project,name,summary,checked) VALUES(?,?,?,?,?,?,-1)
 ON CONFLICT(broker,peer,task) DO UPDATE SET summary=excluded.summary,name=excluded.name
 WHERE checked<0 AND project=excluded.project`, broker, peer, t.ID, q.Project, p.Name, string(raw)); err != nil {
				return err
			}
			// Legacy access checks report the finish but omit archive state.
			// Repair only the same finished turn, without replacing a richer
			// saved card or overriding a revisioned archive status.
			if t.Archived && t.FinishedAt != "" {
				saved, err := retainedChat(tx, broker, peer, t.ID)
				if err != nil {
					return err
				}
				if !saved.ArchiveKnown && saved.KeepOpen && saved.Project == q.Project && saved.State == t.State && saved.FinishedAt == t.FinishedAt && saved.CreatedAt == t.CreatedAt {
					saved.KeepOpen, saved.Archived = false, true
					if err := saveRetainedStatus(tx, broker, peer, saved, true); err != nil {
						return err
					}
				}
			}
			out.Tasks = append(out.Tasks, t)
		}
		return nil
	})
	return out, err
}
