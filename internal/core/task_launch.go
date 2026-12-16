package core

import (
	"database/sql"
	"errors"
	"time"
)

const taskLaunchQueued = "launch_queued"
const taskLaunchObserved = "launch_observed"
const taskRunPaused = "run_paused"

const taskLaunchEventsIndex = `CREATE INDEX IF NOT EXISTS task_events_launch
 ON task_events(task_id, seq) WHERE kind IN ('launch_queued','launch_observed');`

type taskLaunchQuery interface {
	QueryRow(string, ...any) *sql.Row
}

func runPendingLaunch(db taskLaunchQuery, task string) (bool, error) {
	var state string
	err := db.QueryRow(`SELECT state FROM task_runs WHERE task_id=? ORDER BY ordinal DESC LIMIT 1`, task).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return state == "intent", err
}

type launchEvent struct {
	kind, text, received string
}

func remoteLaunch(db taskLaunchQuery, task string) (launchEvent, error) {
	var event launchEvent
	err := db.QueryRow(`SELECT kind,text,created_at FROM task_events WHERE task_id=? AND kind IN ('launch_queued','launch_observed')
 ORDER BY seq DESC LIMIT 1`, task).Scan(&event.kind, &event.text, &event.received)
	if errors.Is(err, sql.ErrNoRows) {
		return launchEvent{}, nil
	}
	return event, err
}

// An executor clock can fall outside the interval in which the origin
// observed the launch. In that case display the local confirmation time.
// Keep the original event and the worker's measured duration independent.
func remoteLaunchTime(created, reported, received, finished string) string {
	if reported == "" {
		return ""
	}
	first, err1 := time.Parse(time.RFC3339Nano, created)
	last, err2 := time.Parse(time.RFC3339Nano, received)
	if err1 != nil || err2 != nil || last.Before(first) {
		return ""
	}
	end, _ := time.Parse(time.RFC3339Nano, finished)
	start, err := time.Parse(time.RFC3339Nano, reported)
	if err == nil && !start.Before(first) && !start.After(last) && (end.IsZero() || !start.After(end)) {
		return reported
	}
	if !end.IsZero() && last.After(end) {
		return ""
	}
	return received
}

// Applies task launch metadata from the registered executor without changing
// the task outcome or reopening a closed task.
func recordRemoteLaunch(tx *sql.Tx, task Task, kind, text string) error {
	event, err := remoteLaunch(tx, task.ID)
	if err != nil || event.kind == taskLaunchObserved {
		return err
	}
	if kind == taskLaunchObserved {
		if _, err := time.Parse(time.RFC3339Nano, text); err != nil {
			return nil
		}
	} else {
		lock, valid := normalizeLock(text)
		if !valid {
			lock = ""
		}
		text = lock
	}
	if err := insertTaskEvent(tx, task.Project, task.ID, AudienceLog, kind, text, ""); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE tasks SET version=version+1 WHERE id=?`, task.ID)
	return err
}

// A launch is published only after the supervisor observes the process.
func reportTaskTiming(tx *sql.Tx, run, event string) error {
	var task, started string
	var ordinal int
	var origin netLink
	err := tx.QueryRow(`SELECT t.id,t.origin_broker,t.origin_peer,t.origin_task,r.ordinal,r.launched_at
 FROM task_runs r JOIN tasks t ON t.id=r.task_id
 WHERE r.id=? AND t.origin_peer IS NOT NULL`, run).Scan(&task, &origin.broker, &origin.peer, &origin.task, &ordinal, &started)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	duration, _, err := taskActiveTiming(tx, task)
	if err != nil {
		return err
	}
	return enqueueNet(tx, origin.broker, origin.peer, event+"."+run, task, netBody{
		Kind: "event", Task: origin.task, Event: event, Audience: AudienceLog, State: "running", Text: started,
		RunOrdinal: ordinal, ActiveDurationMS: duration,
	})
}
