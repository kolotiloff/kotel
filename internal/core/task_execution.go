package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func runTask(tx *sql.Tx, run string) (TaskRun, Task, error) {
	r, err := scanRun(tx.QueryRow(`SELECT `+runColumns+` FROM task_runs WHERE id=?`, run).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return r, Task{}, fmt.Errorf("%w: unknown run", ErrRejected)
	}
	if err != nil {
		return r, Task{}, err
	}
	t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=?`, r.TaskID).Scan)
	return r, t, err
}

func setRunState(tx *sql.Tx, run, state, detail string, from ...string) error {
	var current string
	if err := tx.QueryRow(`SELECT state FROM task_runs WHERE id=?`, run).Scan(&current); err != nil {
		return err
	}
	if !contains(from, current) {
		return fmt.Errorf("%w: run is %s", ErrRejected, current)
	}
	_, err := tx.Exec(`UPDATE task_runs SET state=?,detail=? WHERE id=?`, state, detail, run)
	return err
}

func setTaskState(tx *sql.Tx, task, state, detail string) error {
	return setTaskStateWithDeadline(tx, task, state, detail, "", ArchiveDelays{})
}

func setTaskStateWithDeadline(tx *sql.Tx, task, state, detail, sender string, delays ArchiveDelays) error {
	// A task that stops keeps the owner's waiting notes as undelivered;
	// nothing sends them again by itself (T-085).
	switch state {
	case "done", "failed", "cancelled", "blocked", "interrupted":
		if err := notifyPendingOwnerNotes(tx, task, "undelivered", ""); err != nil {
			return err
		}
		if err := updateSharedNotes(tx, task, "", "undelivered"); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE task_owner_notes SET state='undelivered' WHERE task_id=? AND state='pending'`, task); err != nil {
			return err
		}
	}
	finished := sql.NullString{}
	var deadline int64
	if finishedTask(state) {
		at := time.Now().UTC()
		finished = sql.NullString{String: at.Format(time.RFC3339Nano), Valid: true}
		if state == "done" && delays.Owner != "" {
			deadline = delays.deadline(sender, at)
		}
	}
	_, err := tx.Exec(`UPDATE tasks SET state=?,detail=?,updated_at=?,sidebar_until=?,version=version+1,finished_at=COALESCE(?,finished_at),failure_reason=NULL,failure_reset=NULL,
context_snapshot=CASE WHEN state<>'running' AND ?='running' AND context_snapshot IS NOT NULL
 THEN json_object('ordinal',json_extract(context_snapshot,'$.ordinal')+1,'sequence',0) ELSE context_snapshot END,
remote_live_tokens=CASE WHEN ?='running' THEN remote_live_tokens END,
remote_active_started_at=CASE WHEN ?='running' THEN remote_active_started_at END,
hidden_at=CASE WHEN archive_state='removed' THEN COALESCE(hidden_at,?) ELSE hidden_at END WHERE id=?`, state, detail, now(), deadline, nullString(finished), state, state, state, nullString(finished), task)
	return err
}

// Failure reasons a run can report (T-034). They match the adapters'
// classes; anything else is stored as "other".
var failureReasons = map[string]bool{"usage_limit": true, "rate_limit": true, "overload": true, "sign_in": true, "invalid_model": true, "other": true}

