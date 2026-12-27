package core

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/reportfields"
)

// The task model (D-021, D-025, D-026). A task belongs to a project and runs
// in that project's folder on one computer. Each task has its own worker
// conversation; a question ends a run, and the answer resumes the same
// conversation by exact ID in a new run. A new task always gets a new
// conversation. Nothing is retried automatically.
//
// Task states:
//
//	running           a run is recorded (intent), launching or running
//	waiting_coordinator  the last verified run asked the coordinator
//	waiting_owner     the last verified run asked the owner
//	done              the last verified run reported; never resumed again
//	failed            a run exited cleanly but was invalid (no disposition,
//	                  non-zero exit, provider error, wrong identity)
//	interrupted       the client restarted while a run was launching or
//	                  running; the outcome is unknown
//	blocked           the evidence after a run is unclear (the process group
//	                  is not empty, or it could not be observed)
//	cancelled         cancelled before or between runs, or the cancelled
//	                  run's process was observed to exit
//
// Run states: intent (recorded, nothing launched), launching (committed
// before exec), running (process recorded), then finished, failed,
// interrupted, blocked or cancelled. A run's receipt works only while the run
// is running and its conversation identity is bound.
const taskSchema = `
CREATE TABLE IF NOT EXISTS projects (
 name TEXT PRIMARY KEY,
 created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS project_folders (
 project TEXT NOT NULL REFERENCES projects(name),
 computer TEXT NOT NULL,
 folder TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 PRIMARY KEY (project, computer)
);
CREATE TABLE IF NOT EXISTS computer_agents (
 computer TEXT NOT NULL,
 provider TEXT NOT NULL,
 cli_path TEXT NOT NULL,
 environment TEXT NOT NULL DEFAULT '',
 profile TEXT NOT NULL DEFAULT 'worker',
 updated_at TEXT NOT NULL,
 PRIMARY KEY (computer, provider)
);
CREATE TABLE IF NOT EXISTS tasks (
 id TEXT PRIMARY KEY,
 project TEXT NOT NULL REFERENCES projects(name),
 op_id TEXT NOT NULL,
 computer TEXT NOT NULL,
 provider TEXT NOT NULL,
 cli_path TEXT NOT NULL,
 environment TEXT NOT NULL,
 profile TEXT NOT NULL,
 folder TEXT NOT NULL,
 title TEXT NOT NULL,
 text TEXT NOT NULL,
 state TEXT NOT NULL,
 session_id TEXT,
 detail TEXT NOT NULL DEFAULT '',
 cancel_requested INTEGER NOT NULL DEFAULT 0,
 version INTEGER NOT NULL DEFAULT 1,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 finished_at TEXT,
 UNIQUE (project, op_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS tasks_session ON tasks(provider, environment, session_id) WHERE session_id IS NOT NULL;
CREATE TABLE IF NOT EXISTS task_runs (
 id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id),
 ordinal INTEGER NOT NULL,
 kind TEXT NOT NULL,
 input TEXT NOT NULL,
 receipt TEXT NOT NULL UNIQUE,
 state TEXT NOT NULL,
 reservation TEXT,
 pid INTEGER,
 pgid INTEGER,
 start_token TEXT,
 boot_id TEXT,
 identity_bound INTEGER NOT NULL DEFAULT 0,
 read_seen INTEGER NOT NULL DEFAULT 0,
 exit_observed INTEGER NOT NULL DEFAULT 0,
 exit_code INTEGER,
 group_empty INTEGER NOT NULL DEFAULT 0,
 provider_ok INTEGER NOT NULL DEFAULT 0,
 disposition TEXT,
 disposition_text TEXT,
 detail TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL,
 finished_at TEXT,
 UNIQUE (task_id, ordinal)
);
CREATE INDEX IF NOT EXISTS task_runs_intent_order ON task_runs(created_at) WHERE state='intent';
CREATE INDEX IF NOT EXISTS tasks_state ON tasks(state);
CREATE INDEX IF NOT EXISTS task_runs_state ON task_runs(state, task_id);
CREATE TABLE IF NOT EXISTS task_questions (
 id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id),
 run_id TEXT NOT NULL UNIQUE REFERENCES task_runs(id),
 audience TEXT NOT NULL,
 text TEXT NOT NULL,
 state TEXT NOT NULL,
 answer TEXT,
 answer_op TEXT UNIQUE,
 answered_by TEXT,
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS task_questions_open ON task_questions(task_id) WHERE state='open';
CREATE TABLE IF NOT EXISTS task_owner_notes (
 id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id),
 op_id TEXT NOT NULL UNIQUE,
 text TEXT NOT NULL,
 state TEXT NOT NULL,
 run_id TEXT,
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS task_owner_notes_task ON task_owner_notes(task_id, state);
CREATE TABLE IF NOT EXISTS task_events (
 seq INTEGER PRIMARY KEY AUTOINCREMENT,
 project TEXT NOT NULL,
 task_id TEXT NOT NULL,
 audience TEXT NOT NULL,
 kind TEXT NOT NULL,
 text TEXT NOT NULL,
 question_id TEXT,
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS task_events_project ON task_events(project, seq);
` + taskLaunchEventsIndex + `
CREATE TABLE IF NOT EXISTS coordinator_connections (
 project TEXT PRIMARY KEY,
 last_seen TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS coordinator_chats (
 project TEXT PRIMARY KEY,
 chat TEXT NOT NULL,
 since TEXT NOT NULL
);
`

