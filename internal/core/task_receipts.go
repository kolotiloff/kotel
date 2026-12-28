package core

import (
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"
)

// TaskBrief is what read_task returns to the worker.
type TaskBrief struct {
	Provider string `json:"-"`
	TaskID   string `json:"task_id"`
	Project  string `json:"project"`
	Folder   string `json:"folder"`
	Title    string `json:"title"`
	Task     string `json:"task,omitempty"`
	Answer   string `json:"answer,omitempty"`
	Question string `json:"question,omitempty"`
	Run      int    `json:"run"`
	// Note is set on a resumed run whose task text was left out (T-033).
	Note string `json:"note,omitempty"`
	// Rules are the owner's standing rules for this project's workers
	// (T-050), given on every run.
	Rules string `json:"rules,omitempty"`
	// FollowUp is the coordinator's new request on a run that continues a
	// finished task (T-051).
	FollowUp string `json:"follow_up,omitempty"`
	// OwnerNotes is what the owner wrote while the task worked (T-085);
	// HeldReport is the report that was not sent because of them.
	OwnerNotes  string           `json:"owner_notes,omitempty"`
	HeldReport  string           `json:"held_report,omitempty"`
	ActiveHolds []string         `json:"active_holds,omitempty"`
	Attachments []TaskAttachment `json:"-"`
	// CurrentAttachments excludes the original task files on later turns.
	CurrentAttachments []TaskAttachment `json:"-"`
}

// continuedTaskNote tells a continued worker what this run is.
const continuedTaskNote = "This run continues the same conversation after you finished the task. Do what follow_up asks; the task text is the one from your first read_task."

// unreadTaskNote replaces continuedTaskNote when no earlier run read the task
// (T-212).
const unreadTaskNote = "This run continues a task whose earlier run ended before it read the task, so task holds the full task text. Do the task, taking follow_up into account."

// ownerNoteTaskNote tells a worker why its run goes on after its report.
const ownerNoteTaskNote = "This run continues the same conversation. The owner (or the coordinator, where a note starts with «From the coordinator») wrote to you while you worked (owner_notes), " +
	"so your report (held_report) was not sent yet. Take what the owner wrote into account, then end the run as before " +
	"with exactly one report, ask or ask_owner; the report should cover the whole task."

// ownerNotesAlsoNote is added when owner notes come with an answer or a
// follow-up.
const ownerNotesAlsoNote = "The owner or the coordinator also wrote to you while you worked: see owner_notes."

// resumedTaskNote tells a resumed worker where its task text is.
const resumedTaskNote = "This run continues the same conversation, which already has the task from your first read_task. " +
	"Call read_task with include_task: true only if you no longer have it."

