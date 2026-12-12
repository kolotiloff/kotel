package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// TaskEventReader reads committed events without initializing or writing the
// database. This lets a background watcher open an existing queue while the
// client holds a write transaction.
type TaskEventReader struct {
	db                      *sql.DB
	root                    string
	computer, project       *sql.DB
	generation, name, owner string
}

func OpenTaskEventReader(path string) (*TaskEventReader, error) {
	db, err := openReadOnlyDatabase(path)
	if err != nil {
		return nil, err
	}
	return &TaskEventReader{db: db, root: filepath.Dir(path)}, nil
}

func (r *TaskEventReader) Close() error {
	err := r.db.Close()
	if r.project != nil {
		err = errors.Join(err, r.project.Close())
	}
	if r.computer != nil {
		err = errors.Join(err, r.computer.Close())
	}
	return err
}

func (r *TaskEventReader) TaskEvents(ctx context.Context, project, audience string, after int64, limit int) ([]TaskEvent, int64, error) {
	if err := r.selectGeneration(); err != nil {
		return nil, after, err
	}
	if r.computer == nil {
		return readTaskEvents(ctx, r.db, project, audience, after, limit)
	}
	if r.name != project || r.project == nil {
		var file string
		err := r.computer.QueryRowContext(ctx, "SELECT file FROM project_storage_stage WHERE project=?", project).Scan(&file)
		if err != nil {
			return nil, after, err
		}
		if file != projectMigrationFile(project) {
			return nil, after, fmt.Errorf("%w: invalid project database route", ErrRejected)
		}
		db, err := openReadOnlyDatabase(filepath.Join(r.root, r.generation, file))
		if err != nil {
			return nil, after, err
		}
		if err := checkProjectFile(ctx, db, file, r.owner); err != nil {
			db.Close()
			return nil, after, err
		}
		if r.project != nil {
			_ = r.project.Close()
		}
		r.project, r.name = db, project
	}
	return readTaskEvents(ctx, r.project, project, audience, after, limit)
}

func openReadOnlyDatabase(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", sqliteFileURL(path, url.Values{"mode": {"ro"}, "_pragma": {sqliteBusyTimeout}}))
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func (r *TaskEventReader) selectGeneration() error {
	if r.computer != nil {
		return nil
	}
	generation, err := readProjectGeneration(r.db)
	if err != nil || generation == "" {
		return err
	}
	computer, err := openReadOnlyDatabase(filepath.Join(r.root, generation, migrationComputerFile))
	if err != nil {
		return err
	}
	if err := checkSchemaVersion(computer); err != nil {
		computer.Close()
		return err
	}
	owner, err := metaValue(computer, "computer_id")
	if err != nil || validComputer(owner) == "" {
		computer.Close()
		if err != nil {
			return err
		}
		return fmt.Errorf("%w: invalid event catalog owner", ErrRejected)
	}
	r.computer, r.generation, r.owner = computer, generation, owner
	return nil
}

// CoordinatorOwnsProject checks the active chat without claiming the project.
func (r *TaskEventReader) CoordinatorOwnsProject(ctx context.Context, project, chat string) (bool, error) {
	if err := r.selectGeneration(); err != nil {
		return false, err
	}
	db := r.db
	if r.computer != nil {
		db = r.computer
	}
	var owns bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM coordinator_chats WHERE project=? AND chat=?)", project, chat).Scan(&owns)
	return owns, err
}

func (r *TaskEventReader) PendingProjectNotice(ctx context.Context, project string) (bool, error) {
	if r.computer == nil {
		return false, nil
	}
	var pending bool
	err := r.computer.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM project_notices WHERE project=?)", project).Scan(&pending)
	return pending, err
}