// failedRunWhy says in plain words why a run that ended was not accepted
// (T-091), so the owner knows what to do; the raw evidence follows it.
func failedRunWhy(ev RunEvidence, identity bool, disposition string) string {
	switch {
	case ev.Reason == "sign_in":
		return "the agent is not signed in on this computer"
	case ev.Reason == "invalid_model":
		return "the selected model is not available for this agent"
	case ev.Reason == "overload":
		return "the model provider was overloaded before confirming the worker's turn"
	case ev.Reason == "usage_limit" || ev.Reason == "rate_limit":
		return "the agent stopped at a provider limit"
	case !ev.ExitObserved:
		return "the agent program's exit was not observed"
	case !identity && (ev.ExitCode == 0 || disposition != "" || strings.Contains(ev.Detail, "two conversation")):
		return "the agent answered in a different conversation than the one Kotel started, so its result cannot be trusted"
	case identity && disposition == "" && (ev.Detail == "max_steps" || strings.HasPrefix(ev.Detail, "max_steps: ")):
		return "the worker reached its step limit before submitting a report"
	case identity && disposition == "" && strings.HasPrefix(ev.Detail, "loop_detected: stopped after ") && strings.Contains(ev.Detail, " identical tool errors ("):
		return "the worker stopped after repeated tool errors before submitting a report"
	case identity && disposition == "" && (ev.Detail == "loop_detected" || strings.HasPrefix(ev.Detail, "loop_detected: ")):
		return "the worker stopped after repeated tool calls before submitting a report"
	case ev.ExitCode != 0:
		return fmt.Sprintf("the agent program stopped with an error (exit code %d)", ev.ExitCode)
	case !identity:
		return "the agent answered in a different conversation than the one Kotel started, so its result cannot be trusted"
	case !ev.ProviderOK:
		return "the agent did not report a successful end of its work; it may have crashed or been stopped"
	case disposition == "":
		return "the worker ended without sending its report or a question through Kotel (report, ask or ask_owner were never called); with the owner's consent continue_task asks the same conversation to send it"
	}
	return "the run was not accepted"
}

// failureNote is the coordinator line that explains a failure reason. It
// says what to tell the owner; nothing is ever started again by itself.
func failureNote(reason, reset string) string {
	switch reason {
	case "usage_limit":
		if reset != "" {
			return "Reason: usage limit; it resets at " + reset + ". Tell the owner the reset time; do not start this task again before it."
		}
		return "Reason: usage limit; no reset time was reported. Tell the owner; do not start this task again until they decide."
	case "rate_limit":
		return "Reason: rate limit. Tell the owner; do not start this task again by yourself."
	case "overload":
		return "Reason: the provider is overloaded. Tell the owner; do not start this task again by yourself."
	case "sign_in":
		return "Reason: the agent CLI is not signed in on this computer. Ask the owner to sign in."
	case "invalid_model":
		return "Reason: the selected model was rejected by the agent CLI. Choose an available model before starting again."
	}
	return ""
}

// BeginTaskRun is committed BEFORE the reservation and exec. From here a
// crash leaves the run interrupted; it is never launched again.
func (s *Store) BeginTaskRun(run, reservation string) (TaskRun, Task, error) {
	if s.split != nil {
		ctx := context.Background()
		store, err := s.storeForRun(run)
		if err != nil {
			return TaskRun{}, Task{}, err
		}
		var project string
		if err := store.db.QueryRow("SELECT project FROM project_snapshot").Scan(&project); err != nil {
			return TaskRun{}, Task{}, err
		}
		r, t, err := beginSplitLocalRun(ctx, s.db, s.split.open, project, run, reservation)
		if err == nil {
			s.split.mu.Lock()
			s.split.runs[run] = projectMigrationFile(project)
			s.split.mu.Unlock()
		}
		return r, t, err
	}
	var r TaskRun
	var t Task
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		r, t, err = runTask(tx, run)
		if err != nil {
			return err
		}
		var conflict bool
		if err := tx.QueryRow(`SELECT EXISTS(`+lockHolderQuery+`) FROM tasks t WHERE t.id=?`, t.ID).Scan(&conflict); err != nil {
			return err
		}
		if conflict {
			return ErrRejected
		}
		return beginTaskRunTx(tx, tx, &r, &t, reservation, nil)
	})
	return r, t, err
}

