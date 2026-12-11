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

type briefTaskSummary struct {
	TaskID         string `json:"task_id"`
	Title          string `json:"title"`
	Computer       string `json:"computer"`
	Agent          string `json:"agent"`
	State          string `json:"state"`
	ElapsedText    string `json:"elapsed_text,omitempty"`
	LiveTokensText string `json:"live_tokens_text,omitempty"`
	BudgetWarning  string `json:"budget_warning,omitempty"`
}

type projectBriefResult struct {
	Project            string              `json:"project"`
	ActiveHolds        []string            `json:"active_holds,omitempty"`
	Goal               string              `json:"goal,omitempty"`
	CurrentFocus       string              `json:"current_focus,omitempty"`
	MachineRules       map[string]string   `json:"machine_rules,omitempty"`
	MachineStates      []core.MachineState `json:"machine_states,omitempty"`
	OwnerAgreements    []string            `json:"owner_agreements,omitempty"`
	Blockers           []string            `json:"blockers,omitempty"`
	NextSteps          []string            `json:"next_steps,omitempty"`
	ActiveTasks        []briefTaskSummary  `json:"active_tasks,omitempty"`
	ContextStaleEvents int64               `json:"context_stale_events,omitempty"`
	Version            int64               `json:"version"`
	UpdatedAt          string              `json:"updated_at,omitempty"`
}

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

func (c *coordinator) attachProjectMemoryHints(result map[string]any) {
	if pctx, err := c.store.GetProjectContext(c.project); err == nil {
		if pctx.EventsSinceUpdate > 0 {
			result["context_stale_events"] = pctx.EventsSinceUpdate
		}
		if len(pctx.ActiveHolds) > 0 {
			result["active_holds"] = pctx.ActiveHolds
		}
	}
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

func (c *coordinator) projectBrief() (any, error) {
	pctx, err := c.store.GetProjectContext(c.project)
	if err != nil {
		return nil, err
	}
	states, err := c.store.ListMachineStates()
	if err != nil {
		return nil, err
	}
	tasks, err := c.store.Tasks(c.project, coordinatorTaskMax)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var active []briefTaskSummary
	for _, t := range tasks {
		if t.FromNetwork || closedTaskStates[t.State] {
			continue
		}
		item := briefTaskSummary{
			TaskID:   t.ID,
			Title:    t.Title,
			Computer: t.Computer,
			Agent:    t.Provider,
			State:    t.State,
		}
		if t.State == "running" {
			if a, err := c.store.TaskActivity(t.ID); err == nil {
				_, item.ElapsedText, _, item.LiveTokensText, item.BudgetWarning = computeRunningMetrics(now, t.CreatedAt, a)
			}
		}
		active = append(active, item)
	}
	return projectBriefResult{
		Project:            c.project,
		ActiveHolds:        pctx.ActiveHolds,
		Goal:               pctx.Goal,
		CurrentFocus:       pctx.CurrentFocus,
		MachineRules:       pctx.MachineRules,
		MachineStates:      states,
		OwnerAgreements:    pctx.OwnerAgreements,
		Blockers:           pctx.Blockers,
		NextSteps:          pctx.NextSteps,
		ActiveTasks:        active,
		ContextStaleEvents: pctx.EventsSinceUpdate,
		Version:            pctx.Version,
		UpdatedAt:          pctx.UpdatedAt,
	}, nil
}

func (c *coordinator) saveProjectContext(patch core.ProjectContextPatch) (any, error) {
	return c.store.SaveProjectContext(c.project, patch)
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
