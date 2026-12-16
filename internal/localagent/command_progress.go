package localagent

import "strings"

// Similar commands can be useful independent checks. Compare complete
// results across turns, never displayed command prefixes. A reminder
// changes neither the execution policy nor the available step budget.
type commandProgress struct {
	last                  string
	turns, lastStep       int
	reminded, budgetShown bool
}

func (p *commandProgress) observe(step, limit int, result ToolOutcome) string {
	if !p.budgetShown && limit >= 8 && limit-step == 3 {
		p.budgetShown = true
		return "Three steps remain including your answer. Prioritize the outstanding check, then report verified results and any remaining gap."
	}
	if strings.HasPrefix(result.Detail, "local:command_timeout:") {
		p.last = ""
		p.turns = 0
		return "Before another long computation, isolate a small case, bound the iteration count and check that each iteration advances."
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