func beginTaskRunTx(machine, tx *sql.Tx, r *TaskRun, t *Task, reservation string, checkResume func(Task) error) error {
	if t.State != "running" {
		return fmt.Errorf("%w: task is %s", ErrRejected, t.State)
	}
	if p, err := isPaused(machine); err != nil || p {
		if err == nil {
			err = ErrPaused
		}
		return err
	}
	if t.FromNetwork {
		links, err := taskLink(tx, t.ID)
		if err != nil {
			return err
		}
		if strings.HasPrefix(links.origin.broker, "team:") {
			g, err := checkTeamGrant(machine, *links.origin, t.Project)
			if err == nil {
				var models []string
				if models, err = teamModels(machine, g); err == nil {
					_, err = offeredTeamModel(models, t.Model)
				}
			}
			if err != nil && !errors.Is(err, ErrRejected) {
				return err
			}
			folder, pathErr := CanonicalFolder(t.Folder)
			if err != nil || pathErr != nil || folder != t.Folder || g.Folder != t.Folder || t.SenderAgent == AudienceOwner || t.FullAccess || t.Provider != "claude" || t.Profile != "messenger-only" {
				t.TeamRefusal = "командное разрешение на запуск отозвано"
			}
		}
	}
	if t.CancelRequested {
		if err := setRunState(tx, r.ID, "cancelled", "cancelled before launch", "intent"); err != nil {
			return err
		}
		if err := setTaskState(tx, t.ID, "cancelled", "cancelled before launch"); err != nil {
			return err
		}
		if err := insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "cancelled", "cancelled before the run started", ""); err != nil {
			return err
		}
		return ErrCancelled
	}
	if checkResume != nil && r.Kind != "start" && t.SessionID != "" {
		if err := checkResume(*t); err != nil {
			return err
		}
	}
	// A follow-up or an answer is a new run the owner or coordinator
	// asked for now: it takes the agent's current «Любые команды», so
	// turning it on helps a task started before (T-056). Without the
	// agent row the task keeps what it had.
	if t.AgentHost() != "" || t.RequestedAccess != "" || r.Kind == "answer" || r.Kind == "continue" || r.Kind == "note" {
		var full int
		var err error
		if t.TeamProject() != "" {
			if t.FromNetwork || t.RequestedAccess != "standard" || t.Folder != "" {
				t.TeamRefusal = "Недопустимая задача команды"
			}
		} else if t.AgentHost() != "" {
			granted, paused, profile, readErr := workspacePolicy(machine, t.Computer, t.Provider)
			if readErr != nil {
				return readErr
			}
			if paused || t.Profile != profile {
				t.TeamRefusal = "Разрешения на компьютере проекта изменились. Создайте новую задачу."
			}
			if granted && profile == "worker" && !paused {
				full = 1
			}
		} else if t.OpenAIHost() != "" {
			// A continuation keeps its own access, independent of the Codex CLI.
			if t.FullAccess {
				full = 1
			}
		} else {
			err = machine.QueryRow(`SELECT full_access FROM computer_agents WHERE computer=? AND provider=?`, t.Computer, t.Provider).Scan(&full)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if errors.Is(err, sql.ErrNoRows) && t.Provider == "local" && strings.HasPrefix(t.Model, "la-run-net-") && t.CLI == "local-worker" {
			full = 1
			err = nil
		}
		if t.RequestedAccess == "standard" || (t.RequestedAccess != "" && errors.Is(err, sql.ErrNoRows)) {
			full = 0
			err = nil
		}
		if err == nil && full != 0 && t.FromNetwork {
			on, nerr := netFullAccess(machine)
			if nerr != nil {
				return nerr
			}
			if !on {
				full = 0
			}
		}
		if err == nil && (full != 0) != t.FullAccess {
			if _, err := tx.Exec(`UPDATE tasks SET full_access=? WHERE id=?`, full, t.ID); err != nil {
				return err
			}
			t.FullAccess = full != 0
		}
	}
	if cli := grokBuildCLI(t.Provider, t.CLI); cli != t.CLI {
		if _, err := tx.Exec(`UPDATE tasks SET cli_path=? WHERE id=?`, cli, t.ID); err != nil {
			return err
		}
		t.CLI = cli
	}
	if err := setRunState(tx, r.ID, "launching", "process may start; never launched again", "intent"); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE task_runs SET reservation=?, launched_at=? WHERE id=?`, reservation, now(), r.ID)
	r.State, r.Reservation = "launching", reservation
	return err
}

// ErrCancelled means the task was cancelled before the run launched.
var ErrCancelled = errors.New("task cancelled")

// TaskRunNotStarted is only for a definite OS refusal before the executable
// ran. The task fails; nothing is launched again automatically.
func (s *Store) TaskRunNotStarted(run, reason string) error {
	if s.split != nil {
		project, err := s.storeForRun(run)
		if err != nil {
			return err
		}
		err = project.TaskRunNotStarted(run, reason)
		if err == nil {
			s.split.forgetRun(run)
		}
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		r, t, err := runTask(tx, run)
		if err != nil {
			return err
		}
		if r.Observation.PID != 0 {
			return fmt.Errorf("%w: a process was recorded", ErrRejected)
		}
		return failTaskBeforeStart(tx, r, t, reason, "launching")
	})
}

func failTaskBeforeStart(tx *sql.Tx, run TaskRun, task Task, reason, from string) error {
	if err := setRunState(tx, run.ID, "failed", "not started: "+reason, from); err != nil {
		return err
	}
	detail := "the agent program did not start: " + reason
	if err := setTaskState(tx, task.ID, "failed", detail); err != nil {
		return err
	}
	return insertTaskEvent(tx, task.Project, task.ID, AudienceCoordinator, "failed", detail, "")
}

// RecordTaskRunProcess stores the observed process. Tools stay closed until
// the conversation identity is bound.
func (s *Store) RecordTaskRunProcess(run string, obs platform.Observation) error {
	if s.split != nil {
		project, err := s.storeForRun(run)
		if err != nil {
			return err
		}
		return project.RecordTaskRunProcess(run, obs)
	}
	if obs.PID <= 0 || obs.PGID <= 1 || obs.StartToken == "" || obs.BootID == "" {
		return fmt.Errorf("%w: incomplete process observation", ErrRejected)
	}
	return s.tx(func(tx *sql.Tx) error {
		if err := setRunState(tx, run, "running", "process observed", "launching"); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE task_runs SET pid=?,pgid=?,start_token=?,boot_id=? WHERE id=?`, obs.PID, obs.PGID, obs.StartToken, obs.BootID, run); err != nil {
			return err
		}
		return reportTaskTiming(tx, run, taskLaunchObserved)
	})
}

