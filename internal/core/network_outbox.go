package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/updatefeed"
)

// NetPending lists the messages waiting to be sent in the network, oldest
// first.
func (s *Store) NetPending(broker string, limit int) ([]NetOutgoing, error) {
	return s.NetPendingExcept(broker, limit, nil)
}

// NetPendingExcept is NetPending without the messages to the recipients
// in skip, so a computer whose mailbox is full cannot hold back the
// messages to the others behind its own (T-137).
func (s *Store) NetPendingExcept(broker string, limit int, skip []string) ([]NetOutgoing, error) {
	if s.split != nil {
		messages, err := splitNetPending(context.Background(), s.db, s.split.open, broker, limit, skip)
		if err != nil {
			return nil, err
		}
		out := make([]NetOutgoing, 0, len(messages))
		for _, message := range messages {
			record := message.NetOutgoing
			record.file = message.file
			out = append(out, record)
		}
		return out, nil
	}
	return pendingNetMessages(context.Background(), s.db, broker, limit, skip)
}

func pendingNetMessages(ctx context.Context, db *sql.DB, broker string, limit int, skip []string) ([]NetOutgoing, error) {
	return pendingNetMessagesAfter(ctx, db, broker, limit, skip, sql.NullInt64{})
}

func pendingNetMessagesAfter(ctx context.Context, db *sql.DB, broker string, limit int, skip []string, after sql.NullInt64) ([]NetOutgoing, error) {
	query := `SELECT seq,recipient,op_id,body,kind,task_id FROM net_outbox WHERE broker=?`
	args := []any{broker}
	if after.Valid {
		query += ` AND seq>?`
		args = append(args, after.Int64)
	}
	if len(skip) > 0 {
		query += ` AND recipient NOT IN (?` + strings.Repeat(`,?`, len(skip)-1) + `)`
		for _, r := range skip {
			args = append(args, r)
		}
	}
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query+` ORDER BY seq LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NetOutgoing
	for rows.Next() {
		var m NetOutgoing
		var body string
		if err := rows.Scan(&m.Seq, &m.To, &m.OpID, &body, &m.kind, &m.task); err != nil {
			return nil, err
		}
		m.Body = []byte(body)
		out = append(out, m)
	}
	return out, rows.Err()
}

// NetSent removes a message the broker stored.
func (s *Store) NetSent(seq int64) error {
	if s.split != nil {
		return fmt.Errorf("%w: a project delivery requires its outbox identity", ErrRejected)
	}
	_, err := s.db.Exec(`DELETE FROM net_outbox WHERE seq=?`, seq)
	return err
}

// NetDeliverySent acknowledges exactly the message selected by NetPending.
func (s *Store) NetDeliverySent(message NetOutgoing) error {
	if s.split == nil {
		return acknowledgeNetDelivery(context.Background(), s.db, message)
	}
	return splitNetSent(context.Background(), s.db, s.split.open, splitNetMessage{NetOutgoing: message, file: message.file})
}

func acknowledgeNetDelivery(ctx context.Context, db *sql.DB, message NetOutgoing) error {
	const remove = `DELETE FROM net_outbox WHERE seq=? AND op_id=?`
	if message.kind != "cancel" && message.kind != "agent_install_request" {
		_, err := db.ExecContext(ctx, remove, message.Seq, message.OpID)
		return err
	}
	tx, err := beginWrite(ctx, db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, remove, message.Seq, message.OpID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	if message.kind == "agent_install_request" {
		if _, err := tx.ExecContext(ctx, `UPDATE net_agent_installs SET stage='sent'
 WHERE id=? AND peer=? AND NOT is_update AND state='waiting' AND stage IN ('','queued')`, message.task, message.To); err != nil {
			return err
		}
		return tx.Commit()
	}
	// Wake the task list when the broker accepts a stop request, before the
	// executing computer sends any task event of its own.
	if _, err := tx.ExecContext(ctx, `INSERT INTO window_revisions(scope,item,revision)
 SELECT 'project',project,1 FROM tasks WHERE id=?
 ON CONFLICT(scope,item) DO UPDATE SET revision=revision+1`, message.task); err != nil {
		return err
	}
	return tx.Commit()
}

// ReleaseAbsentOutbox retires messages aimed at a computer that is not in
// the network, once they have waited out the reconnect grace (T-174). A
// computer that is listed and reporting keeps its messages, even when its
// mailbox is full (T-137), and so does one the server still lists that has
// not reported for a while (asleep, or its program stopped): it is still in
// the network. Replies that must not be lost are parked; the rest are
// dropped. Nothing is retried.
func (s *Store) ReleaseAbsentOutbox(now time.Time) (int, []string, error) {
	cutoff := now.UTC().Add(-reconnectGrace).Format(time.RFC3339Nano)
	broker, err := metaValue(s.db, "net_broker")
	if err != nil || broker == "" {
		return 0, nil, err
	}
	rows, err := s.db.Query(`SELECT peer FROM net_peers WHERE missing_since='' OR missing_since>?`, cutoff)
	if err != nil {
		return 0, nil, err
	}
	present := map[string]bool{}
	for rows.Next() {
		var peer string
		if err := rows.Scan(&peer); err != nil {
			rows.Close()
			return 0, nil, err
		}
		present[peer] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	var n int
	var recipients []string
	seen := map[string]bool{}
	expire := func(queue *Store) error {
		messages, err := queue.absentOutbox(broker, cutoff, present)
		if err != nil {
			return err
		}
		for _, message := range messages {
			if err := queue.netUndeliverable(message.Seq, message.OpID, broker, message.To); err != nil {
				return err
			}
			n++
			if message.To != "" && !seen[message.To] {
				seen[message.To] = true
				recipients = append(recipients, message.To)
			}
		}
		return nil
	}
	err = expire(s)
	if err == nil && s.split != nil {
		err = s.eachProjectStore(expire)
	}
	return n, recipients, err
}

func (s *Store) absentOutbox(broker, cutoff string, present map[string]bool) ([]NetOutgoing, error) {
	rows, err := s.db.Query(`SELECT seq,op_id,recipient FROM net_outbox WHERE broker=? AND created_at<=? ORDER BY seq`, broker, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []NetOutgoing
	for rows.Next() {
		var m NetOutgoing
		if err := rows.Scan(&m.Seq, &m.OpID, &m.To); err != nil {
			return nil, err
		}
		if !present[m.To] {
			messages = append(messages, m)
		}
	}
	return messages, rows.Err()
}

// NetUndeliverable handles a message the broker refused because its
// recipient is not in the network any more. A start that never left fails
// its task; an answer or cancel that never arrived blocks it.
func (s *Store) NetUndeliverable(seq int64) error {
	if s.split != nil {
		return fmt.Errorf("%w: a project delivery requires its outbox identity", ErrRejected)
	}
	return s.netUndeliverable(seq, "", "", "")
}

// NetDeliveryRefused applies a broker refusal in the originating outbox.
func (s *Store) NetDeliveryRefused(message NetOutgoing) error {
	if s.split == nil {
		return s.NetUndeliverable(message.Seq)
	}
	db, err := splitOutboxDB(context.Background(), s.db, s.split.open, message.file)
	if err != nil {
		return err
	}
	return (&Store{db: db}).netUndeliverable(message.Seq, message.OpID, "", message.To)
}

func (s *Store) netUndeliverable(seq int64, opID, broker, recipient string) error {
	return s.tx(func(tx *sql.Tx) error {
		var kind, task, to, msgBroker, body, storedOp string
		err := tx.QueryRow(`SELECT kind,task_id,recipient,broker,body,op_id FROM net_outbox WHERE seq=?
 AND (?='' OR op_id=?) AND (?='' OR broker=?) AND (?='' OR recipient=?)`,
			seq, opID, opID, broker, broker, recipient, recipient).Scan(&kind, &task, &to, &msgBroker, &body, &storedOp)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// T-146: a reply about a task another computer gave (its report,
		// events, acceptance) is never thrown away. The computer may be
		// back under a new id (D-115) or again under the same one; the
		// reply waits, parked, and goes when it shows up.
		if parkedKinds[kind] {
			_, err := tx.Exec(`UPDATE net_outbox SET broker=? WHERE seq=?`, parkedPrefix+msgBroker, seq)
			return err
		}
		if _, err := tx.Exec(`DELETE FROM net_outbox WHERE seq=?`, seq); err != nil {
			return err
		}
		if kind == steerNoteRequest {
			var b netBody
			if err := json.Unmarshal([]byte(body), &b); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE task_owner_notes SET state='steer_unknown' WHERE task_id=? AND op_id=? AND state='steer_requested'`, task, b.OpID)
			return err
		}
		if kind == noteDeleteRequest {
			var b netBody
			if err := json.Unmarshal([]byte(body), &b); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE task_owner_notes SET state='delete_unknown' WHERE task_id=? AND op_id=? AND state='deleting'`, task, b.OpID)
			return err
		}
		if kind == taskEditResultKind || taskMetadataUpdate(kind) {
			return nil
		}
		if kind == taskEditRequestKind {
			_, err := tx.Exec(`UPDATE net_task_edits SET state='unknown',reason=? WHERE id=? AND state='pending'`, taskEditUnknownReason, task)
			return err
		}
		if kind == "log_request" || kind == "log" {
			return logUndeliverable(tx, kind, task)
		}
		if kind == "agent_version_request" || kind == "agent_version" {
			return agentVersionUndeliverable(tx, kind, task)
		}
		if kind == "agent_install_request" || kind == "agent_install" || kind == "agent_update_request" || kind == "agent_update" {
			return agentInstallUndeliverable(tx, kind, task)
		}
		if kind == "update_request" || kind == "update" || kind == packageOffer || kind == packagePart {
			return updateUndeliverable(tx, kind, task)
		}
		if kind == "update_cancel_result" {
			return nil
		}
		if kind == "update_cancel_request" {
			return applyUpdateCancellationResult(tx, netLink{broker: msgBroker, peer: to, task: task}, netBody{State: UpdateFailed, Text: "the computer is no longer in the network"})
		}
		if kind == "note" && strings.HasPrefix(storedOp, "note.shn-") {
			return applySharedNoteStatus(tx, task, strings.TrimPrefix(storedOp, "note."), "undelivered")
		}
		if kind == "note" {
			_, err := tx.Exec(`UPDATE task_owner_notes SET state='undelivered' WHERE task_id=? AND op_id=? AND state='sent' AND author=?`, task, strings.TrimPrefix(storedOp, "note."), AudienceCoordinator)
			return err
		}
		var project, state string
		if err := tx.QueryRow(`SELECT project,state FROM tasks WHERE id=?`, task).Scan(&project, &state); err != nil {
			return err
		}
		if state == "done" || state == "failed" || state == "cancelled" {
			return nil
		}
		switch kind {
		case peerAPIStartKind, openAIStartKind, sand3DStartKind, workspaceStartKind, "start", "start_with_access", "start_with_attachments", chatCoordinatorStartKind:
			const why = "the other computer is no longer in the network; the task never reached it"
			if err := setTaskState(tx, task, "failed", why); err != nil {
				return err
			}
			return insertTaskEvent(tx, project, task, AudienceCoordinator, "failed", why, "")
		case "continue", continueWithSettingsKind:
			t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=?`, task).Scan)
			if err != nil {
				return err
			}
			return continueNotRun(tx, t, "the follow-up was not delivered: the other computer is no longer in the network; it never ran there")
		case "answer", "cancel":
			what := map[string]string{"answer": "the answer", "cancel": "the cancel request"}[kind]
			why := what + " was not delivered: the other computer is no longer in the network; what happens there is unknown and nothing is retried"
			if err := setTaskState(tx, task, "blocked", why); err != nil {
				return err
			}
			return insertTaskEvent(tx, project, task, AudienceCoordinator, "blocked", why, "")
		}
		return nil
	})
}

