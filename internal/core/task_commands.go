package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// AnswerTask answers the task's open question and records the next run's
// launch intent, which resumes the same conversation. opID makes it
// idempotent: repeating the same answer returns without a second run. The
// question must be the newest open one and addressed to by (coordinator or
// owner); a late or stale answer is refused.
func (s *Store) AnswerTask(task, question, opID, text, by string, senders ...MessageSender) error {
	return s.taskTx(task, func(machine, tx *sql.Tx) error {
		return answerTask(machine, tx, task, question, opID, text, by, false, false, senders...)
	})
}

// answerTask answers in tx. fromNetwork is set when the computer that
// started the task sends the answer; nobody else answers such a task.
// ownerOver lets the owner answer a question to the coordinator (T-125):
// the owner comes first, and the coordinator learns of it. The coordinator
// may answer a question to the owner, usually with the owner's own words
// from its chat (T-130).
// maxNetOpID bounds an op id built for a message from another computer.
const maxNetOpID = 1024

func answerTask(machine, tx *sql.Tx, task, question, opID, text, by string, fromNetwork, ownerOver bool, senders ...MessageSender) error {
	sender := coordinatorSender(by, senders)
	text = strings.TrimSpace(text)
	// An answer from the computer that started the task carries an op id
	// built here from the network, the computer and the message: with the
	// window's own id it passed 128 characters and the owner's answer was
	// refused (T-210). Only a local caller's id is limited.
	if opID == "" || (len(opID) > 128 && !fromNetwork) || len(opID) > maxNetOpID || text == "" || utf8.RuneCountInString(text) > MaxTaskText {
		return fmt.Errorf("%w: answer needs an operation id and 1..%d characters", ErrRejected, MaxTaskText)
	}
	if by != AudienceCoordinator && by != AudienceOwner {
		return fmt.Errorf("%w: unknown answerer", ErrRejected)
	}
	{
		var qTask, audience, state string
		var oldOp, oldAnswer sql.NullString
		err := tx.QueryRow(`SELECT task_id,audience,state,answer_op,answer FROM task_questions WHERE id=?`, question).Scan(&qTask, &audience, &state, &oldOp, &oldAnswer)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && qTask != task) {
			return fmt.Errorf("%w: unknown question for this task", ErrRejected)
		}
		if err != nil {
			return err
		}
		if state == "answered" {
			if oldOp.String == opID && oldAnswer.String == text {
				return nil
			}
			return fmt.Errorf("%w: this question was already answered", ErrRejected)
		}
		if state != "open" {
			return fmt.Errorf("%w: this question is no longer open", ErrRejected)
		}
		t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=?`, task).Scan)
		if err != nil {
			return err
		}
		direct := t.SenderAgent == AudienceOwner
		if direct && by != AudienceOwner {
			return fmt.Errorf("%w: this question is for the owner", ErrRejected)
		}
		// The coordinator may answer a question to the owner: the owner often
		// answers it in the coordinator's chat (T-130, D-112). The task shows
		// who answered.
		if audience != by && !((ownerOver || direct) && by == AudienceOwner && audience == AudienceCoordinator) && !(by == AudienceCoordinator && audience == AudienceOwner) {
			return fmt.Errorf("%w: this question is for the %s", ErrRejected, audience)
		}
		want := "waiting_coordinator"
		if audience == AudienceOwner {
			want = "waiting_owner"
		}
		if t.State != want || t.CancelRequested {
			return fmt.Errorf("%w: task is %s", ErrRejected, t.State)
		}
		link, err := taskLink(tx, task)
		if err != nil {
			return err
		}
		if link.origin != nil && !fromNetwork {
			return fmt.Errorf("%w: another computer started this task; it is answered there", ErrRejected)
		}
		var used int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM task_questions WHERE answer_op=?`, opID).Scan(&used); err != nil {
			return err
		}
		if used != 0 {
			return fmt.Errorf("%w: this operation id was used for another answer", ErrRejected)
		}
		if link.remote != nil {
			return answerRemoteTask(machine, tx, t, *link.remote, question, opID, text, by, sender)
		}
		if t.SessionID == "" {
			return fmt.Errorf("%w: no recorded conversation to resume", ErrRejected)
		}
		var ordinal int
		if err := tx.QueryRow(`SELECT MAX(ordinal) FROM task_runs WHERE task_id=?`, task).Scan(&ordinal); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE task_questions SET state='answered',answer=?,answer_op=?,answered_by=? WHERE id=?`, text, opID, by, question); err != nil {
			return err
		}
		if err := insertTaskRun(tx, task, ordinal+1, "answer", text, sender); err != nil {
			return err
		}
		if by == AudienceOwner && !fromNetwork && t.SenderAgent == AudienceOwner {
			if err := enableChatCoordinator(tx, t.Project, task, text); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE task_runs SET op_id=? WHERE task_id=? AND ordinal=? AND EXISTS (SELECT 1 FROM message_attachments WHERE task_id=? AND op_id=?)`, opID, task, ordinal+1, task, opID); err != nil {
			return err
		}
		if err := setTaskState(tx, task, "running", "answered; the same conversation resumes"); err != nil {
			return err
		}
		answeredFor := AudienceLog
		if by == AudienceOwner {
			answeredFor = AudienceOwner
		}
		return insertTaskEvent(tx, t.Project, task, answeredFor, "answered", text, question, sender)
	}
}

