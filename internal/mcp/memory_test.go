package mcp

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestCoordinatorRetiresProjectMemory(t *testing.T) {
	root := t.TempDir()
	st := newCoordinatorStoreAt(t, root)
	db, err := sql.Open("sqlite", filepath.Join(root, "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const legacyPayload = `{"goal":"Legacy project goal","active_holds":["Legacy project hold"]}`
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS project_context (
		project TEXT PRIMARY KEY, payload TEXT NOT NULL, version INTEGER NOT NULL,
		events_since_update INTEGER NOT NULL, updated_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO project_context VALUES ('Game', ?, 1, 4, '')`, legacyPayload); err != nil {
		t.Fatal(err)
	}
	c := startCoordinator(t, st, "Game")
	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"project_brief", map[string]any{}},
		{"save_project_context", map[string]any{"goal": "replaced"}},
	} {
		text, ok := c.tool(call.name, call.args, nil)
		if ok || !strings.Contains(text, call.name+" is retired") || !strings.Contains(text, "AGENTS.md") ||
			!strings.Contains(text, "tasks for live task state") || strings.Contains(text, "Legacy project") {
			t.Fatalf("%s returned %q", call.name, text)
		}
	}

	callWithoutMemory := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		var result map[string]any
		if text, ok := c.tool(tool, args, &result); !ok || strings.Contains(text, "Legacy project") {
			t.Fatalf("%s returned %q", tool, text)
		}
		for _, key := range []string{"active_holds", "context_stale_events"} {
			if _, present := result[key]; present {
				t.Fatalf("%s still returns %s in %v", tool, key, result)
			}
		}
		return result
	}
	tasks := callWithoutMemory("tasks", map[string]any{})
	if unchanged := callWithoutMemory("tasks", map[string]any{"if_version": tasks["version"]}); unchanged["unchanged"] != true {
		t.Fatalf("tasks returned %v for the current version", unchanged)
	}
	after := map[string]any{"after": tasks["cursor"], "timeout_seconds": 1}
	if wait := callWithoutMemory("wait", after); wait["timed_out"] != true {
		t.Fatalf("wait returned %v without events", wait)
	}
	id := startTasks(t, c, 1, "archive")[0]
	finishRun(t, st, id, core.DispositionReport, "Fixed water-v2 lighting.\nИзменения: cs-42\nФайлы: shaders/water-v2.glsl")
	if wait := callWithoutMemory("wait", after); wait["timed_out"] != false {
		t.Fatalf("wait returned %v after reporting a result", wait)
	}
	var payload string
	var stale int
	if err := db.QueryRow(`SELECT payload, events_since_update FROM project_context WHERE project='Game'`).Scan(&payload, &stale); err != nil {
		t.Fatal(err)
	}
	if payload != legacyPayload || stale != 4 {
		t.Fatalf("legacy context changed to %q with stale count %d", payload, stale)
	}
}

func TestCoordinatorSearchTaskArchive(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")
	id := startTasks(t, c, 1, "archive")[0]
	finishRun(t, st, id, core.DispositionReport, "Fixed water-v2 lighting.\nИзменения: cs-42\nФайлы: shaders/water-v2.glsl")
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
	if searchRes.Count != 1 || len(searchRes.Results) != 1 || searchRes.Results[0].TaskID != id || searchRes.Results[0].CommitRef != "cs-42" {
		t.Fatalf("unexpected search_task_archive result: %+v", searchRes)
	}
}

func TestCoordinatorMachineHoldsAndQueuedBehind(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")

	var roster map[string]any
	if text, ok := c.tool("list_agents", map[string]any{}, &roster); !ok || roster["machine_states"] != nil {
		t.Fatalf("list_agents without configured states returned %s", text)
	}
	if _, err := st.SetMachineState("removed-computer", "paused", "old reason", nil); err != nil {
		t.Fatal(err)
	}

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
	var listed struct {
		MachineStates []core.MachineState `json:"machine_states"`
	}
	if text, ok := c.tool("list_agents", map[string]any{}, &listed); !ok || len(listed.MachineStates) != 1 {
		t.Fatalf("list_agents with a local and an unknown hold returned %s", text)
	}
	got := listed.MachineStates[0]
	if got.Computer != ms.Computer || got.Hold != ms.Hold || got.Reason != ms.Reason || strings.Join(got.Tags, ",") != "gpu,primary" {
		t.Fatalf("list_agents returned machine state %+v", got)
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