// Bounds on stored text. A report is bounded so wait and the window stay
// responsive; the limit is far above the old 2000-character reply.
const (
	MaxTaskText        = 20000
	MaxDispositionText = reportfields.MaxDispositionText
	MaxTaskTitle       = 120
	maxProjectName     = 64
)

// Dispositions a worker run can end with (exactly one per run).
const (
	DispositionReport   = "report"
	DispositionAsk      = "ask"
	DispositionAskOwner = "ask_owner"
)

// Audiences of task events. The coordinator's wait returns only coordinator
// events of its project; owner questions go to the window (D-024).
// AudienceLog holds events the coordinator caused itself (a start, its
// answer); they are history for the window and never wake its wait.
const (
	AudienceCoordinator = "coordinator"
	AudienceOwner       = "owner"
	AudienceLog         = "log"
)

// TaskProviders are the agents a task can run.
var TaskProviders = map[string]bool{"claude": true, "codex": true, "cursor": true, "antigravity": true, "local": true}

var projectNamePattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]*$`)

// TemporaryFolder reports whether a folder is in a system temporary
// directory, which macOS empties on reboot. Tests replace it.
var TemporaryFolder = func(path string) bool {
	candidates := []string{os.TempDir(), "/tmp", "/private/tmp", "/var/folders", "/private/var/folders", "/var/tmp", "/private/var/tmp"}
	for _, dir := range candidates {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			candidates = append(candidates, resolved)
		}
	}
	for _, dir := range candidates {
		dir = filepath.Clean(dir)
		if dir == "" || dir == "/" {
			continue
		}
		if path == dir || strings.HasPrefix(path, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// Task is one row of tasks with its newest run.
type Task struct {
	ID, Project, Computer, Provider, Profile, Folder, Title, Text, State string
	SessionID, Detail, CreatedAt, UpdatedAt, FinishedAt                  string
	CLI, Environment                                                     string
	Model, RanModel                                                      string
	// FailureReason and FailureReset explain a failed task (T-034): the
	// failure class the provider reported and its limit reset time (RFC 3339).
	// They never cause a retry.
	FailureReason, FailureReset string
	SenderAgent, SenderModel    string
	CancelRequested             bool
	// FromNetwork marks a task another computer started (T-037). This
	// computer runs it; only the other computer's coordinator manages it.
	FromNetwork bool
	// FullAccess lifts the agent's own permission checks and sandbox for
	// this task's runs (T-054, D-065), copied from the agent at start.
	FullAccess           bool
	RequestedAccess      string
	Version              int
	OpenQuestion         *TaskQuestion
	archiveState         string
	archiveVersion       int64
	sidebarUntil         int64
	launchedSession      bool
	remoteTerminalReport bool
	TeamRefusal          string `json:"-"`
	teamOrigin           bool
}

// TaskQuestion is a question that a verified run asked.
type TaskQuestion struct {
	ID       string `json:"id"`
	TaskID   string `json:"task_id"`
	Audience string `json:"audience"`
	Text     string `json:"text"`
	State    string `json:"state"`
}

// TaskRun is one worker run of a task.
type TaskRun struct {
	ID, TaskID, Kind, Input, Receipt, State, Reservation string
	Ordinal                                              int
	Observation                                          platform.Observation
	Disposition, DispositionText, Detail                 string
}

// TaskEvent is one replayable event. Seq is the cursor.
type TaskEvent struct {
	Seq             int64  `json:"seq"`
	TaskID          string `json:"task_id"`
	Kind            string `json:"kind"`
	Text            string `json:"text"`
	QuestionID      string `json:"question_id,omitempty"`
	CreatedAt       string `json:"created_at"`
	DurationSec     *int64 `json:"duration_sec,omitempty"`
	DurationText    string `json:"duration_text,omitempty"`
	TotalTokens     *int64 `json:"total_tokens,omitempty"`
	TotalTokensText string `json:"total_tokens_text,omitempty"`
}

// ComputerAgent is an agent program registered on a computer.
type ComputerAgent struct {
	Computer, Provider, CLI, Environment, Profile string
	// Models are the model names the owner listed for this agent (T-043).
	Models []string
	// Paused: the owner turned the agent off on its card (T-061).
	Paused bool
}

func randomID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

// NewSessionUUID returns a random version 4 UUID for a new Claude conversation.
func NewSessionUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

// LocalComputer returns this data directory's computer ID, created once.
func (s *Store) LocalComputer() (string, error) {
	var id string
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		id, err = localComputer(tx)
		return err
	})
	return id, err
}

func localComputer(tx *sql.Tx) (string, error) {
	var id string
	err := tx.QueryRow(`SELECT value FROM meta WHERE key='computer_id'`).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id, err = randomID()
	if err != nil {
		return "", err
	}
	id = "computer-" + id[:12]
	_, err = tx.Exec(`INSERT INTO meta(key,value) VALUES ('computer_id',?)`, id)
	return id, err
}

func insertTaskEvent(tx *sql.Tx, project, task, audience, kind, text, question string, senders ...MessageSender) error {
	return insertTaskEventWithChanges(tx, project, task, audience, kind, text, question, nil, senders...)
}

func insertTaskEventWithChanges(tx *sql.Tx, project, task, audience, kind, text, question string, changes []ReportFileChange, senders ...MessageSender) error {
	link, err := taskLink(tx, task)
	if err != nil {
		return err
	}
	// The event of a task another computer started is history here: this
	// computer's coordinator neither started nor manages it. The other
	// computer gets it with its real audience.
	if link.byOwner && audience == AudienceCoordinator {
		audience = AudienceOwner
	}
	sent := audience
	if link.origin != nil {
		audience = AudienceLog
	}
	sender := coordinatorSender(AudienceCoordinator, senders)
	if _, err := tx.Exec(`INSERT INTO task_events(project,task_id,audience,kind,text,question_id,created_at,sender_agent,sender_model,report_file_changes) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		project, task, audience, kind, text, nullString(sql.NullString{String: question, Valid: question != ""}), now(), sender.Agent, sender.Model, encodeReportFileChanges(changes)); err != nil {
		return err
	}
	// The coordinator also learns of a worker's question to the owner and
	// of the owner's answer, for reading only: the owner answers it
	// (T-099, coordinator's item 13). It is recorded where the task is
	// managed, so a task of another computer gets it on that computer.
	if !link.byOwner && link.origin == nil && audience == AudienceOwner && (kind == "question" || kind == "answered") {
		copyKind := "owner_question"
		if kind == "answered" {
			copyKind = "owner_answered"
		}
		if _, err := tx.Exec(`INSERT INTO task_events(project,task_id,audience,kind,text,question_id,created_at) VALUES (?,?,?,?,?,?,?)`,
			project, task, AudienceCoordinator, copyKind, text, nullString(sql.NullString{String: question, Valid: question != ""}), now()); err != nil {
			return err
		}
	}
	if link.origin == nil && (kind == "report" || kind == "failed" || kind == "completed") {
		if err := incrementProjectContextStaleTx(tx, project); err != nil {
			return err
		}
		if err := indexTaskEventForArchiveTx(tx, project, task, kind, text, changes); err != nil {
			return err
		}
	}
	// An event of a task another computer started also goes back to it,
	// in the same transaction (T-037). History events and answers stay
	// here: the other computer records its own.
	if link.origin == nil || sent == AudienceLog || kind == "answered" {
		return nil
	}
	return forwardTaskEvent(tx, *link.origin, task, sent, kind, text, question, changes)
}