// SetTaskRunModel records the model a run's CLI reported at its start
// (T-108). It is shown to people only and decides nothing.
func (s *Store) SetTaskRunModel(run, model string) error {
	if s.split != nil {
		project, err := s.storeForRun(run)
		if err != nil {
			return err
		}
		return project.SetTaskRunModel(run, model)
	}
	model = strings.TrimSpace(model)
	if model == "" || len(model) > 120 {
		return nil
	}
	return s.tx(func(tx *sql.Tx) error { return setTaskRunModel(tx, run, model) })
}

// ClearTaskRunModel removes the previous observation when a new process
// resumes a task, since its CLI defaults may have changed.
func (s *Store) ClearTaskRunModel(run string) error {
	if s.split != nil {
		project, err := s.storeForRun(run)
		if err != nil {
			return err
		}
		return project.ClearTaskRunModel(run)
	}
	return s.tx(func(tx *sql.Tx) error { return setTaskRunModel(tx, run, "") })
}

func setTaskRunModel(tx *sql.Tx, run, model string) error {
	var task, previous string
	err := tx.QueryRow(`SELECT t.id,COALESCE(t.ran_model,'') FROM task_runs r JOIN tasks t ON t.id=r.task_id WHERE r.id=?
AND NOT EXISTS (SELECT 1 FROM task_runs newer WHERE newer.task_id=t.id AND newer.ordinal>r.ordinal AND newer.launched_at IS NOT NULL)`, run).Scan(&task, &previous)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if previous == model {
		return nil
	}
	if _, err := tx.Exec(`UPDATE tasks SET ran_model=?,version=version+1 WHERE id=?`, model, task); err != nil {
		return err
	}
	if _, _, err := modelcatalog.SplitReported(model); err != nil {
		return nil
	}
	link, err := taskLink(tx, task)
	if err != nil || link.origin == nil {
		return err
	}
	op, err := randomID()
	if err != nil {
		return err
	}
	origin := link.origin
	return enqueueNet(tx, origin.broker, origin.peer, "ran_model."+op, task, netBody{Kind: "ran_model", Task: origin.task, Model: model})
}

