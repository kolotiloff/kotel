package localagent

import (
	"regexp"
	"runtime"
	"strings"
)

// Only coordinator workers have report_answer. Keep recovery advice aligned
// with the tools the worker can actually use.
const workerDeliveryHint = "Use report_answer with just the text field for verified exact-format or answer-only replies. Use report for requested details, checks or files and disclose unresolved failures in report.text."

// Similar commands can be useful independent checks. Compare complete
// results across turns, never displayed command prefixes. A reminder
// changes neither the execution policy nor the available step budget.
type commandProgress struct {
	workerReport            bool
	timeoutStep, failedStep int
	recoveryShown           bool
	mixedShown              bool
	last                    string
	turns, lastStep         int
	reminded, budgetShown   bool
}

// A reference identifies a particular capture. Use the actual bounded output
// for repeat detection and diagnostic checks even when the worker saw a preview.
func (o ToolOutcome) diagnosticText() string {
	if o.commandEvidence != "" {
		return o.commandEvidence
	}
	return o.Output
}

// Existing guidance takes priority. If it has already been given, a repeated
// command failure can still warrant a warning before the loop guard fires.
func (p *commandProgress) reminder(step int, profile EffortProfile, result ToolOutcome, advanced bool, turns int) string {
	hint := p.observe(step, profile.MaxSteps, result)
	// Warn on the first interruption. A rewritten command can repeat the
	// same work without matching the literal replay guard.
	if result.commandExitUnknown() {
		return strings.TrimSpace(hint + " The command has no confirmed exit code. Check for partial effects. Do not repeat the workload in a wrapper. Use a smaller independent check with bounded time and memory, or report the unresolved result.")
	}
	if hint != "" {
		return hint
	}
	if advanced && turns > 1 && turns == profile.MaxRepeats-1 && result.failedCommandExit() {
		return "Another identical error will stop the run. Inspect actual values without reasserting the same expectation. Verify the requirement and report any unresolved mismatch honestly."
	}
	// A compound shell can exit successfully after an earlier check failed.
	// Keep the result and review state unchanged. Only prompt the worker
	// once between edits, without claiming that a traceback proves failure.
	if p.workerReport && !p.mixedShown && mixedPythonCheck(result) {
		p.mixedShown = true
		return "A later command can hide an earlier failure. Check just the first failing example independently against the task in a short, separate call. Verify any fix. " + workerDeliveryHint
	}
	return ""
}

func (p *commandProgress) observe(step, limit int, result ToolOutcome) string {
	// Count adjacent turns, not individual calls in a batch. An edit
	// resets the whole tracker in the runner.
	suggestRecovery := false
	if result.failedCommandExit() {
		suggestRecovery = !p.recoveryShown && p.failedStep > 0 && step == p.failedStep+1
		p.failedStep = step
	} else {
		p.failedStep, p.recoveryShown = 0, false
	}
	timedOut := result.commandTimedOut()
	if timedOut {
		p.last, p.turns = "", 0
		if p.workerReport && result.IsError {
			p.timeoutStep = step
		}
	}
	if !p.budgetShown && limit >= 8 && limit-step == 3 {
		p.budgetShown = true
		return "Three steps remain including your answer. Prioritize the outstanding check, then report verified results and any remaining gap."
	}
	if timedOut {
		return "Before another long computation, isolate a small case, bound the iteration count and check that each iteration advances."
	}
	if suggestRecovery {
		p.recoveryShown = true
		p.last, p.turns = "", 0
		return "Two consecutive turns failed. Compare actual and expected results on the smallest failing case against the task before retrying. Keep the supplied tests intact."
	}
	if p.reminded {
		return ""
	}
	text := strings.TrimSpace(result.diagnosticText())
	if result.IsError || text == "" || text == "(exit 0, no output)" || len(text) >= maxCommandOutBytes {
		p.last = ""
		p.turns = 0
		return ""
	}
	// Only a later turn can have acted on a timeout. Let the worker assess
	// the successful result before deciding whether it can finish.
	if p.timeoutStep != 0 && step > p.timeoutStep && result.Detail == "local:exec:0" {
		p.timeoutStep = 0
		p.last, p.turns, p.lastStep = text, 1, step
		return "Check this result against the request. If verification is complete, finish now. Otherwise check only what remains. " + workerDeliveryHint
	}
	if p.last != text {
		p.last, p.turns, p.lastStep = text, 1, step
	} else if step != p.lastStep {
		p.turns++
		p.lastStep = step
		if p.turns >= 3 {
			p.reminded = true
			return "Three turns produced the same output. If the requested checks are complete, report now. Otherwise test the remaining uncertainty by a different method."
		}
	}
	return ""
}

var inlinePython = regexp.MustCompile(`^python3?(?: +-[BEISsu]+)* +- *$`)
var stdinTrace = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):\n  File "<stdin>", line [0-9]+, in `)

// Recognize a literal Python here-document followed by a separate test.
// Skip literal traceback examples and truncated output. This is advisory.
func mixedPythonCheck(result ToolOutcome) bool {
	text := result.diagnosticText()
	if runtime.GOOS == "windows" || result.IsError || result.Detail != "local:exec:0" || len(text) >= maxCommandOutBytes {
		return false
	}
	if !strings.Contains(text, "Traceback (most recent call last):") || !stdinTrace.MatchString(text) {
		return false
	}
	command := strings.TrimSpace(result.Summary)
	first, rest, ok := strings.Cut(command, "\n")
	pre, marker, found := strings.Cut(first, "<<")
	if !ok || !found || !inlinePython.MatchString(pre) || !reviewHereDoc.MatchString(marker) || strings.Contains(command, "Traceback") {
		return false
	}
	_, last, closed := strings.Cut(rest, "\n"+strings.Trim(marker, " '")+"\n")
	if !closed || len(reviewSuccessChain(last)) != 1 {
		return false
	}
	check, _ := reviewCommand(last)
	return check
}

// toolFailureStreak counts identical failures across turns for the loop guard
// and its warning. Calls in a single batch precede any feedback to the model.
type toolFailureStreak struct {
	signature   string
	step, turns int
}

// observe reports whether this failure advanced the count.
func (s *toolFailureStreak) observe(step int, tool string, result ToolOutcome) bool {
	if result.unchanged {
		return false
	}
	if !result.IsError {
		*s = toolFailureStreak{}
		return false
	}
	signature := tool + ":" + result.diagnosticText()
	if signature != s.signature {
		*s = toolFailureStreak{signature: signature, step: step, turns: 1}
		return true
	}
	if step == s.step {
		return false
	}
	s.step = step
	s.turns++
	return true
}