// RenameTask edits the title on the originating computer. Its next shared
// snapshot carries the new title while task and conversation IDs stay stable.
func (s *Store) RenameTask(id, previous, title string) error {
	title = strings.TrimSpace(title)
	if !validTaskTitle(title) {
		return fmt.Errorf("%w: название задачи должно занимать одну строку до %d символов", ErrRejected, MaxTaskTitle)
	}
	return s.taskTx(id, func(_ *sql.Tx, tx *sql.Tx) error {
		return renameTaskTx(tx, id, previous, title, nil)
	})
}

// A remote request compares a title revision as well as the displayed
// title, so a change away from and back to the same title is still a conflict.
func renameTaskTx(tx *sql.Tx, id, previous, title string, expected *int64) error {
	var current, project string
	var version, titleVersion int64
	err := tx.QueryRow(`SELECT title,version,origin_title_version,project FROM tasks
 WHERE id=? AND origin_peer IS NULL AND (? OR hidden_at IS NULL)`, id, expected == nil).
		Scan(&current, &version, &titleVersion, &project)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: название можно изменить на компьютере, который создал задачу", ErrRejected)
	}
	if err != nil {
		return err
	}
	if expected != nil && (titleVersion != *expected || current != previous) {
		return fmt.Errorf("%w: название задачи уже изменилось", ErrRejected)
	}
	if current == title {
		return nil
	}
	if current != previous {
		return fmt.Errorf("%w: название задачи уже изменилось", ErrRejected)
	}
	if _, err := tx.Exec(`UPDATE tasks SET title=?,origin_title_version=?,version=version+1 WHERE id=?`, title, version+1, id); err != nil {
		return err
	}
	if err := advanceTaskHistoryEdit(tx, project); err != nil {
		return err
	}
	links, err := taskLink(tx, id)
	if err != nil || links.remote == nil {
		return err
	}
	remote := links.remote
	return enqueueNet(tx, remote.broker, remote.peer, fmt.Sprintf("rename.%s.%d", id, version+1), id,
		netBody{Kind: "rename_task", Task: id, Title: title, TitleVersion: version + 1})
}