// ReadTask returns the task and, for a resumed run, the question and answer.
// A resumed run continues the same conversation, so the task text is left
// out unless includeTask asks for it (T-033).
func (s *Store) ReadTask(run, receipt string, includeTask bool) (TaskBrief, error) {
	var b TaskBrief
	err := s.tx(func(tx *sql.Tx) error {
		r, t, err := taskRunForReceipt(tx, run, receipt)
		if err != nil {
			return err
		}
		plainChat, err := plainOwnerChat(tx, t)
		if err != nil {
			return err
		}
		b = TaskBrief{Provider: t.Provider, TaskID: t.ID, Project: t.Project, Folder: t.Folder, Title: t.Title, Task: t.Text, Run: r.Ordinal}
		if err := tx.QueryRow(`SELECT rules FROM tasks WHERE id=?`, t.ID).Scan(&b.Rules); err != nil {
			return err
		}
		if pctx, err := readProjectContextTx(tx, t.Project); err == nil && len(pctx.ActiveHolds) > 0 {
			b.ActiveHolds = pctx.ActiveHolds
			var holdLines []string
			for _, h := range pctx.ActiveHolds {
				holdLines = append(holdLines, "ACTIVE PROJECT HOLD: "+h)
			}
			holdBlock := strings.Join(holdLines, "\n")
			if strings.TrimSpace(b.Rules) == "" {
				b.Rules = holdBlock
			} else {
				b.Rules = holdBlock + "\n\n" + b.Rules
			}
		}
		// T-212: when no earlier run read the task (the first one failed
		// before it could), the conversation lacks it: give it in full.
		var readBefore int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM task_runs WHERE task_id=? AND ordinal<? AND read_seen=1`, t.ID, r.Ordinal).Scan(&readBefore); err != nil {
			return err
		}
		unread := r.Ordinal > 1 && readBefore == 0
		includeTask = includeTask || unread
		if r.Kind == "answer" {
			if !includeTask {
				b.Task, b.Note = "", resumedTaskNote
			}
			b.Answer = r.Input
			_ = tx.QueryRow(`SELECT text FROM task_questions WHERE task_id=? AND state='answered' ORDER BY rowid DESC LIMIT 1`, t.ID).Scan(&b.Question)
		}
		if r.Kind == "continue" {
			if !includeTask {
				b.Task = ""
			}
			b.Note, b.FollowUp = continuedTaskNote, r.Input
			if unread {
				b.Note = unreadTaskNote
			}
		}
		if r.Kind == "note" {
			if !includeTask {
				b.Task = ""
			}
			b.Note = ownerNoteTaskNote
			if plainChat {
				b.Note = "This run continues the same conversation. Take the latest owner_notes into account when replying. The previous reply is in held_report."
			}
			_ = tx.QueryRow(`SELECT COALESCE(disposition_text,'') FROM task_runs WHERE task_id=? AND ordinal=?`, t.ID, r.Ordinal-1).Scan(&b.HeldReport)
		}
		if b.Attachments, err = getTaskAttachments(tx, t.ID); err != nil {
			return err
		}
		firstCurrent := 0
		if r.Ordinal > 1 {
			firstCurrent = len(b.Attachments)
		}
		if b.Attachments, err = appendRunAttachments(tx, r, b.Attachments); err != nil {
			return err
		}
		b.CurrentAttachments = b.Attachments[firstCurrent:]
		if b.OwnerNotes, err = ownerNotesOf(tx, r.ID); err != nil {
			return err
		}
		if b.OwnerNotes != "" && r.Kind != "note" {
			b.Note = strings.TrimSpace(b.Note + " " + ownerNotesAlsoNote)
		}
		if plainChat {
			b.Note = strings.TrimSpace(b.Note + " This is a direct conversation with the owner. Answer their latest message in their language with a normal final assistant message.")
		} else if t.SenderAgent == AudienceOwner {
			b.Note = strings.TrimSpace(b.Note + " This is a direct conversation with the owner. Answer their latest message in their language. " +
				"For a conversational question, put the actual answer in report.text. Skip task receipts, delivery confirmations and boilerplate about files or tests. " +
				"For requested work, report the result and relevant checks. Use ask_owner for clarification. The owner sees the report as your reply.")
		}
		seen, err := tx.Exec(`UPDATE task_runs SET read_seen=1 WHERE id=? AND read_seen=0`, run)
		if err != nil || b.OwnerNotes == "" {
			return err
		}
		if count, err := seen.RowsAffected(); err != nil || count == 0 {
			return err
		}
		return updateSharedNotes(tx, t.ID, run, "delivered")
	})
	return b, err
}

// CheckTaskReceipt verifies that a worker may still read its open task.
func (s *Store) CheckTaskReceipt(run, receipt string) error {
	return s.readTx(func(tx *sql.Tx) error {
		_, _, err := taskRunForReceipt(tx, run, receipt)
		return err
	})
}

// RecordDisposition stores the run's one terminal disposition provisionally.
// It is published only when the run is verified (FinishTaskRun). A second
// disposition is refused; repeating the identical one is a no-op.
func (s *Store) RecordDisposition(run, receipt, kind, text string) error {
	return s.RecordDispositionImages(run, receipt, kind, text, nil)
}

// RecordDispositionImages records a report or question with the pictures
// the worker attached (T-175). They are kept with the run and published
// with it.
func (s *Store) RecordDispositionImages(run, receipt, kind, text string, images []TaskImageFile) error {
	text = strings.TrimSpace(text)
	types, err := checkTaskImages(images)
	if err != nil {
		return err
	}
	if kind != DispositionReport && kind != DispositionAsk && kind != DispositionAskOwner {
		return fmt.Errorf("%w: unknown disposition", ErrRejected)
	}
	if text == "" || utf8.RuneCountInString(text) > MaxDispositionText {
		return fmt.Errorf("%w: text must be 1..%d characters", ErrRejected, MaxDispositionText)
	}
	return s.tx(func(tx *sql.Tx) error {
		r, _, err := taskRunForReceipt(tx, run, receipt)
		if err != nil {
			return err
		}
		var read int
		if err := tx.QueryRow(`SELECT read_seen FROM task_runs WHERE id=?`, run).Scan(&read); err != nil {
			return err
		}
		if read != 1 {
			return fmt.Errorf("%w: no read_task recorded for run %d. Call read_task first on this task connection and check that it returns run %d. A previous run does not count", ErrRejected, r.Ordinal, r.Ordinal)
		}
		if r.Disposition != "" {
			if r.Disposition == kind && r.DispositionText == text {
				return nil
			}
			return fmt.Errorf("%w: this run already ended with %s; only one report or question per run", ErrRejected, r.Disposition)
		}
		if _, err = tx.Exec(`UPDATE task_runs SET disposition=?,disposition_text=? WHERE id=?`, kind, text, run); err != nil {
			return err
		}
		return insertTaskImages(tx, r.TaskID, run, images, types)
	})
}
