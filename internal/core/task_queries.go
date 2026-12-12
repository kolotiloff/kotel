package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
)

const taskColumns = `id,project,computer,provider,profile,folder,title,text,state,COALESCE(session_id,''),detail,created_at,updated_at,COALESCE(finished_at,''),cli_path,environment,cancel_requested,version,COALESCE(model,''),COALESCE(ran_model,''),COALESCE(failure_reason,''),COALESCE(failure_reset,''),origin_peer IS NOT NULL,full_access,sender_agent,sender_model,requested_access,archive_state,archive_version,
CASE WHEN session_id IS NOT NULL AND state IN ('cancelled','interrupted','blocked')
 THEN EXISTS(SELECT 1 FROM task_runs WHERE task_id=tasks.id AND ordinal=1 AND (identity_bound=1 OR pid IS NOT NULL))
 ELSE session_id IS NOT NULL END,
CASE WHEN state='cancelled' AND detail LIKE '` + remoteCloseUnconfirmedPrefix + `%' AND remote_task IS NOT NULL AND origin_peer IS NULL
 THEN EXISTS(SELECT 1 FROM task_events WHERE project=tasks.project AND task_id=tasks.id AND kind='late_report'
   AND rtrim(created_at,'Z')>=rtrim(tasks.finished_at,'Z'))
 ELSE 0 END`

func scanTask(scan func(...any) error) (Task, error) {
	var t Task
	var cancel, origin, full int
	err := scan(&t.ID, &t.Project, &t.Computer, &t.Provider, &t.Profile, &t.Folder, &t.Title, &t.Text, &t.State, &t.SessionID, &t.Detail, &t.CreatedAt, &t.UpdatedAt, &t.FinishedAt, &t.CLI, &t.Environment, &cancel, &t.Version, &t.Model, &t.RanModel, &t.FailureReason, &t.FailureReset, &origin, &full, &t.SenderAgent, &t.SenderModel, &t.RequestedAccess, &t.archiveState, &t.archiveVersion, &t.launchedSession, &t.remoteTerminalReport)
	t.CancelRequested, t.FromNetwork, t.FullAccess = cancel != 0, origin != 0, full != 0
	return t, err
}

func openQuestion(tx interface{ QueryRow(string, ...any) *sql.Row }, task string) (*TaskQuestion, error) {
	var q TaskQuestion
	err := tx.QueryRow(`SELECT id,task_id,audience,text,state FROM task_questions WHERE task_id=? AND state='open' ORDER BY rowid DESC LIMIT 1`, task).Scan(&q.ID, &q.TaskID, &q.Audience, &q.Text, &q.State)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}

// TaskByID reads one task with its open question.
func (s *Store) TaskByID(id string) (Task, error) {
	if s.split != nil {
		project, err := s.storeForTask(id)
		if err != nil {
			return Task{}, err
		}
		return project.TaskByID(id)
	}
	// Read the task and question from one snapshot while a worker writes.
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, fmt.Errorf("%w: unknown task", ErrRejected)
	}
	if err != nil {
		return t, err
	}
	t.OpenQuestion, err = openQuestion(tx, id)
	return t, err
}

// Tasks lists a project's tasks, newest first. An empty project lists all.
func (s *Store) Tasks(project string, limit int) ([]Task, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if s.split != nil {
		if project != "" {
			store, err := s.projectStore(project)
			if err != nil {
				return nil, err
			}
			return store.Tasks(project, limit)
		}
		return s.splitTasks(limit)
	}
	var out []Task
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT `+taskColumns+` FROM tasks WHERE (?='' OR project=?) ORDER BY created_at DESC, rowid DESC LIMIT ?`, project, project, limit)
		if err != nil {
			return err
		}
		for rows.Next() {
			t, err := scanTask(rows.Scan)
			if err != nil {
				rows.Close()
				return err
			}
			out = append(out, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			if out[i].OpenQuestion, err = openQuestion(tx, out[i].ID); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (s *Store) splitTasks(limit int) ([]Task, error) {
	files, err := splitProjectFiles(context.Background(), s.db)
	if err != nil {
		return nil, err
	}
	var tasks []Task
	for _, file := range files {
		db, err := s.split.open(file)
		if err != nil {
			return nil, err
		}
		inProject, err := (&Store{db: db}).Tasks("", limit)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, inProject...)
		sort.SliceStable(tasks, func(i, j int) bool {
			return tasks[i].CreatedAt > tasks[j].CreatedAt
		})
		tasks = tasks[:min(len(tasks), limit)]
	}
	return tasks, nil
}

const runColumns = `id,task_id,ordinal,kind,input,receipt,state,COALESCE(reservation,''),COALESCE(pid,0),COALESCE(pgid,0),COALESCE(start_token,''),COALESCE(boot_id,''),COALESCE(disposition,''),COALESCE(disposition_text,''),detail`

func scanRun(scan func(...any) error) (TaskRun, error) {
	var r TaskRun
	err := scan(&r.ID, &r.TaskID, &r.Ordinal, &r.Kind, &r.Input, &r.Receipt, &r.State, &r.Reservation, &r.Observation.PID, &r.Observation.PGID, &r.Observation.StartToken, &r.Observation.BootID, &r.Disposition, &r.DispositionText, &r.Detail)
	return r, err
}

// TaskRuns lists a task's runs in order.
func (s *Store) TaskRuns(task string) ([]TaskRun, error) {
	var out []TaskRun
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT `+runColumns+` FROM task_runs WHERE task_id=? ORDER BY ordinal`, task)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRun(rows.Scan)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// TaskRun reads one run.
func (s *Store) TaskRun(id string) (TaskRun, error) {
	if s.split != nil {
		project, err := s.storeForRun(id)
		if err != nil {
			return TaskRun{}, err
		}
		return project.TaskRun(id)
	}
	var r TaskRun
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		r, err = scanRun(tx.QueryRow(`SELECT `+runColumns+` FROM task_runs WHERE id=?`, id).Scan)
		return err
	})
	return r, err
}

// NextTaskRunIntents lists runs that are recorded but not launched, oldest
// first. Reading them never launches anything.
func (s *Store) NextTaskRunIntents(limit int) ([]string, error) {
	if s.split != nil {
		return s.nextSplitRunIntents(limit)
	}
	// A task with a lock waits while an earlier open task with the same
	// lock is on this computer (T-072).
	rows, err := s.db.Query(`SELECT r.id FROM task_runs r JOIN tasks t ON t.id=r.task_id WHERE r.state='intent' AND t.state='running'
 AND NOT EXISTS (`+lockHolderQuery+`)
 ORDER BY r.created_at,r.rowid LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return out, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
