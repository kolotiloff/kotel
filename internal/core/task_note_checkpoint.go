package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

// Only coordinator text notes use the live checkpoint. Owner messages and
// attachments keep their existing delivery mechanisms.
const (
	pendingCoordinatorNote = ` AND n.author=? AND n.state='pending'
 AND NOT EXISTS(SELECT 1 FROM message_attachments AS a WHERE a.task_id=n.task_id AND a.op_id=n.op_id)`
	liveTaskNotes = ` FROM task_owner_notes AS n WHERE n.task_id=?` + pendingCoordinatorNote
)

func (s *Store) CheckTaskNotes(run, receipt string, req tasknotes.Request) (tasknotes.Checkpoint, error) {
	var result tasknotes.Checkpoint
	runTx := s.readTx
	if req.Acknowledge != "" {
		runTx = s.tx
	}
	err := runTx(func(tx *sql.Tx) error {
		r, t, err := taskRunForReceipt(tx, run, receipt)
		if err != nil {
			return err
		}
		if t.CancelRequested || r.Disposition != "" {
			return fmt.Errorf("%w: this run's tools are closed", ErrRejected)
		}
		var read bool
		if err := tx.QueryRow(`SELECT read_seen FROM task_runs WHERE id=?`, run).Scan(&read); err != nil {
			return err
		}
		if !read {
			return fmt.Errorf("%w: read_task first", ErrRejected)
		}
		if req.Acknowledge != "" {
			if err := acknowledgeTaskNote(tx, t.ID, run, req.Acknowledge); err != nil {
				return err
			}
		}
		var id, text string
		err = tx.QueryRow(`SELECT n.id,n.text`+liveTaskNotes+` ORDER BY n.created_at,n.rowid LIMIT 1`, t.ID, AudienceCoordinator).Scan(&id, &text)
		if req.Offset != 0 || req.NoteID != "" {
			if err == sql.ErrNoRows || err == nil && (req.NoteID != id || req.Offset <= 0 || req.Offset >= len(text) || !utf8.RuneStart(text[req.Offset])) {
				return fmt.Errorf("%w: page no longer available; start with check_task_notes({})", ErrRejected)
			}
		}
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		result.Note = taskNotePage(id, text, req.Offset)
		return nil
	})
	return result, err
}

func taskNotePage(id, text string, offset int) *tasknotes.Note {
	// Leave room for escaped JSON-RPC framing under native CLI result limits.
	const pageBytes = 2500
	end := min(len(text), offset+pageBytes)
	note := &tasknotes.Note{ID: id}
	for {
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		note.Text = text[offset:end]
		note.NextOffset = 0
		if end < len(text) {
			note.NextOffset = end
		}
		encoded, _ := json.Marshal(tasknotes.Checkpoint{Note: note})
		wire, _ := json.Marshal(string(encoded))
		if len(wire) <= 5000 {
			return note
		}
		end = offset + (end-offset)/2
	}
}

func acknowledgeTaskNote(tx *sql.Tx, task, run, id string) error {
	var op string
	err := tx.QueryRow(`SELECT n.op_id`+liveTaskNotes+` AND n.id=?`, task, AudienceCoordinator, id).Scan(&op)
	if errors.Is(err, sql.ErrNoRows) {
		var acknowledged bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM task_owner_notes
 WHERE id=? AND task_id=? AND run_id=? AND author=? AND state='delivered')`, id, task, run, AudienceCoordinator).Scan(&acknowledged); err != nil {
			return err
		}
		if acknowledged {
			return nil
		}
		return fmt.Errorf("%w: unknown pending coordinator note", ErrRejected)
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE task_owner_notes SET state='delivered',run_id=? WHERE id=?`, run, id); err != nil {
		return err
	}
	if original := originalNoteOp(op); original != "" {
		link, err := taskLink(tx, task)
		if err != nil {
			return err
		}
		if link.origin != nil {
			return sendNoteState(tx, *link.origin, task, original, "delivered")
		}
	}
	return nil
}

// TaskNotesPending is an advisory check at a tool boundary. The tool that
// reads the note still validates the active run and its receipt.
func (s *Store) TaskNotesPending(run string) bool {
	var pending bool
	query := `SELECT EXISTS(SELECT 1 FROM task_owner_notes AS n
 WHERE n.task_id=(SELECT task_id FROM task_runs WHERE id=? AND state='running')` + pendingCoordinatorNote + `)`
	err := s.db.QueryRow(query, run, AudienceCoordinator).Scan(&pending)
	return err == nil && pending
}
