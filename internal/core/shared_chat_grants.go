package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type retainedChatSummary struct {
	NetTask
	ArchiveKnown   bool  `json:"archive_known,omitempty"`
	StatusRevision int64 `json:"status_revision,omitempty"`
	WorkerSeenAt   int64 `json:"worker_seen_at,omitempty"`
}

func retainedChat(tx *sql.Tx, broker, peer, task string) (retainedChatSummary, error) {
	var row retainedChatSummary
	var raw string
	err := tx.QueryRow(`SELECT summary FROM shared_chat_catalog WHERE broker=? AND peer=? AND task=?`, broker, peer, task).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return row, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &row)
	}
	return row, err
}

func forgetSharedChat(tx *sql.Tx, peer, task string) error {
	if _, err := tx.Exec(`DELETE FROM shared_chat_pages WHERE peer=? AND task=?`, peer, task); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM shared_chat_catalog WHERE peer=? AND task=?`, peer, task)
	return err
}

func appendRetainedChats(tx *sql.Tx, project, routes string, peers *[]NetPeerTasks) error {
	rows, err := tx.Query(`SELECT c.peer,c.name,c.summary FROM shared_chat_catalog c WHERE c.project=? AND c.checked>=0
 AND c.broker=(SELECT value FROM meta WHERE key='net_broker')
 AND (c.peer,c.task) NOT IN (SELECT n.peer,COALESCE(json_extract(j.value,'$.id'),'') FROM net_tasks n,json_each(n.tasks) j)
 AND NOT EXISTS(SELECT 1 FROM net_tasks_hidden h WHERE h.peer=c.peer AND h.task=c.task)
 AND (c.peer,c.task) NOT IN (SELECT origin_peer,origin_task FROM `+routes+` WHERE project=? AND origin_broker=(SELECT value FROM meta WHERE key='net_broker') AND origin_peer IS NOT NULL AND origin_task IS NOT NULL)
 ORDER BY c.name,c.peer,c.task`, project, project)
	if err != nil {
		return err
	}
	defer rows.Close()
	indices := map[string]int{}
	for i, p := range *peers {
		indices[p.Peer] = i
	}
	// Normal access checks recur after 30 seconds. The worker evidence
	// expires after three intervals when a source stops confirming it.
	workerCutoff := time.Now().Add(-90 * time.Second).Unix()
	for rows.Next() {
		var peer, name, raw string
		if err := rows.Scan(&peer, &name, &raw); err != nil {
			return err
		}
		var t retainedChatSummary
		if err := json.Unmarshal([]byte(raw), &t); err != nil {
			return err
		}
		i, ok := indices[peer]
		if !ok {
			i = len(*peers)
			indices[peer] = i
			*peers = append(*peers, NetPeerTasks{Peer: peer, Name: name, Age: -1})
		}
		p := &(*peers)[i]
		p.Tasks = append(p.Tasks, t.NetTask)
		if p.RetainedTasks == nil {
			p.RetainedTasks = map[string]bool{}
		}
		p.RetainedTasks[t.ID] = t.WorkerSeenAt > workerCutoff
	}
	return rows.Err()
}

func recordRetainedChatStatus(tx *sql.Tx, broker, peer, task string, status SharedChatStatus) error {
	row, err := retainedChat(tx, broker, peer, task)
	if err != nil || row.ID == "" || status.Revision <= 0 || status.Revision < row.StatusRevision {
		return err
	}
	switch status.State {
	case "running", "waiting_coordinator", "waiting_owner", "interrupted", "blocked", "done", "failed", "cancelled":
	default:
		return nil
	}
	var observed int64
	if status.State == "running" && status.WorkerSeen {
		observed = time.Now().Unix()
	}
	changed := row.State != status.State || row.FinishedAt != status.FinishedAt || row.WorkerSeenAt != observed || row.WaitingSince != status.WaitingSince
	row.WaitingSince = status.WaitingSince
	if status.Archived != nil {
		changed = changed || !row.ArchiveKnown || row.Archived != *status.Archived || row.KeepOpen != status.KeepOpen || row.ArchiveAt != status.ArchiveAt
		row.ArchiveAt = status.ArchiveAt
		row.ArchiveKnown, row.Archived, row.KeepOpen = true, *status.Archived, status.KeepOpen
	}
	if !changed && row.StatusRevision == status.Revision {
		return nil
	}
	row.State, row.FinishedAt, row.StatusRevision = status.State, status.FinishedAt, status.Revision
	row.WorkerSeenAt = observed
	if row.State != "running" {
		row.PendingLaunch, row.WaitsForLock = false, ""
	}
	return saveRetainedStatus(tx, broker, peer, row, changed)
}

func saveRetainedStatus(tx *sql.Tx, broker, peer string, row retainedChatSummary, changed bool) error {
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE shared_chat_catalog SET summary=? WHERE broker=? AND peer=? AND task=?`,
		string(raw), broker, peer, row.ID); err != nil || !changed {
		return err
	}
	_, err = tx.Exec(`INSERT INTO window_revisions(scope,item,revision) VALUES('project',?,1)
 ON CONFLICT(scope,item) DO UPDATE SET revision=revision+1`, row.Project)
	return err
}

// SharedChatAccessCheck asks a compatible source to verify an existing read
// without building a transcript. It is outside the hex revision namespace.
const SharedChatAccessCheck = "verify-access"

type SharedChatReference struct{ Peer, Task string }

// TakeSharedChatChecks selects previously opened chats even if their card
// has aged out of the source's recent list. Rechecks use a single reader.
func (s *Store) TakeSharedChatChecks(broker, self string) ([]SharedChatReference, error) {
	var refs []SharedChatReference
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT peer, task FROM shared_chat_catalog WHERE broker=? AND broker=(SELECT value FROM meta WHERE key='net_broker')
 AND ?=(SELECT value FROM meta WHERE key='net_self') AND checked>=0 AND checked<=unixepoch()-30 ORDER BY checked,peer,task LIMIT 8`, broker, self)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r SharedChatReference
			if err := rows.Scan(&r.Peer, &r.Task); err != nil {
				rows.Close()
				return err
			}
			refs = append(refs, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, r := range refs {
			if _, err := tx.Exec(`UPDATE shared_chat_catalog SET checked=unixepoch() WHERE broker=? AND peer=? AND task=?`, broker, r.Peer, r.Task); err != nil {
				return err
			}
		}
		return nil
	})
	return refs, err
}

// DropSharedChatAccess applies an authenticated broker refusal. A late
// response for a former membership cannot delete another membership's pages.
func (s *Store) DropSharedChatAccess(broker, self, peer string) error {
	return s.tx(func(tx *sql.Tx) error {
		current, err := currentBroker(tx)
		if err != nil || current != broker {
			return err
		}
		member, err := metaValue(tx, "net_self")
		if err != nil || member != self {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM net_tasks WHERE ?='' OR peer=?`, peer, peer); err != nil {
			return err
		}
		for _, table := range []string{"shared_chat_catalog", "shared_chat_pages", "shared_chat_readers"} {
			if _, err := tx.Exec("DELETE FROM "+table+" WHERE broker=? AND (?='' OR peer=?)", broker, peer, peer); err != nil {
				return err
			}
		}
		return nil
	})
}
