package mcp

import (
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

const (
	defaultSoftBudgetMin    = 60
	defaultSoftBudgetTokens = 40_000_000
)

type budgetWarningItem struct {
	TaskID         string `json:"task_id"`
	Title          string `json:"title"`
	Computer       string `json:"computer"`
	ElapsedText    string `json:"elapsed_text,omitempty"`
	LiveTokensText string `json:"live_tokens_text,omitempty"`
	Warning        string `json:"warning"`
}

func computeRunningMetrics(now time.Time, createdAt string, a core.TaskActivity) (elapsedSec *int64, elapsedText string, liveTokens int64, liveTokensText string, budgetWarning string) {
	var start time.Time
	var startOK bool
	if a.StartedAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, a.StartedAt); err == nil {
			start, startOK = parsed, true
		}
	}
	if !startOK && createdAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, createdAt); err == nil {
			start, startOK = parsed, true
		}
	}
	if startOK {
		sec := max(int64(0), int64(now.Sub(start)/time.Second))
		elapsedSec = &sec
		elapsedText = core.FormatDurationText(sec)
	}
	if a.LiveTokens > 0 {
		liveTokens = a.LiveTokens
		liveTokensText = core.FormatTokenCount(a.LiveTokens)
	}

	var warnings []string
	if elapsedSec != nil {
		if a.HardBudgetMin > 0 && *elapsedSec >= int64(a.HardBudgetMin)*60 {
			warnings = append(warnings, fmt.Sprintf("hard time budget exceeded (%s >= %dm)", elapsedText, a.HardBudgetMin))
		} else {
			softMin := a.SoftBudgetMin
			if softMin <= 0 {
				softMin = defaultSoftBudgetMin
			}
			if *elapsedSec >= int64(softMin)*60 {
				warnings = append(warnings, fmt.Sprintf("soft time budget exceeded (%s >= %dm)", elapsedText, softMin))
			}
		}
	}
	if liveTokens > 0 {
		if a.HardBudgetTokens > 0 && liveTokens >= a.HardBudgetTokens {
			warnings = append(warnings, fmt.Sprintf("hard token budget exceeded (%s >= %s)", liveTokensText, core.FormatTokenCount(a.HardBudgetTokens)))
		} else {
			softTok := a.SoftBudgetTokens
			if softTok <= 0 {
				softTok = defaultSoftBudgetTokens
			}
			if liveTokens >= softTok {
				warnings = append(warnings, fmt.Sprintf("soft token budget exceeded (%s >= %s)", liveTokensText, core.FormatTokenCount(softTok)))
			}
		}
	}
	budgetWarning = strings.Join(warnings, "; ")
	return elapsedSec, elapsedText, liveTokens, liveTokensText, budgetWarning
}

func (c *coordinator) runningBudgetWarnings(now time.Time) []budgetWarningItem {
	rows, err := c.store.RunningTasksForBudgetCheck(c.project)
	if err != nil {
		return nil
	}
	var out []budgetWarningItem
	for _, r := range rows {
		a := core.TaskActivity{
			LiveTokens:       r.LiveTokens,
			StartedAt:        r.StartedAt,
			SoftBudgetMin:    r.SoftBudgetMin,
			SoftBudgetTokens: r.SoftBudgetTokens,
			HardBudgetMin:    r.HardBudgetMin,
			HardBudgetTokens: r.HardBudgetTokens,
		}
		_, elapsedText, _, liveTokensText, warning := computeRunningMetrics(now, r.CreatedAt, a)
		if warning == "" {
			continue
		}
		out = append(out, budgetWarningItem{
			TaskID:         r.TaskID,
			Title:          r.Title,
			Computer:       r.Computer,
			ElapsedText:    elapsedText,
			LiveTokensText: liveTokensText,
			Warning:        warning,
		})
	}
	return out
}

func formatHoldReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ""
	}
	return ": " + reason
}

func (c *coordinator) checkMachineDispatch(computer string, overrideHold, parallel bool) (string, error) {
	target := strings.TrimSpace(computer)
	if target == "" {
		id, err := c.store.ComputerID()
		if err == nil {
			target = id
		}
	}
	if target == "" {
		return "", nil
	}
	ms, err := c.store.GetMachineState(target)
	if err != nil {
		return "", err
	}
	activeID, err := c.store.ActiveTaskOnComputer(c.project, target)
	if err != nil {
		return "", err
	}
	if !overrideHold {
		switch ms.Hold {
		case core.MachineHoldPaused:
			return "", fmt.Errorf("%w: computer %q is paused (hold: paused%s); pass override_hold: true or clear the hold with set_machine_state", core.ErrRejected, target, formatHoldReason(ms.Reason))
		case core.MachineHoldAfterCurrent:
			if activeID != "" {
				return "", fmt.Errorf("%w: computer %q has hold after_current%s while task %s is active; wait for it to finish, pass override_hold: true, or clear the hold with set_machine_state", core.ErrRejected, target, formatHoldReason(ms.Reason), activeID)
			}
		}
	}
	if !parallel && activeID != "" {
		return activeID, nil
	}
	return "", nil
}

func (c *coordinator) searchTaskArchive(query, status, file string, limit int) (any, error) {
	entries, err := c.store.SearchTaskArchive(c.project, query, status, file, limit)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"results": entries,
		"count":   len(entries),
	}, nil
}

func (c *coordinator) setMachineState(computer, hold, reason string, tags []string) (any, error) {
	return c.store.SetMachineState(computer, hold, reason, tags)
}
