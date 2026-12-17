package localagent

import "strings"

// Similar commands can be useful independent checks. Compare complete
// results across turns, never displayed command prefixes. A reminder
// changes neither the execution policy nor the available step budget.
type commandProgress struct {
	failedStep            int
	recoveryShown         bool
	last                  string
	turns, lastStep       int
	reminded, budgetShown bool
}

// Existing guidance takes priority. If it has already been given, a repeated
// command failure can still warrant a warning before the loop guard fires.
func (p *commandProgress) reminder(step int, profile EffortProfile, result ToolOutcome, advanced bool, turns int) string {
	if hint := p.observe(step, profile.MaxSteps, result); hint != "" {
		return hint
	}
	if advanced && turns > 1 && turns == profile.MaxRepeats-1 && result.failedCommandExit() {
		return "Another identical error will stop the run. Inspect actual values without reasserting the same expectation. Verify the requirement and report any unresolved mismatch honestly."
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
	if !p.budgetShown && limit >= 8 && limit-step == 3 {
		p.budgetShown = true
		return "Three steps remain including your answer. Prioritize the outstanding check, then report verified results and any remaining gap."
	}
	if strings.HasPrefix(result.Detail, "local:command_timeout:") {
		p.last = ""
		p.turns = 0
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
	text := strings.TrimSpace(result.Output)
	if result.IsError || text == "" || text == "(exit 0, no output)" || len(text) >= maxCommandOutBytes {
		p.last = ""
		p.turns = 0
		return ""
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

// toolFailureStreak counts identical failures across turns for the loop guard
// and its warning. Calls in a single batch precede any feedback to the model.
type toolFailureStreak struct {
	signature   string
	step, turns int
}

// observe reports whether this failure advanced the count.
func (s *toolFailureStreak) observe(step int, tool string, result ToolOutcome) bool {
	if !result.IsError {
		*s = toolFailureStreak{}
		return false
	}
	signature := tool + ":" + result.Output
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