func validTaskTitle(title string) bool {
	return title != "" && utf8.ValidString(title) && utf8.RuneCountInString(title) <= MaxTaskTitle && strings.IndexFunc(title, unicode.IsControl) < 0
}

func applyTaskTitle(tx *sql.Tx, from netLink, body netBody) error {
	if body.TitleVersion <= 0 || body.Title != strings.TrimSpace(body.Title) || !validTaskTitle(body.Title) {
		return nil
	}
	var project string
	err := tx.QueryRow(`UPDATE tasks SET title=?,origin_title_version=?,version=version+1
 WHERE origin_broker=? AND origin_peer=? AND origin_task=? AND origin_title_version<? RETURNING project`,
		body.Title, body.TitleVersion, from.broker, from.peer, from.task, body.TitleVersion).Scan(&project)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return advanceTaskHistoryEdit(tx, project)
}

func taskTitle(title, text string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	}
	if utf8.RuneCountInString(title) > MaxTaskTitle {
		r := []rune(title)
		title = string(r[:MaxTaskTitle-1]) + "…"
	}
	return title
}

// TaskEvents returns a project's events after the cursor for one audience,
// at most limit. Reading never moves anything: a caller that repeats the
// same cursor gets the same events again.
func (s *Store) TaskEvents(project, audience string, after int64, limit int) ([]TaskEvent, int64, error) {
	scoped, err := s.projectStore(project)
	if err != nil {
		return nil, after, err
	}
	if audience == AudienceCoordinator {
		if err := s.drainProjectNotices(project, scoped); err != nil {
			return nil, after, err
		}
	}
	return readTaskEvents(context.Background(), scoped.db, project, audience, after, limit)
}

