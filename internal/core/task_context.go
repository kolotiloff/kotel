package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// A nil window invalidates a previous reading, for example after compaction.
// Ordinals order attempts. Sequence orders measurements within an attempt,
// including legitimate decreases in occupancy.
type contextSnapshot struct {
	Ordinal  int            `json:"ordinal"`
	Sequence int64          `json:"sequence"`
	Window   *ContextWindow `json:"window,omitempty"`
	// Sent in the same ordered message, stored separately in task_local_telemetry.
	Telemetry *localagent.TaskTelemetry `json:"telemetry,omitempty"`
}

func (s contextSnapshot) valid() bool {
	return s.Ordinal > 0 && s.Sequence > 0 && (s.Window == nil || (s.Window.CapacityTokens > 0 && s.Window.UsedTokens >= 0))
}

func readTaskContext(q interface{ QueryRow(string, ...any) *sql.Row }, task string) (contextSnapshot, error) {
	var snapshot contextSnapshot
	var raw sql.NullString
	err := q.QueryRow("SELECT context_snapshot FROM tasks WHERE id=?", task).Scan(&raw)
	if err == nil && raw.Valid {
		err = json.Unmarshal([]byte(raw.String), &snapshot)
	}
	return snapshot, err
}

func writeTaskContext(tx *sql.Tx, task string, snapshot contextSnapshot) error {
	if snapshot.Telemetry != nil {
		if err := saveTaskTelemetry(tx, task, snapshot.Telemetry); err != nil {
			return err
		}
		snapshot.Telemetry = nil
	}
	raw, err := json.Marshal(snapshot)
	if err == nil {
		_, err = tx.Exec("UPDATE tasks SET context_snapshot=? WHERE id=?", string(raw), task)
	}
	return err
}

func applyTaskContext(tx *sql.Tx, task string, next contextSnapshot) error {
	old, err := readTaskContext(tx, task)
	if err != nil || old.Ordinal > next.Ordinal || (old.Ordinal == next.Ordinal && old.Sequence >= next.Sequence) {
		return err
	}
	return writeTaskContext(tx, task, next)
}

// NoteTaskContext records and sends a measured context independently of totals.
func (s *Store) NoteTaskContext(run string, window *ContextWindow) error {
	return s.noteTaskContext(run, window, nil)
}

// NoteTaskTelemetry publishes each model call, even if window occupancy did
// not change. The same run and sequence guard both readings on the receiver.
func (s *Store) NoteTaskTelemetry(run string, t *localagent.TaskTelemetry) error {
	if t == nil {
		return nil
	}
	var window *ContextWindow
	if t.ContextCapacity > 0 {
		window = &ContextWindow{UsedTokens: t.ContextUsed, CapacityTokens: t.ContextCapacity}
	}
	return s.noteTaskContext(run, window, t)
}

func (s *Store) noteTaskContext(run string, window *ContextWindow, telemetry *localagent.TaskTelemetry) error {
	st, err := s.storeForRun(run)
	if err != nil {
		return err
	}
	return st.tx(func(tx *sql.Tx) error {
		var task string
		next := contextSnapshot{Window: window, Sequence: 1, Telemetry: telemetry}
		err := tx.QueryRow("SELECT task_id,ordinal FROM task_runs WHERE id=? AND state='running'", run).Scan(&task, &next.Ordinal)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil || !next.valid() {
			return err
		}
		old, err := readTaskContext(tx, task)
		if err != nil || old.Ordinal > next.Ordinal {
			return err
		}
		if old.Ordinal == next.Ordinal {
			if telemetry == nil && (old.Window == nil && window == nil || old.Window != nil && window != nil && *old.Window == *window) {
				return nil
			}
			// A usage-only update carries forward the most recent window
			// of this run, including an explicit reset after compaction.
			if telemetry != nil && window == nil {
				next.Window = old.Window
				if old.Window != nil {
					reading := *telemetry
					reading.ContextUsed, reading.ContextCapacity = old.Window.UsedTokens, old.Window.CapacityTokens
					next.Telemetry = &reading
				}
			}
			next.Sequence = old.Sequence + 1
		}
		if err := writeTaskContext(tx, task, next); err != nil {
			return err
		}
		link, err := taskLink(tx, task)
		if err != nil || link.origin == nil {
			return err
		}
		// Long sessions keep full history locally. Bound the replicated
		// suffix so a snapshot cannot block the network mailbox.
		if next.Telemetry != nil && len(next.Telemetry.Steps) > 64 {
			recent := *next.Telemetry
			recent.Steps = recent.Steps[len(recent.Steps)-64:]
			next.Telemetry = &recent
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		return enqueueNet(tx, link.origin.broker, link.origin.peer, fmt.Sprintf("context.%s.%d", run, next.Sequence), task,
			netBody{Kind: "progress", Task: link.origin.task, Event: "context_snapshot", ContextSnapshot: raw})
	})
}