// BindTaskSession checks the conversation ID the CLI reported. A Claude task
// and every resumed run must match the recorded ID exactly. A new Codex task
// binds the first ID once; an ID already bound to another task is refused.
func (s *Store) BindTaskSession(run, session string) error {
	if session == "" || len(session) > 128 || strings.TrimSpace(session) != session {
		return fmt.Errorf("%w: invalid conversation id", ErrRejected)
	}
	if s.split != nil {
		return s.bindSplitTaskSession(run, session)
	}
	return s.bindTaskSession(run, session, nil)
}

func (s *Store) bindTaskSession(run, session string, checkOtherProjects func(Task) error) error {
	return s.tx(func(tx *sql.Tx) error {
		r, t, err := runTask(tx, run)
		if err != nil {
			return err
		}
		if r.State != "running" {
			return fmt.Errorf("%w: run is %s", ErrRejected, r.State)
		}
		var bound int
		if err := tx.QueryRow(`SELECT identity_bound FROM task_runs WHERE id=?`, run).Scan(&bound); err != nil {
			return err
		}
		if bound != 0 && t.SessionID != session {
			return fmt.Errorf("%w: a second conversation id was reported", ErrIdentity)
		}
		if t.SessionID == "" {
			if (t.Provider != "codex" && t.Provider != "cursor" && t.Provider != "antigravity" && t.Provider != "local") || r.Ordinal != 1 {
				return fmt.Errorf("%w: no recorded conversation to resume", ErrIdentity)
			}
			if err := checkTaskSessionAvailable(context.Background(), tx, t, session); err != nil {
				return err
			}
		} else if t.SessionID != session {
			return fmt.Errorf("%w: expected the recorded conversation", ErrIdentity)
		}
		if checkOtherProjects != nil {
			if err := checkOtherProjects(t); err != nil {
				return err
			}
		}
		if bound != 0 {
			return nil
		}
		if t.SessionID == "" {
			if _, err := tx.Exec(`UPDATE tasks SET session_id=? WHERE id=? AND session_id IS NULL`, session, t.ID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`UPDATE task_runs SET identity_bound=1 WHERE id=?`, run)
		return err
	})
}

func checkTaskSessionAvailable(ctx context.Context, db projectRouteQuerier, task Task, session string) error {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks WHERE provider=? AND environment=? AND session_id=?)`,
		task.Provider, task.Environment, session).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("%w: conversation already belongs to another task", ErrIdentity)
	}
	return nil
}

// ErrIdentity means the CLI used a different conversation than recorded.
var ErrIdentity = errors.New("conversation identity mismatch")

// taskRunForReceipt finds the run a worker tool call belongs to. Its tools
// work only while the run is running and its identity is bound; a receipt of
// a finished run is refused.
func taskRunForReceipt(tx *sql.Tx, run, receipt string) (TaskRun, Task, error) {
	r, t, err := runTask(tx, run)
	if err != nil {
		return r, t, err
	}
	var bound int
	if err := tx.QueryRow(`SELECT identity_bound FROM task_runs WHERE id=?`, run).Scan(&bound); err != nil {
		return r, t, err
	}
	if receipt == "" || receipt != r.Receipt || r.State != "running" || bound != 1 {
		return r, t, fmt.Errorf("%w: this run's tools are closed", ErrRejected)
	}
	return r, t, nil
}