// TaskListVersion changes whenever a project's task list or its events may
// have changed: a new event, a new task, or any task state change (every such
// update bumps tasks.version). It lets the coordinator skip an unchanged list
// (T-032).
func (s *Store) TaskListVersion(project string) (string, error) {
	scoped, err := s.projectStore(project)
	if err != nil {
		return "", err
	}
	if err := s.drainProjectNotices(project, scoped); err != nil {
		return "", err
	}
	var seq sql.NullInt64
	var count, sum, waiting int64
	if s.split == nil {
		err = scoped.db.QueryRow(`SELECT (SELECT MAX(seq) FROM task_events WHERE project=?), COUNT(*), COALESCE(SUM(version),0),
 COUNT(CASE WHEN t.state='running' AND t.resource<>'' AND EXISTS (`+lockHolderQuery+`) THEN 1 END)
 FROM tasks t WHERE t.project=?`, project, project).Scan(&seq, &count, &sum, &waiting)
		return fmt.Sprintf("%d.%d.%d.%d", seq.Int64, count, sum, waiting), err
	}
	err = scoped.db.QueryRow(`SELECT (SELECT MAX(seq) FROM task_events WHERE project=?), COUNT(*), COALESCE(SUM(version),0) FROM tasks WHERE project=?`, project, project).Scan(&seq, &count, &sum)
	if err != nil {
		return "", err
	}
	rows, err := scoped.db.Query(`SELECT id FROM tasks WHERE project=? AND state='running' AND resource<>''`, project)
	if err != nil {
		return "", err
	}
	var candidates []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		candidates = append(candidates, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	for _, id := range candidates {
		resource, _, err := s.ProjectTaskLock(project, id)
		if err != nil {
			return "", err
		}
		if resource != "" {
			waiting++
		}
	}
	return fmt.Sprintf("%d.%d.%d.%d", seq.Int64, count, sum, waiting), nil
}

// LatestTaskEvent returns the newest event sequence number of a project.
func (s *Store) LatestTaskEvent(project string) (int64, error) {
	scoped, err := s.projectStore(project)
	if err != nil {
		return 0, err
	}
	if err := s.drainProjectNotices(project, scoped); err != nil {
		return 0, err
	}
	var seq sql.NullInt64
	err = scoped.db.QueryRow(`SELECT MAX(seq) FROM task_events WHERE project=?`, project).Scan(&seq)
	return seq.Int64, err
}

// RetireTaskReservation forgets the run's reservation ID after the caller has
// removed it from the registry. It is only for runs whose exit and empty
// group were observed.
func (s *Store) TaskRunReservationRetired(run string) error {
	if s.split != nil {
		project, err := s.storeForRun(run)
		if err != nil {
			return err
		}
		err = project.TaskRunReservationRetired(run)
		if err == nil {
			s.split.forgetRun(run)
		}
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		var state string
		if err := tx.QueryRow(`SELECT state FROM task_runs WHERE id=?`, run).Scan(&state); err != nil {
			return err
		}
		if state != "finished" && state != "failed" && state != "cancelled" {
			return fmt.Errorf("%w: run is %s", ErrRejected, state)
		}
		_, err := tx.Exec(`UPDATE task_runs SET detail=detail||'; reservation retired' WHERE id=?`, run)
		return err
	})
}