// ---- receiving ----

// IsPackagePart identifies the one frame that may be uploaded independently.
func (m NetOutgoing) IsPackagePart() bool { return m.kind == packagePart }

// DuringPackageUpload keeps the same barriers as deliveryTurn even if the
// original row disappears (for example after a local cancellation).
func DuringPackageUpload(batch []NetOutgoing) []NetOutgoing {
	for i, m := range batch {
		if IsPackageUpdate(m.task) || !canPassPackagePart(m.kind) {
			return batch[:i]
		}
	}
	return batch
}

// NetDeliveryTurn keeps NetPendingExcept's durable identities. A transfer
// window can exceed a broker batch. Only look past it when a chunk is
// already at the head, and only let independent task and version frames overtake it.
func (s *Store) NetDeliveryTurn(broker string, limit int, skip []string) ([]NetOutgoing, bool, error) {
	batch, err := s.NetPendingExcept(broker, limit, skip)
	if err != nil || len(batch) == 0 || limit < 2 {
		return batch, false, err
	}
	if len(batch) == limit && batch[0].kind == packagePart {
		batch, err = s.NetPendingExcept(broker, limit+updatefeed.WindowParts, skip)
		if err != nil {
			return nil, false, err
		}
	}
	turn, more := deliveryTurn(batch, limit)
	return turn, more, nil
}

