package core

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// RunEvidence is what the supervisor observed after a run's process ended.
type RunEvidence struct {
	ExitObserved bool
	ExitCode     int
	// GroupEmpty: the process group was signalled after the exit and was then
	// observed empty. False when it could not be observed.
	GroupEmpty bool
	ProviderOK bool
	Detail     string
	// Reason is the failure class the provider reported (T-034) and ResetAt
	// its limit reset time in RFC 3339; both are only explanations.
	Reason, ResetAt string
	// Cancelled: the run was stopped on request.
	Cancelled bool
	// LastText is the worker's last message; it is shown only when the run
	// failed without a report (T-056).
	LastText string
	// FinalText is the worker's last message in full (T-087).
	FinalText string
	// ReplyText is the completed public reply, when the provider supplied one.
	ReplyText string
	// Usage is what the run spent, when its provider reported it (T-058).
	// It only informs the owner.
	Usage *TaskUsage
	// Leftover names what still runs in the run's group after the worker's
	// own process exited and the group was signalled (D-147). Set only when
	// those processes were listed and the worker is not among them.
	Leftover string
}

// FinishTaskRun verifies a run in one transaction: it revokes the receipt,
// and publishes the disposition only when identity, provider completion, exit
// 0, an empty group and exactly one disposition are all present. An ordinary
// owner chat may supply its disposition as a completed public reply. A cleanly
// observed but invalid run fails the task; unclear evidence blocks it. It
// returns the run's final state; "finished", "failed" and "cancelled" mean the
// process group was observed empty, or the worker's own exit was observed
// after its report and only named leftovers remain (D-147), so the caller may
// retire the reservation.
func (s *Store) FinishTaskRun(run string, ev RunEvidence) (string, error) {
	if s.split != nil {
		project, err := s.storeForRun(run)
		if err != nil {
			return "", err
		}
		return project.FinishTaskRun(run, ev)
	}
	// Read the machine preference before locking the worker's project.
	delays := readArchiveDelays(s.machineDB())
	var final string
	err := s.tx(func(tx *sql.Tx) error {
		r, t, err := runTask(tx, run)
		if err != nil {
			return err
		}
		if r.State != "running" && r.State != "launching" {
			return fmt.Errorf("%w: run is %s", ErrRejected, r.State)
		}
		var bound, read int
		if err := tx.QueryRow(`SELECT identity_bound,read_seen FROM task_runs WHERE id=?`, run).Scan(&bound, &read); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE task_runs SET exit_observed=?,exit_code=?,group_empty=?,provider_ok=?,finished_at=? WHERE id=?`,
			boolInt(ev.ExitObserved), sql.NullInt64{Int64: int64(ev.ExitCode), Valid: ev.ExitObserved}, boolInt(ev.GroupEmpty), boolInt(ev.ProviderOK), now(), run); err != nil {
			return err
		}
		// D-147 (Q-030): once the worker recorded its report or question and
		// its own process exited, processes it left behind do not keep the
		// run open; they are named instead.
		leftover := ev.ExitObserved && !ev.GroupEmpty && !ev.Cancelled && ev.Leftover != "" && r.Disposition != ""
		clean := ev.ExitObserved && (ev.GroupEmpty || leftover)
		if err := closeRunSteers(tx, t.ID, run); err != nil {
			return err
		}
		verified := clean && bound == 1 && ev.ExitCode == 0 && ev.ProviderOK
		var plainChat, acceptedReply bool
		if verified && !ev.Cancelled && r.Disposition == "" {
			plainChat, err = plainOwnerChat(tx, t)
			if err != nil {
				return err
			}
			if reply := strings.TrimSpace(ev.ReplyText); plainChat && reply != "" {
				// Reuse the existing saved reply and delivery path, including
				// queued owner notes and reports to the initiating computer.
				r.Disposition, r.DispositionText = DispositionReport, clip(reply, MaxTaskOutput)
				if _, err := tx.Exec(`UPDATE task_runs SET disposition=?,disposition_text=? WHERE id=?`, r.Disposition, r.DispositionText, run); err != nil {
					return err
				}
				acceptedReply = true
			}
		}
		group := "empty group"
		if leftover {
			group = "worker exited, left running: " + ev.Leftover
		}
		var detail string
		switch {
		case !clean:
			final = "blocked"
			detail = "process exit or empty process group not observed; nothing is retried"
		case ev.Cancelled:
			final = "cancelled"
			detail = "cancelled; the process exited"
		case verified && r.Disposition != "":
			final = "finished"
			detail = "verified: identity, completion, exit 0, " + group + ", one " + r.Disposition
			if acceptedReply {
				detail = "verified: identity, completion, exit 0, " + group + ", final reply"
			}
		case plainChat:
			final = "failed"
			detail = "the agent finished without a final reply"
		case verified && t.Provider == "antigravity" && read == 0 && ev.Reason == "":
			final = "failed"
			detail = "Antigravity exited successfully without a recorded kotel_task.read_task for this run. Check task MCP discovery before requesting another run. No report or question was recorded."
		case leftover:
			final = "failed"
			detail = failedRunWhy(ev, bound == 1, r.Disposition) + fmt.Sprintf(" (exit %d, identity %t, provider %t, disposition %q, %s)", ev.ExitCode, bound == 1, ev.ProviderOK, r.Disposition, group)
		default:
			final = "failed"
			detail = failedRunWhy(ev, bound == 1, r.Disposition) + fmt.Sprintf(" (exit %d, identity %t, provider %t, disposition %q)", ev.ExitCode, bound == 1, ev.ProviderOK, r.Disposition)
		}
		if ev.Detail != "" {
			detail += "; " + ev.Detail
		}
		if final == "failed" && r.Disposition == "" && ev.LastText != "" {
			if !plainChat {
				detail += "; no report"
			}
			detail += "; last worker message: " + ev.LastText
		}
		if err := setRunState(tx, run, final, detail, "running", "launching"); err != nil {
			return err
		}
		if leftover {
			if err := insertTaskEvent(tx, t.Project, t.ID, AudienceLog, "leftover", "the worker exited; still running on this computer: "+ev.Leftover, ""); err != nil {
				return err
			}
		}
		// T-058: add what the run spent before any event goes out, so a
		// task of another computer reports the new total with it.
		if err := addTaskUsage(tx, t.ID, ev.Usage); err != nil {
			return err
		}
		// T-087: keep the worker's full last message before any event, so
		// a task of another computer sends it ahead of its report.
		if final == "finished" || final == "failed" {
			output := ev.FinalText
			if acceptedReply {
				output = r.DispositionText
			}
			if err := saveTaskOutput(tx, t.ID, r.Ordinal, output); err != nil {
				return err
			}
		}
		switch final {
		case "finished":
			if held, err := holdForOwnerNotes(tx, t, r); err != nil || held {
				return err
			}
			return publishDisposition(tx, t, r, acceptedReply, delays)
		case "cancelled":
			if err := setTaskState(tx, t.ID, "cancelled", "cancelled by request"); err != nil {
				return err
			}
			return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "cancelled", "the task was cancelled; its report, if any, was not published", "")
		case "failed":
			if err := setTaskState(tx, t.ID, "failed", detail); err != nil {
				return err
			}
			reason, reset := ev.Reason, ev.ResetAt
			if !failureReasons[reason] {
				reason = ""
			}
			if _, err := time.Parse(time.RFC3339, reset); err != nil || reason != "usage_limit" {
				reset = ""
			}
			if reason != "" {
				if _, err := tx.Exec(`UPDATE tasks SET failure_reason=?,failure_reset=? WHERE id=?`, reason, nullString(sql.NullString{String: reset, Valid: reset != ""}), t.ID); err != nil {
					return err
				}
			}
			text := "the run was not verified: " + detail
			if note := failureNote(reason, reset); note != "" {
				text += "\n" + note
			}
			if r.DispositionText != "" {
				text += "\nUnverified text from the worker:\n" + r.DispositionText
			}
			if text, err = withOutputNote(tx, t.ID, text); err != nil {
				return err
			}
			if text, err = withUsageNote(tx, t.ID, text); err != nil {
				return err
			}
			return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "failed", bound4000(text), "")
		default:
			if err := setTaskState(tx, t.ID, "blocked", detail); err != nil {
				return err
			}
			return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "blocked", detail, "")
		}
	})
	return final, err
}

func bound4000(text string) string {
	if utf8.RuneCountInString(text) > MaxDispositionText+1000 {
		return string([]rune(text)[:MaxDispositionText+1000])
	}
	return text
}

func publishDisposition(tx *sql.Tx, t Task, r TaskRun, plainReply bool, delays ArchiveDelays) error {
	switch r.Disposition {
	case DispositionReport:
		if err := setTaskStateWithDeadline(tx, t.ID, "done", "reported", t.SenderAgent, delays); err != nil {
			return err
		}
		text, err := withOutputNote(tx, t.ID, r.DispositionText)
		if err != nil {
			return err
		}
		if text, err = withUsageNote(tx, t.ID, text); err != nil {
			return err
		}
		if text, err = imagesNote(tx, r.ID, text); err != nil {
			return err
		}
		if err := forwardImages(tx, t.ID, r.ID); err != nil {
			return err
		}
		changes, err := runReportFileChanges(tx, r.ID)
		if err != nil {
			return err
		}
		if plainReply && t.FromNetwork {
			text = clipNetworkTaskText(text)
		}
		return insertTaskEventWithChanges(tx, t.Project, t.ID, AudienceCoordinator, "report", text, "", changes)
	case DispositionAsk, DispositionAskOwner:
		audience, state := AudienceCoordinator, "waiting_coordinator"
		if r.Disposition == DispositionAskOwner || t.SenderAgent == AudienceOwner {
			audience, state = AudienceOwner, "waiting_owner"
		}
		id, err := randomID()
		if err != nil {
			return err
		}
		id = "q-" + id[:16]
		if _, err := tx.Exec(`UPDATE task_questions SET state='superseded' WHERE task_id=? AND state='open'`, t.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO task_questions(id,task_id,run_id,audience,text,state,created_at) VALUES (?,?,?,?,?,'open',?)`, id, t.ID, r.ID, audience, r.DispositionText, now()); err != nil {
			return err
		}
		if err := setTaskState(tx, t.ID, state, "waiting for an answer"); err != nil {
			return err
		}
		text, err := imagesNote(tx, r.ID, r.DispositionText)
		if err != nil {
			return err
		}
		if err := forwardImages(tx, t.ID, r.ID); err != nil {
			return err
		}
		return insertTaskEvent(tx, t.Project, t.ID, audience, "question", text, id)
	}
	return fmt.Errorf("%w: unknown disposition", ErrRejected)
}