// TouchCoordinator records that a coordinator chat is connected to the
// project. The window shows how to connect one until this is set.
func (s *Store) TouchCoordinator(project string) error {
	_, err := s.db.Exec(`INSERT INTO coordinator_connections(project,last_seen) VALUES (?,?) ON CONFLICT(project) DO UPDATE SET last_seen=excluded.last_seen`, project, now())
	return err
}

// ClaimCoordinator makes chat the project's active coordinator chat (T-090)
// and returns the chat it replaced, or "", with the process that served that
// chat as recorded (empty when not recorded). The newest chat that acts is
// the coordinator; the one before is told so by its wait. self is the
// process serving chat.
func (s *Store) ClaimCoordinator(project, chat string, self platform.Observation) (string, platform.Observation, error) {
	var old string
	var oldProc platform.Observation
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT chat,pid,start_token,boot_id FROM coordinator_chats WHERE project=?`, project).Scan(&old, &oldProc.PID, &oldProc.StartToken, &oldProc.BootID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if old == chat {
			old, oldProc = "", platform.Observation{}
			// The relay can replace the process while keeping the same chat.
			return refreshCoordinatorProcess(tx, project, chat, self)
		}
		_, err = tx.Exec(`INSERT INTO coordinator_chats(project,chat,since,pid,start_token,boot_id) VALUES (?,?,?,?,?,?) ON CONFLICT(project) DO UPDATE SET chat=excluded.chat,since=excluded.since,pid=excluded.pid,start_token=excluded.start_token,boot_id=excluded.boot_id`,
			project, chat, now(), self.PID, clip(self.StartToken, 128), clip(self.BootID, 128))
		return err
	})
	return old, oldProc, err
}

// RefreshCoordinatorProcess reconnects a relay to the chat it already owns.
// Initializing a different chat must never claim the project.
func (s *Store) RefreshCoordinatorProcess(project, chat string, self platform.Observation) error {
	return s.tx(func(tx *sql.Tx) error { return refreshCoordinatorProcess(tx, project, chat, self) })
}

func refreshCoordinatorProcess(tx *sql.Tx, project, chat string, self platform.Observation) error {
	if self.PID <= 0 || self.StartToken == "" || self.BootID == "" {
		return nil
	}
	start, boot := clip(self.StartToken, 128), clip(self.BootID, 128)
	_, err := tx.Exec(`UPDATE coordinator_chats SET pid=?,start_token=?,boot_id=? WHERE project=? AND chat=? AND (pid<>? OR start_token<>? OR boot_id<>?)`,
		self.PID, start, boot, project, chat, self.PID, start, boot)
	return err
}

// CoordinatorChat returns the project's active coordinator chat, or "".
func (s *Store) CoordinatorChat(project string) (string, error) {
	var chat string
	err := s.db.QueryRow(`SELECT chat FROM coordinator_chats WHERE project=?`, project).Scan(&chat)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return chat, err
}

// CoordinatorLastSeen returns when a coordinator last called this project, or "".
func (s *Store) CoordinatorLastSeen(project string) (string, error) {
	var at string
	err := s.db.QueryRow(`SELECT last_seen FROM coordinator_connections WHERE project=?`, project).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return at, err
}

// NewChatID names one coordinator chat (T-090).
func NewChatID() (string, error) {
	id, err := randomID()
	if err != nil {
		return "", err
	}
	return "chat-" + id[:16], nil
}

// idleKinds are the events after which a worker no longer runs.
var idleKinds = map[string]bool{"report": true, "failed": true, "cancelled": true, "blocked": true, "interrupted": true}