func deliveryTurn(batch []NetOutgoing, limit int) ([]NetOutgoing, bool) {
	// Send the ordinary prefix unchanged. After a chunk, re-read the queue
	// so an arriving cancellation does not wait behind the rest of a package.
	for i, m := range batch {
		if m.kind != packagePart {
			continue
		}
		if i > 0 {
			return batch[:i+1], i+1 < len(batch)
		}
		turn := make([]NetOutgoing, 0, limit)
		for _, next := range batch[1:] {
			if next.kind == packagePart {
				continue
			}
			// A package operation, update cancellation, or unknown message is a
			// barrier. Keep the relative order of every non-package message.
			if IsPackageUpdate(next.task) || !canPassPackagePart(next.kind) {
				break
			}
			turn = append(turn, next)
			if len(turn) == limit-1 {
				break
			}
		}
		turn = append(turn, m)
		return turn, len(turn) < len(batch)
	}
	return batch, false
}

func canPassPackagePart(kind string) bool {
	switch kind {
	case peerAPIStartKind, openAIStartKind, sand3DStartKind, workspaceStartKind, "start", "start_with_access", "start_with_attachments", chatCoordinatorStartKind, "agent_version_request", "agent_version":
		return true
	default:
		return isProjectRequest(kind) || isProjectResponse(kind)
	}
}
