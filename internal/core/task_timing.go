package core

import (
	"context"
	"database/sql"
)

// Timing comes from the worker's run records. An interrupted client may only
// know when it noticed the interruption, so that timestamp cannot end a run.
const completedRunDurationSQL = `CASE WHEN r.state IN ('finished','failed','cancelled')
 AND unixepoch(r.finished_at,'subsec')>=unixepoch(r.launched_at,'subsec')
 THEN CAST(ROUND((unixepoch(r.finished_at,'subsec')-unixepoch(r.launched_at,'subsec'))*1000) AS INTEGER) END`

const completedRunTimeSQL = `SELECT SUM(` + completedRunDurationSQL + `) FROM task_runs r WHERE r.task_id=t.id`

const taskActiveDurationSQL = `CASE WHEN t.remote_peer IS NOT NULL THEN t.remote_active_duration_ms ELSE (` + completedRunTimeSQL + `) END`

const taskActiveStartSQL = `CASE WHEN t.state<>'running' THEN NULL
 WHEN t.remote_peer IS NOT NULL THEN t.remote_active_started_at
 ELSE (SELECT launched_at FROM task_runs WHERE task_id=t.id AND state='running' ORDER BY ordinal DESC LIMIT 1) END`

// A rename or other task update must not restart the wait for an answer.
// Use the open question on this computer, including a delivered remote one.
const taskWaitingSinceSQL = `COALESCE(CASE WHEN t.state IN ('waiting_owner','waiting_coordinator')
 THEN (SELECT created_at FROM task_questions WHERE task_id=t.id AND state='open' ORDER BY rowid DESC LIMIT 1) END,'')`

func taskTiming(db taskLaunchQuery, task string) (*int64, string, string, error) {
	var duration sql.NullInt64
	var started sql.NullString
	var waiting string
	err := db.QueryRow(`SELECT `+taskActiveDurationSQL+`,`+taskActiveStartSQL+`,`+taskWaitingSinceSQL+` FROM tasks t WHERE t.id=?`, task).Scan(&duration, &started, &waiting)
	return knownTaskDuration(duration), started.String, waiting, err
}

func knownTaskDuration(duration sql.NullInt64) *int64 {
	if !duration.Valid {
		return nil
	}
	return &duration.Int64
}

func validActiveDuration(duration *int64) bool {
	return duration == nil || (*duration >= 0 && *duration <= 1<<53-1)
}

// Read-only consumers can open a project before the running client upgrades it.
func readableRemoteDurationSQL(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (string, error) {
	var available bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info('tasks') WHERE name='remote_active_duration_ms')`).Scan(&available)
	if available {
		return "t.remote_active_duration_ms", err
	}
	return "NULL", err
}