// MacUpdateRestartOverdue lets a read-only watcher wake the coordinator
// for a contact check without writing network state itself.
func (r *TaskEventReader) MacUpdateRestartOverdue(ctx context.Context, at time.Time) (bool, error) {
	var planned string
	db := r.db
	if r.computer != nil {
		db = r.computer
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE((SELECT value FROM meta WHERE key='mac_update_restart'),'')`).Scan(&planned); err != nil {
		return false, err
	}
	_, until := macUpdateRestart(planned)
	return !until.IsZero() && !at.Before(until), nil
}

func isTerminalWaitEventKind(kind string) bool {
	switch kind {
	case "report", "failed", "completed":
		return true
	}
	return false
}

// FormatDurationText renders an elapsed duration in seconds as a compact
// human-readable string such as "42s", "16m", "1h" or "1h 12m".
func FormatDurationText(sec int64) string {
	if sec < 0 {
		return ""
	}
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	totalMin := (sec + 30) / 60
	if totalMin < 60 {
		return fmt.Sprintf("%dm", totalMin)
	}
	h := totalMin / 60
	m := totalMin % 60
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}

// FormatTokenCount renders a token total as a compact human-readable string
// such as "850", "1.5K", "340K", "10.4M" or "1.2B".
func FormatTokenCount(tokens int64) string {
	if tokens < 0 {
		return ""
	}
	if tokens < 1000 {
		return fmt.Sprintf("%d", tokens)
	}
	if tokens < 999_500 {
		if tokens >= 100_000 {
			return fmt.Sprintf("%dK", (tokens+500)/1000)
		}
		s := fmt.Sprintf("%.1f", float64(tokens)/1000.0)
		return strings.TrimSuffix(s, ".0") + "K"
	}
	if tokens < 999_500_000 {
		s := fmt.Sprintf("%.1f", float64(tokens)/1_000_000.0)
		return strings.TrimSuffix(s, ".0") + "M"
	}
	s := fmt.Sprintf("%.1f", float64(tokens)/1_000_000_000.0)
	return strings.TrimSuffix(s, ".0") + "B"
}

func populateEventSummary(e *TaskEvent, taskCreatedAt, taskFinishedAt, runLaunchedAt string, remoteDurationMS sql.NullInt64, usageSeen int, usageInput, usageOutput int64) {
	if !isTerminalWaitEventKind(e.Kind) {
		return
	}
	if remoteDurationMS.Valid && remoteDurationMS.Int64 >= 0 {
		sec := remoteDurationMS.Int64 / 1000
		e.DurationSec = &sec
		e.DurationText = FormatDurationText(sec)
	} else {
		end, endErr := time.Parse(time.RFC3339Nano, e.CreatedAt)
		if endErr != nil && taskFinishedAt != "" {
			end, endErr = time.Parse(time.RFC3339Nano, taskFinishedAt)
		}
		if endErr == nil {
			var start time.Time
			var startOK bool
			if runLaunchedAt != "" {
				if parsed, err := time.Parse(time.RFC3339Nano, runLaunchedAt); err == nil && !end.Before(parsed) {
					start, startOK = parsed, true
				}
			}
			if !startOK && taskCreatedAt != "" {
				if parsed, err := time.Parse(time.RFC3339Nano, taskCreatedAt); err == nil && !end.Before(parsed) {
					start, startOK = parsed, true
				}
			}
			if startOK {
				sec := int64(end.Sub(start) / time.Second)
				e.DurationSec = &sec
				e.DurationText = FormatDurationText(sec)
			}
		}
	}
	if usageSeen != 0 {
		total := usageInput + usageOutput
		if total > 0 {
			e.TotalTokens = &total
			e.TotalTokensText = FormatTokenCount(total)
		}
	}
}

func readTaskEvents(ctx context.Context, db *sql.DB, project, audience string, after int64, limit int) ([]TaskEvent, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	// A single SELECT already has a consistent snapshot. Store.tx would
	// start BEGIN IMMEDIATE and compete with writers even for this read.
	rows, err := db.QueryContext(ctx, `SELECT e.seq,e.task_id,e.kind,e.text,COALESCE(e.question_id,''),e.created_at,
 COALESCE(t.created_at,''),COALESCE(t.finished_at,''),
 CASE WHEN e.kind IN ('report','failed','completed') AND e.task_id != ''
  THEN COALESCE((SELECT MIN(r.launched_at) FROM task_runs r WHERE r.task_id=e.task_id AND r.launched_at IS NOT NULL AND r.launched_at != ''),'')
  ELSE '' END,
 t.remote_duration_ms,
 COALESCE(t.usage_seen,0),
 COALESCE(t.usage_input,0),
 COALESCE(t.usage_output,0)
 FROM task_events e
 LEFT JOIN tasks t ON t.id=e.task_id
 WHERE e.project=? AND e.audience=? AND e.seq>? ORDER BY e.seq LIMIT ?`, project, audience, after, limit)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	var out []TaskEvent
	cursor := after
	for rows.Next() {
		var e TaskEvent
		var taskCreatedAt, taskFinishedAt, runLaunchedAt string
		var remoteDurationMS sql.NullInt64
		var usageSeen int
		var usageInput, usageOutput int64
		if err := rows.Scan(&e.Seq, &e.TaskID, &e.Kind, &e.Text, &e.QuestionID, &e.CreatedAt,
			&taskCreatedAt, &taskFinishedAt, &runLaunchedAt, &remoteDurationMS,
			&usageSeen, &usageInput, &usageOutput); err != nil {
			return nil, after, err
		}
		populateEventSummary(&e, taskCreatedAt, taskFinishedAt, runLaunchedAt, remoteDurationMS, usageSeen, usageInput, usageOutput)
		out = append(out, e)
		cursor = e.Seq
	}
	if err := rows.Err(); err != nil {
		return nil, after, err
	}
	return out, cursor, nil
}

// HasCoordinatorEvent checks a committed cursor without loading event bodies.
func (s *Store) HasCoordinatorEvent(ctx context.Context, project string, after int64) (bool, error) {
	scoped, err := s.projectStore(project)
	if err != nil {
		return false, err
	}
	var found bool
	err = scanWindowRevision(ctx, scoped.db, `SELECT EXISTS(SELECT 1 FROM task_events WHERE project=? AND audience=? AND seq>?)`, []any{project, AudienceCoordinator, after}, &found)
	return found, err
}