// ContinueTask sends a follow-up in the saved worker conversation.
// An operation ID makes repeating the same request safe.
func (s *Store) ContinueTask(task, opID, text, by string) error {
	return s.ContinueTaskChecked(task, opID, text, by, nil)
}

// WorkerGone tells whether the recorded worker of an interrupted run is
// certainly gone, and why; an error means it is not certain (D-108).
type WorkerGone func(platform.Observation) (string, error)

// ContinueTaskChecked also accepts an explicit follow-up after interruption
// or blockage once the old worker can be confirmed gone (D-108).
func (s *Store) ContinueTaskChecked(task, opID, text, by string, gone WorkerGone, senders ...MessageSender) error {
	if by != AudienceCoordinator {
		return fmt.Errorf("%w: only the coordinator continues a task", ErrRejected)
	}
	return s.ContinueTaskWithModel(task, opID, text, "", gone, senders...)
}

// ContinueTaskWithModel is the coordinator path. Only the worker model can
// change. The executor resolves the selection against the saved provider.
func (s *Store) ContinueTaskWithModel(task, opID, text, model string, gone WorkerGone, senders ...MessageSender) error {
	text = strings.TrimSpace(text)
	if opID == "" || len(opID) > 128 || text == "" || utf8.RuneCountInString(text) > MaxTaskText {
		return fmt.Errorf("%w: continue needs an operation id and 1..%d characters", ErrRejected, MaxTaskText)
	}
	options := TaskContinuation{Model: model}
	if !options.Valid() {
		return fmt.Errorf("%w: invalid model for follow-up", ErrRejected)
	}
	sender := coordinatorSender(AudienceCoordinator, senders)
	return s.taskTx(task, func(machine, tx *sql.Tx) error {
		if model != "" {
			// Local selections identify an immutable model and harness snapshot.
			// Do not relabel the task while leaving that snapshot in place.
			var pinned bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks WHERE id=? AND provider='local' AND COALESCE(model,'')<>?)`, task, model).Scan(&pinned); err != nil {
				return err
			}
			if pinned {
				return fmt.Errorf("%w: a local task keeps its original model and harness", ErrRejected)
			}
		}
		link, err := taskLink(tx, task)
		if err != nil {
			return err
		}
		if link.remote != nil {
			return continueRemoteTask(machine, tx, task, *link.remote, opID, text, sender, options)
		}
		return continueTaskTx(machine, tx, task, opID, text, gone, false, sender, options)
	})
}

func canResumeTask(state string) bool {
	return state == "done" || state == "failed" || state == "cancelled" || state == "interrupted" || state == "blocked"
}

// continueTaskTx continues a task that runs on this computer. fromNet is
// set when the computer that started it asked (T-113).
func continueTaskTx(machine, tx *sql.Tx, task, opID, text string, gone WorkerGone, fromNet bool, sender MessageSender, options TaskContinuation) error {
	var oldTask, oldInput string
	err := tx.QueryRow(`SELECT task_id,input FROM task_runs WHERE op_id=?`, opID).Scan(&oldTask, &oldInput)
	if err == nil {
		if oldTask == task && oldInput == text {
			return checkContinuationOptions(tx, task, opID, options)
		}
		return fmt.Errorf("%w: this operation id was used for another follow-up", ErrRejected)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=?`, task).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: unknown task", ErrRejected)
	}
	if err != nil {
		return err
	}
	stuck := t.State == "interrupted" || t.State == "blocked"
	if t.archiveState == archiveRemoved || (!fromNet && t.archiveState == archiveStored && sender.Agent != AudienceOwner) {
		return fmt.Errorf("%w: продолжить можно после восстановления задачи из архива", ErrRejected)
	}
	if !canResumeTask(t.State) || (stuck && gone == nil) {
		return fmt.Errorf("%w: this task cannot be continued while it is %s", ErrRejected, t.State)
	}
	link, err := taskLink(tx, task)
	if err != nil {
		return err
	}
	if link.remote != nil || (link.origin != nil && !fromNet) {
		return fmt.Errorf("%w: another computer's coordinator manages this task", ErrRejected)
	}
	if !t.launchedSession {
		return fmt.Errorf("%w: no recorded conversation to continue; start a new task", ErrRejected)
	}
	var paused int
	if err := machine.QueryRow(`SELECT paused FROM computer_agents WHERE computer=? AND provider=?`, t.Computer, t.Provider).Scan(&paused); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if paused != 0 {
		return errAgentPaused(t.Provider)
	}
	if t.State == "interrupted" {
		if err := closeInterruptedRuns(tx, task, gone); err != nil {
			return err
		}
	}
	if t.State == "blocked" {
		if _, err := closeStuckRuns(tx, task, gone, "failed", "blocked; closed for a follow-up: "); err != nil {
			return err
		}
	}
	var open int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM task_runs WHERE task_id=? AND state IN ('intent','launching','running','blocked','interrupted')`, task).Scan(&open); err != nil {
		return err
	}
	if open != 0 {
		return fmt.Errorf("%w: a run of this task is not finished or its outcome is unclear", ErrRejected)
	}
	if options != (TaskContinuation{}) {
		if err := applyContinuationOptions(machine, tx, t, opID, options); err != nil {
			return err
		}
	}
	var ordinal int
	if err := tx.QueryRow(`SELECT MAX(ordinal) FROM task_runs WHERE task_id=?`, task).Scan(&ordinal); err != nil {
		return err
	}
	if err := insertTaskRun(tx, task, ordinal+1, "continue", text, sender); err != nil {
		return err
	}
	if sender.Agent == AudienceOwner && !fromNet && t.SenderAgent == AudienceOwner {
		if err := enableChatCoordinator(tx, t.Project, task, text); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE task_runs SET op_id=? WHERE task_id=? AND ordinal=?`, opID, task, ordinal+1); err != nil {
		return err
	}
	if err := setTaskState(tx, task, "running", "continued; the same conversation resumes"); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE tasks SET finished_at=NULL,cancel_requested=0 WHERE id=?`, task); err != nil {
		return err
	}
	if !fromNet && t.archiveState == archiveStored {
		if err := setTaskArchiveTx(tx, task, t.Project, "", t.archiveVersion+1, nil); err != nil {
			return err
		}
	}
	return insertTaskEvent(tx, t.Project, task, AudienceLog, "continued", text, "", sender)
}

// closeInterruptedRuns closes the task's interrupted runs as failed when
// their workers are certainly gone (D-108).
func closeInterruptedRuns(tx *sql.Tx, task string, gone WorkerGone) error {
	rows, err := tx.Query(`SELECT id,COALESCE(pid,0),COALESCE(pgid,0),COALESCE(start_token,''),COALESCE(boot_id,'') FROM task_runs WHERE task_id=? AND state='interrupted'`, task)
	if err != nil {
		return err
	}
	type run struct {
		id  string
		obs platform.Observation
	}
	var runs []run
	for rows.Next() {
		var r run
		if err := rows.Scan(&r.id, &r.obs.PID, &r.obs.PGID, &r.obs.StartToken, &r.obs.BootID); err != nil {
			rows.Close()
			return err
		}
		runs = append(runs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(runs) == 0 {
		return fmt.Errorf("%w: no interrupted run to close", ErrRejected)
	}
	whys := make([]string, len(runs))
	for i, r := range runs {
		why, err := gone(r.obs)
		if err != nil {
			return fmt.Errorf("%w: the interrupted worker may still run (%v); the task stays as it is", ErrRejected, err)
		}
		whys[i] = why
	}
	for i, r := range runs {
		if err := setRunState(tx, r.id, "failed", "interrupted; closed for a follow-up: "+whys[i], "interrupted"); err != nil {
			return err
		}
	}
	return nil
}

// ErrWorkerMayRun refuses to close a stuck task whose worker may still run.
var ErrWorkerMayRun = errors.New("the worker may still run")

// closeStuckRuns settles the blocked and interrupted runs of a task whose
// workers are certainly gone (D-120). A run that may still be starting or
// running, or a worker that may still run, refuses the whole close.
func closeStuckRuns(tx *sql.Tx, task string, gone WorkerGone, state, detail string) (string, error) {
	var open int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM task_runs WHERE task_id=? AND state IN ('intent','launching','running')`, task).Scan(&open); err != nil {
		return "", err
	}
	if open != 0 {
		return "", fmt.Errorf("%w: a run of this task may still be starting or running; the task stays as it is", ErrRejected)
	}
	rows, err := tx.Query(`SELECT id,COALESCE(pid,0),COALESCE(pgid,0),COALESCE(start_token,''),COALESCE(boot_id,'') FROM task_runs WHERE task_id=? AND state IN ('blocked','interrupted')`, task)
	if err != nil {
		return "", err
	}
	type run struct {
		id  string
		obs platform.Observation
	}
	var runs []run
	for rows.Next() {
		var r run
		if err := rows.Scan(&r.id, &r.obs.PID, &r.obs.PGID, &r.obs.StartToken, &r.obs.BootID); err != nil {
			rows.Close()
			return "", err
		}
		runs = append(runs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	whys := make([]string, len(runs))
	for i, r := range runs {
		why, err := gone(r.obs)
		if err != nil {
			return "", fmt.Errorf("%w: %w (%v); the task stays as it is", ErrRejected, ErrWorkerMayRun, err)
		}
		whys[i] = why
	}
	for i, r := range runs {
		if err := setRunState(tx, r.id, state, detail+whys[i], "blocked", "interrupted"); err != nil {
			return "", err
		}
	}
	if len(whys) == 0 {
		return "no run of it was left open", nil
	}
	return whys[0], nil
}

// CancelTask cancels a task. A task that is waiting, or whose run is only
// recorded, is cancelled at once. A launched run is stopped by the
// supervisor, which signals its process group; the task is cancelled when the
// exit is observed, or blocked if it cannot be. Finished tasks are refused.
// It returns the resulting state.
func (s *Store) CancelTask(task string) (string, error) {
	var state string
	err := s.taskTx(task, func(machine, tx *sql.Tx) error {
		var err error
		state, err = cancelTask(machine, tx, task, s.gone)
		return err
	})
	return state, err
}

// cancelTask cancels in tx and returns the resulting state.
func cancelTask(machine, tx *sql.Tx, task string, gone WorkerGone) (string, error) {
	var state string
	err := func() error {
		t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=?`, task).Scan)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: unknown task", ErrRejected)
		}
		if err != nil {
			return err
		}
		state = t.State
		if link, err := taskLink(tx, task); err != nil {
			return err
		} else if link.remote != nil && t.State != "cancelled" {
			state, err = cancelRemoteTask(machine, tx, t, *link.remote)
			return err
		}
		switch t.State {
		case "cancelled":
			return nil
		case "waiting_coordinator", "waiting_owner":
			if _, err := tx.Exec(`UPDATE task_questions SET state='superseded' WHERE task_id=? AND state='open'`, task); err != nil {
				return err
			}
			state = "cancelled"
			if err := setTaskState(tx, task, state, "cancelled while waiting for an answer"); err != nil {
				return err
			}
			return insertTaskEvent(tx, t.Project, task, AudienceCoordinator, "cancelled", "the task was cancelled", "")
		case "running":
			if _, err := tx.Exec(`UPDATE tasks SET cancel_requested=1,updated_at=?,version=version+1 WHERE id=?`, now(), task); err != nil {
				return err
			}
			var launched int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM task_runs WHERE task_id=? AND state IN ('launching','running')`, task).Scan(&launched); err != nil {
				return err
			}
			if launched == 0 {
				if _, err := tx.Exec(`UPDATE task_runs SET state='cancelled',detail='cancelled before launch' WHERE task_id=? AND state='intent'`, task); err != nil {
					return err
				}
				state = "cancelled"
				if err := setTaskState(tx, task, state, "cancelled before launch"); err != nil {
					return err
				}
				return insertTaskEvent(tx, t.Project, task, AudienceCoordinator, "cancelled", "the task was cancelled before its run started", "")
			}
			state = "cancelling"
			return nil
		case "blocked", "interrupted":
			// D-120: an explicit cancel (the owner's «Закрыть», the
			// coordinator's cancel_task, or the cancel of the computer that
			// gave the task) closes it once its worker is certainly gone.
			if gone == nil {
				return fmt.Errorf("%w: task is %s", ErrRejected, t.State)
			}
			why, err := closeStuckRuns(tx, task, gone, "cancelled", "closed by an explicit cancel: ")
			if err != nil {
				return err
			}
			state = "cancelled"
			if err := setTaskState(tx, task, state, "closed by an explicit cancel: "+why); err != nil {
				return err
			}
			return insertTaskEvent(tx, t.Project, task, AudienceCoordinator, "cancelled", "the task was closed; its worker is certainly gone ("+why+")", "")
		default:
			return fmt.Errorf("%w: task is %s", ErrRejected, t.State)
		}
	}()
	return state, err
}

