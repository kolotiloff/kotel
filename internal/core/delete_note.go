package core

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const (
	noteDeleteRequest = "note_delete"
	noteStateResponse = "note_state"
)

var errNoteDeleteUnavailable = fmt.Errorf("%w: Сообщение уже нельзя вернуть", ErrRejected)

// DeleteOwnerNote withdraws a queued message. On a remote task the note
// stays visible until the executor confirms the deletion.
func (s *Store) DeleteOwnerNote(task, note string) error {
	return s.taskTx(task, func(machine, tx *sql.Tx) error {
		link, err := taskLink(tx, task)
		if errors.Is(err, ErrRejected) || link.origin != nil {
			return errNoteDeleteUnavailable
		}
		if err != nil {
			return err
		}
		var op, state string
		err = tx.QueryRow(`SELECT op_id,state FROM task_owner_notes WHERE task_id=? AND id=? AND author=?
 AND NOT EXISTS(SELECT 1 FROM task_shared_notes WHERE operation=task_owner_notes.op_id)`, task, note, AudienceOwner).Scan(&op, &state)
		if errors.Is(err, sql.ErrNoRows) {
			return errNoteDeleteUnavailable
		}
		if err != nil || state == "deleted" || state == "deleting" {
			return err
		}
		if link.remote == nil {
			return deleteQueuedNote(tx, task, op)
		}
		if state != "queued_remote" {
			return errNoteDeleteUnavailable
		}
		remote := *link.remote
		broker, err := metaValue(machine, "net_broker")
		if err != nil {
			return err
		}
		peer, found, err := netPeer(machine, remote.peer)
		if err != nil {
			return err
		}
		if broker == "" || broker != remote.broker || !found || peer.Age < 0 || peer.Age > PeerFresh {
			return fmt.Errorf("%w: Компьютер исполнителя недоступен", ErrRejected)
		}
		if err := enqueueNet(tx, remote.broker, remote.peer, noteDeleteRequest+"."+task+"."+op, task,
			netBody{Kind: noteDeleteRequest, Task: task, OpID: op}); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE task_owner_notes SET state='deleting' WHERE id=?`, note)
		return err
	})
}

func deletedNoteFingerprint(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

// Keep the operation ID and a fingerprint so a replay cannot enqueue the
// message again. Clear its text and files from the note storage.
func eraseNote(tx *sql.Tx, task, op, text string) error {
	if _, err := tx.Exec(`UPDATE task_owner_notes SET state='deleted',text=? WHERE task_id=? AND op_id=?`, deletedNoteFingerprint(text), task, op); err != nil {
		return err
	}
	return eraseNoteAttachments(tx, task, op)
}

func deleteQueuedNote(tx *sql.Tx, task, op string) error {
	var text, state string
	err := tx.QueryRow(`SELECT text,state FROM task_owner_notes WHERE task_id=? AND op_id=? AND author=?
 AND NOT EXISTS(SELECT 1 FROM task_shared_notes WHERE operation=task_owner_notes.op_id)`, task, op, AudienceOwner).Scan(&text, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return errNoteDeleteUnavailable
	}
	if err != nil || state == "deleted" {
		return err
	}
	if state != "pending" {
		return errNoteDeleteUnavailable
	}
	return eraseNote(tx, task, op, text)
}

func remoteNoteOp(from netLink, op string) string {
	return "net:" + from.broker + ":" + from.peer + ":" + op
}

func sendNoteState(tx *sql.Tx, from netLink, task, op, state string) error {
	var localSteer bool
	if state == "queued_remote" {
		var err error
		localSteer, err = localSteerEnabled(tx, task)
		if err != nil {
			return err
		}
	}
	return enqueueNet(tx, from.broker, from.peer, noteStateResponse+"."+from.task+"."+state+"."+op, task,
		netBody{Kind: noteStateResponse, Task: from.task, OpID: op, State: state, LocalSteer: localSteer})
}

func applyNoteDelete(tx *sql.Tx, from netLink, b netBody) error {
	if b.OpID == "" || len(b.OpID) > 128 {
		return nil
	}
	t, ok, err := mirrorTask(tx, from)
	if err != nil || !ok {
		return err
	}
	op, err := receivedNoteOp(tx, t.ID, b.OpID)
	if err != nil {
		return err
	}
	if op != "" {
		err = deleteQueuedNote(tx, t.ID, op)
	}
	switch {
	case op == "" || errors.Is(err, ErrRejected):
		return sendNoteState(tx, from, t.ID, b.OpID, "delete_refused")
	case err != nil:
		return err
	default:
		return sendNoteState(tx, from, t.ID, b.OpID, "deleted")
	}
}

// The task's bound origin authenticates the request. The operation is
// scoped to that task since the note's original broker or peer may change.
func receivedNoteOp(tx *sql.Tx, task, op string) (string, error) {
	rows, err := tx.Query(`SELECT op_id FROM task_owner_notes
 WHERE task_id=? AND author=? AND op_id GLOB 'net:*' AND substr(op_id,-length(?)-1)=':'||?`, task, AudienceOwner, op, op)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var match string
	for rows.Next() {
		var candidate string
		if err := rows.Scan(&candidate); err != nil {
			return "", err
		}
		if originalNoteOp(candidate) == op {
			if match != "" {
				return "", nil
			}
			match = candidate
		}
	}
	return match, rows.Err()
}

func originalNoteOp(op string) string {
	parts := strings.SplitN(op, ":", 4)
	if len(parts) == 4 && parts[0] == "net" {
		return parts[3]
	}
	return ""
}

func applyNoteState(tx *sql.Tx, task string, b netBody) error {
	var state, text, author string
	err := tx.QueryRow(`SELECT state,text,author FROM task_owner_notes WHERE task_id=? AND op_id=?`,
		task, b.OpID).Scan(&state, &text, &author)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	next := b.State
	if author == AudienceCoordinator {
		switch next {
		case "steer_requested", "steer_deferred", "steer_unknown", "steered", "delivered", "undelivered":
		default:
			return nil
		}
	} else if author != AudienceOwner || next == "steer_requested" {
		return nil
	}
	switch next {
	case "queued_remote":
		if state != "sent" {
			return nil
		}
	case "delivered", "undelivered":
		if state != "sent" && state != "queued_remote" && state != "steer_requested" && state != "steer_deferred" && state != "steer_unknown" {
			return nil
		}
	case "steer_requested":
		if state != "sent" {
			return nil
		}
	case "steer_deferred":
		if state != "steer_requested" && !(author == AudienceCoordinator && state == "sent") {
			return nil
		}
	case "steer_unknown", "steered":
		if state != "steer_requested" && state != "steer_unknown" && state != "steer_deferred" {
			return nil
		}
	case "delete_refused", "deleted":
		if state != "deleting" && state != "delete_unknown" {
			return nil
		}
		if next == "deleted" {
			return eraseNote(tx, task, b.OpID, text)
		}
	default:
		return nil
	}
	_, err = tx.Exec(`UPDATE task_owner_notes SET state=?,local_steer=? WHERE task_id=? AND op_id=?`, next, next == "queued_remote" && b.LocalSteer, task, b.OpID)
	return err
}

// Report when the worker's transaction takes or discards pending notes.
// The caller changes their local state in the same transaction.
func notifyPendingNotes(tx *sql.Tx, task, state, note string) error {
	link, err := taskLink(tx, task)
	if err != nil || link.origin == nil {
		return err
	}
	rows, err := tx.Query(`SELECT op_id FROM task_owner_notes WHERE task_id=? AND author IN (?,?) AND state='pending'
 AND (?='' OR id=?) AND NOT EXISTS(SELECT 1 FROM task_shared_notes WHERE operation=task_owner_notes.op_id)`, task, AudienceOwner, AudienceCoordinator, note, note)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ops []string
	for rows.Next() {
		var op string
		if err := rows.Scan(&op); err != nil {
			return err
		}
		if original := originalNoteOp(op); original != "" {
			ops = append(ops, original)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, op := range ops {
		if err := sendNoteState(tx, *link.origin, task, op, state); err != nil {
			return err
		}
	}
	return nil
}
