package mcp

import (
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestCoordinatorProjectBriefHoldsAndStaleEvents(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")

	var saved core.ProjectContext
	if text, ok := c.tool("save_project_context", map[string]any{
		"goal":             "Ship v1.2",
		"current_focus":    "Shader optimization",
		"owner_agreements": []string{"Keep commits atomic"},
		"machine_rules":    map[string]any{"MacBook": "coordinator only"},
		"active_holds":     []string{"PC-1 uploading 3GB — hold commits"},
		"blockers":         []string{"Waiting on texture pack"},
		"next_steps":       []string{"Profile water shader"},
	}, &saved); !ok {
		t.Fatalf("save_project_context failed: %s", text)
	}
	if saved.Version != 1 || saved.Goal != "Ship v1.2" || len(saved.ActiveHolds) != 1 {
		t.Fatalf("unexpected saved context: %+v", saved)
	}

	// project_brief returns active_holds, goal, machine_rules, etc.
	var brief projectBriefResult
	if text, ok := c.tool("project_brief", map[string]any{}, &brief); !ok {
		t.Fatalf("project_brief failed: %s", text)
	}
	if brief.Goal != "Ship v1.2" || len(brief.ActiveHolds) != 1 || brief.ActiveHolds[0] != "PC-1 uploading 3GB — hold commits" {
		t.Fatalf("unexpected brief: %+v", brief)
	}

	// tasks and wait both surface active_holds.
	var tasksRes struct {
		ActiveHolds        []string `json:"active_holds"`
		ContextStaleEvents int64    `json:"context_stale_events"`
		Cursor             int64    `json:"cursor"`
	}
	if text, ok := c.tool("tasks", map[string]any{}, &tasksRes); !ok {
		t.Fatalf("tasks failed: %s", text)
	}
	if len(tasksRes.ActiveHolds) != 1 || tasksRes.ContextStaleEvents != 0 {
		t.Fatalf("tasks hints = %+v", tasksRes)
	}

	var waitTimeout struct {
		ActiveHolds []string `json:"active_holds"`
		TimedOut    bool     `json:"timed_out"`
	}
	if text, ok := c.tool("wait", map[string]any{"after": tasksRes.Cursor, "timeout_seconds": 1}, &waitTimeout); !ok {
		t.Fatalf("wait failed: %s", text)
	}
	if !waitTimeout.TimedOut || len(waitTimeout.ActiveHolds) != 1 {
		t.Fatalf("wait hints = %+v", waitTimeout)
	}

	// Finishing a task increments context_stale_events and indexes into search_task_archive.
	id := startTasks(t, c, 1, "mem")[0]
	finishRun(t, st, id, core.DispositionReport, "Fixed water-v2 lighting.\nИзменения: cs-42\nФайлы: shaders/water-v2.glsl")

	var tasksAfter struct {
		ContextStaleEvents int64 `json:"context_stale_events"`
	}
	if text, ok := c.tool("tasks", map[string]any{}, &tasksAfter); !ok {
		t.Fatalf("tasks after finish failed: %s", text)
	}
	if tasksAfter.ContextStaleEvents != 1 {
		t.Fatalf("context_stale_events = %d, want 1", tasksAfter.ContextStaleEvents)
	}

	// search_task_archive finds the finished task with punctuation/hyphens and filters.
	var searchRes struct {
		Results []core.TaskArchiveEntry `json:"results"`
		Count   int                     `json:"count"`
	}
	if text, ok := c.tool("search_task_archive", map[string]any{
		"query":  "water-v2",
		"status": "done",
		"file":   "water-v2.glsl",
	}, &searchRes); !ok {
		t.Fatalf("search_task_archive failed: %s", text)
	}
	if searchRes.Count != 1 || searchRes.Results[0].TaskID != id || searchRes.Results[0].CommitRef != "cs-42" {
		t.Fatalf("unexpected search_task_archive result: %+v", searchRes)
	}

	// Saving context resets context_stale_events to 0.
	if text, ok := c.tool("save_project_context", map[string]any{"current_focus": "Next milestone"}, &saved); !ok {
		t.Fatalf("save_project_context reset failed: %s", text)
	}
	if saved.EventsSinceUpdate != 0 {
		t.Fatalf("stale events not reset: %+v", saved)
	}
}

func TestCoordinatorMachineHoldsAndQueuedBehind(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")

	// Set paused hold on this computer.
	var ms core.MachineState
	if text, ok := c.tool("set_machine_state", map[string]any{
		"hold":   "paused",
		"reason": "uploading build",
		"tags":   []string{"gpu", "primary"},
	}, &ms); !ok {
		t.Fatalf("set_machine_state failed: %s", text)
	}
	if ms.Hold != "paused" || ms.Reason != "uploading build" || len(ms.Tags) != 2 {
		t.Fatalf("unexpected machine state: %+v", ms)
	}

	// start_task is blocked while paused.
	if text, ok := c.tool("start_task", map[string]any{"op_id": "hold-1", "agent": "codex", "text": "work"}, nil); ok {
		t.Fatalf("expected paused computer to block start_task, got: %s", text)
	} else if !strings.Contains(text, "paused") || !strings.Contains(text, "uploading build") {
		t.Fatalf("expected error to name hold and reason, got: %s", text)
	}

	// override_hold: true bypasses paused.
	var started struct {
		TaskID       string `json:"task_id"`
		QueuedBehind string `json:"queued_behind"`
	}
	if text, ok := c.tool("start_task", map[string]any{"op_id": "hold-2", "agent": "codex", "text": "urgent", "override_hold": true}, &started); !ok {
		t.Fatalf("override_hold should allow start_task: %s", text)
	}
	firstID := started.TaskID

	// after_current blocks a second task while firstID is running.
	if text, ok := c.tool("set_machine_state", map[string]any{"hold": "after_current", "reason": "draining"}, &ms); !ok {
		t.Fatalf("set_machine_state after_current failed: %s", text)
	}
	if text, ok := c.tool("start_task", map[string]any{"op_id": "hold-3", "agent": "codex", "text": "second"}, nil); ok {
		t.Fatalf("expected after_current to block second task, got: %s", text)
	} else if !strings.Contains(text, "after_current") {
		t.Fatalf("expected after_current error, got: %s", text)
	}

	// Clear hold -> start_task succeeds and reports queued_behind firstID when parallel is false.
	if text, ok := c.tool("set_machine_state", map[string]any{"hold": "none", "reason": ""}, &ms); !ok {
		t.Fatalf("set_machine_state none failed: %s", text)
	}
	started = struct {
		TaskID       string `json:"task_id"`
		QueuedBehind string `json:"queued_behind"`
	}{}
	if text, ok := c.tool("start_task", map[string]any{"op_id": "hold-4", "agent": "codex", "text": "second"}, &started); !ok {
		t.Fatalf("start_task after clearing hold failed: %s", text)
	}
	if started.QueuedBehind != firstID {
		t.Fatalf("queued_behind = %q, want %q", started.QueuedBehind, firstID)
	}

	// With parallel: true, queued_behind is omitted.
	started = struct {
		TaskID       string `json:"task_id"`
		QueuedBehind string `json:"queued_behind"`
	}{}
	if text, ok := c.tool("start_task", map[string]any{"op_id": "hold-5", "agent": "codex", "text": "third", "parallel": true}, &started); !ok {
		t.Fatalf("start_task parallel failed: %s", text)
	}
	if started.QueuedBehind != "" {
		t.Fatalf("expected empty queued_behind with parallel=true, got %q", started.QueuedBehind)
	}
}

func TestCoordinatorLiveMetricsAndBudgetWarnings(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")

	var started struct {
		TaskID string `json:"task_id"`
	}
	if text, ok := c.tool("start_task", map[string]any{
		"op_id":              "budget-1",
		"agent":              "codex",
		"text":               "heavy analysis",
		"soft_budget_tokens": 100000,
	}, &started); !ok {
		t.Fatalf("start_task with budget failed: %s", text)
	}
	runs, err := st.NextTaskRunIntents(10)
	if err != nil || len(runs) == 0 {
		t.Fatalf("NextTaskRunIntents: %v, %v", runs, err)
	}
	if _, _, err := st.BeginTaskRun(runs[0], "res"); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTaskRunProcess(runs[0], platform.Observation{PID: 9, PGID: 9, StartToken: "s", BootID: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := st.NoteLiveTokens(runs[0], 250000); err != nil {
		t.Fatal(err)
	}

	var tasksRes struct {
		Tasks  []coordinatorTask `json:"tasks"`
		Cursor int64             `json:"cursor"`
	}
	if text, ok := c.tool("tasks", map[string]any{}, &tasksRes); !ok {
		t.Fatalf("tasks failed: %s", text)
	}
	if len(tasksRes.Tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(tasksRes.Tasks))
	}
	got := tasksRes.Tasks[0]
	if got.ElapsedSec == nil || got.ElapsedText == "" {
		t.Fatalf("missing elapsed metrics: %+v", got)
	}
	if got.LiveTokens != 250000 || got.LiveTokensText != "250K" {
		t.Fatalf("live tokens = %d (%q), want 250000 (250K)", got.LiveTokens, got.LiveTokensText)
	}
	if !strings.Contains(got.BudgetWarning, "soft token budget exceeded") {
		t.Fatalf("expected budget_warning, got %q", got.BudgetWarning)
	}

	// wait also surfaces budget_warnings without killing the worker.
	var waitRes struct {
		BudgetWarnings []budgetWarningItem `json:"budget_warnings"`
	}
	if text, ok := c.tool("wait", map[string]any{"after": tasksRes.Cursor, "timeout_seconds": 1}, &waitRes); !ok {
		t.Fatalf("wait failed: %s", text)
	}
	if len(waitRes.BudgetWarnings) != 1 || waitRes.BudgetWarnings[0].TaskID != started.TaskID {
		t.Fatalf("unexpected wait budget_warnings: %+v", waitRes.BudgetWarnings)
	}
}