// CancelRequestedRuns lists launched runs whose task asked to be cancelled.
func (s *Store) CancelRequestedRuns() ([]TaskRun, error) {
	if s.split != nil {
		var out []TaskRun
		err := s.eachProjectStore(func(project *Store) error {
			list, err := project.CancelRequestedRuns()
			out = append(out, list...)
			return err
		})
		return out, err
	}
	var out []TaskRun
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT r.id FROM task_runs r JOIN tasks t ON t.id=r.task_id WHERE t.cancel_requested=1 AND r.state='running'`)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			r, err := scanRun(tx.QueryRow(`SELECT `+runColumns+` FROM task_runs WHERE id=?`, id).Scan)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

// interruptInheritedTaskRuns runs at startup. A run that was launching or
// running belonged to the previous client: its outcome is unknown, its
// reservation stays, and its task is interrupted. It is never relaunched.
func interruptInheritedTaskRuns(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT r.id,r.task_id,t.project FROM task_runs r JOIN tasks t ON t.id=r.task_id WHERE r.state IN ('launching','running')`)
	if err != nil {
		return err
	}
	type item struct{ run, task, project string }
	var items []item
	for rows.Next() {
		var i item
		if err := rows.Scan(&i.run, &i.task, &i.project); err != nil {
			rows.Close()
			return err
		}
		items = append(items, i)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, i := range items {
		const why = "the client restarted during this run; the outcome is unknown and nothing is retried"
		if err := closeRunSteers(tx, i.task, i.run); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE task_runs SET state='interrupted',detail=?,finished_at=? WHERE id=?`, why, now(), i.run); err != nil {
			return err
		}
		if err := setTaskState(tx, i.task, "interrupted", why); err != nil {
			return err
		}
		if err := insertTaskEvent(tx, i.project, i.task, AudienceCoordinator, "interrupted", why, ""); err != nil {
			return err
		}
	}
	return nil
}

// InterruptInheritedTaskRuns marks the previous client's runs interrupted.
func (s *Store) InterruptInheritedTaskRuns() error {
	if s.split != nil {
		return s.eachProjectStore(func(project *Store) error { return project.InterruptInheritedTaskRuns() })
	}
	return s.tx(interruptInheritedTaskRuns)
}
