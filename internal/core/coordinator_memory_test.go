package core

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func openMemoryTestStore(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	st, err := Open(filepath.Join(root, "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	oldTemp := TemporaryFolder
	TemporaryFolder = func(string) bool { return false }
	t.Cleanup(func() { TemporaryFolder = oldTemp })
	folder := filepath.Join(root, "game")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateProject("Game", folder); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(root, exeName("agent"))
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.SetComputerAgent("codex", cli, "", "messenger-only"); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestProjectContextCRUDCapsAndStaleCounter(t *testing.T) {
	st := openMemoryTestStore(t)

	// Empty initial state.
	ctx, err := st.GetProjectContext("Game")
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Project != "Game" || ctx.Version != 0 || ctx.EventsSinceUpdate != 0 {
		t.Fatalf("unexpected initial context: %+v", ctx)
	}

	// Save with oversized values to test cap enforcement.
	longGoal := strings.Repeat("g", MaxProjectContextText+50)
	longFocus := strings.Repeat("f", MaxProjectContextText+50)
	manyAgreements := make([]string, 0, MaxOwnerAgreements+5)
	for i := 0; i < MaxOwnerAgreements+5; i++ {
		manyAgreements = append(manyAgreements, string(rune('A'+i))+"-"+strings.Repeat("a", MaxProjectContextListItem+20))
	}
	holds := []string{"PC-1 uploading 3GB — hold commits"}
	saved, err := st.SaveProjectContext("Game", ProjectContextPatch{
		Goal:            &longGoal,
		CurrentFocus:    &longFocus,
		OwnerAgreements: &manyAgreements,
		MachineRules:    map[string]string{"MacBook": "do not assign tasks", "PC-1": "GPU worker"},
		ActiveHolds:     &holds,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || saved.UpdatedAt == "" {
		t.Fatalf("unexpected version/updated_at: %+v", saved)
	}
	if len([]rune(saved.Goal)) != MaxProjectContextText {
		t.Fatalf("goal len = %d, want %d", len([]rune(saved.Goal)), MaxProjectContextText)
	}
	if len([]rune(saved.CurrentFocus)) != MaxProjectContextText {
		t.Fatalf("focus len = %d, want %d", len([]rune(saved.CurrentFocus)), MaxProjectContextText)
	}
	if len(saved.OwnerAgreements) != MaxOwnerAgreements {
		t.Fatalf("agreements len = %d, want %d", len(saved.OwnerAgreements), MaxOwnerAgreements)
	}
	if len(saved.MachineRules) != 2 || saved.MachineRules["MacBook"] != "do not assign tasks" {
		t.Fatalf("machine rules = %+v", saved.MachineRules)
	}

	// Partial patch: delete one machine rule, clear active_holds with empty slice, keep goal.
	empty := []string{}
	updated, err := st.SaveProjectContext("Game", ProjectContextPatch{
		MachineRules: map[string]string{"MacBook": ""},
		ActiveHolds:  &empty,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || updated.Goal != saved.Goal {
		t.Fatalf("partial patch lost goal: %+v", updated)
	}
	if len(updated.ActiveHolds) != 0 {
		t.Fatalf("active_holds not cleared: %+v", updated.ActiveHolds)
	}
	if _, ok := updated.MachineRules["MacBook"]; ok || updated.MachineRules["PC-1"] != "GPU worker" {
		t.Fatalf("machine rules merge failed: %+v", updated.MachineRules)
	}

	// Simulate a task report event -> events_since_update increments.
	id, _, err := st.StartTask(StartTaskRequest{Project: "Game", Provider: "codex", OpID: "stale-1", Text: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.tx(func(tx *sql.Tx) error {
		return insertTaskEvent(tx, "Game", id, AudienceCoordinator, "report", "Finished work\nИзменения: abc123", "")
	}); err != nil {
		t.Fatal(err)
	}
	afterEvent, err := st.GetProjectContext("Game")
	if err != nil {
		t.Fatal(err)
	}
	if afterEvent.EventsSinceUpdate != 1 {
		t.Fatalf("context_stale_events = %d, want 1", afterEvent.EventsSinceUpdate)
	}

	// Saving context resets events_since_update to 0.
	newFocus := "release prep"
	reset, err := st.SaveProjectContext("Game", ProjectContextPatch{CurrentFocus: &newFocus})
	if err != nil {
		t.Fatal(err)
	}
	if reset.EventsSinceUpdate != 0 || reset.CurrentFocus != "release prep" {
		t.Fatalf("stale counter not reset: %+v", reset)
	}
}

func TestTaskArchiveFTS5SearchAndFilters(t *testing.T) {
	st := openMemoryTestStore(t)

	t1, _, err := st.StartTask(StartTaskRequest{Project: "Game", Provider: "codex", OpID: "arch-1", Title: "Fix shader-v2 lighting", Text: "fix shader"})
	if err != nil {
		t.Fatal(err)
	}
	t2, _, err := st.StartTask(StartTaskRequest{Project: "Game", Provider: "codex", OpID: "arch-2", Title: "Physics collider crash", Text: "fix physics"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.tx(func(tx *sql.Tx) error {
		if err := insertTaskEvent(tx, "Game", t1, AudienceCoordinator, "report",
			"Fixed specular bug in shader-v2.\nИзменения: commit-991a\nФайлы: assets/shaders/water-v2.hlsl", ""); err != nil {
			return err
		}
		return insertTaskEvent(tx, "Game", t2, AudienceCoordinator, "failed",
			"OOM crash while baking navmesh in physics/collider.cpp", "")
	}); err != nil {
		t.Fatal(err)
	}

	// Punctuation, hyphens, quotes, and FTS5 boolean operators must never error.
	for _, q := range []string{
		"shader-v2",
		`"water-v2.hlsl" AND (specular)`,
		"---",
		"OR NOT NEAR:",
		"commit-991a",
	} {
		if _, err := st.SearchTaskArchive("Game", q, "", "", 10); err != nil {
			t.Fatalf("SearchTaskArchive(%q) failed: %v", q, err)
		}
	}

	res, err := st.SearchTaskArchive("Game", "shader-v2", "done", "water-v2.hlsl", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].TaskID != t1 || res[0].CommitRef != "commit-991a" {
		t.Fatalf("unexpected FTS search result: %+v", res)
	}

	failedOnly, err := st.SearchTaskArchive("Game", "", "failed", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(failedOnly) != 1 || failedOnly[0].TaskID != t2 || !strings.Contains(failedOnly[0].Problems, "OOM crash") {
		t.Fatalf("unexpected failed filter result: %+v", failedOnly)
	}
}

func TestMachineStateCRUDAndReadTaskActiveHolds(t *testing.T) {
	st := openMemoryTestStore(t)

	// Default machine state.
	ms, err := st.GetMachineState("")
	if err != nil {
		t.Fatal(err)
	}
	if ms.Hold != MachineHoldNone || ms.Computer == "" {
		t.Fatalf("unexpected default machine state: %+v", ms)
	}

	// Set paused with tags.
	paused, err := st.SetMachineState("", MachineHoldPaused, "uploading 3GB build", []string{"gpu", "windows"})
	if err != nil {
		t.Fatal(err)
	}
	if paused.Hold != MachineHoldPaused || paused.Reason != "uploading 3GB build" || len(paused.Tags) != 2 {
		t.Fatalf("unexpected paused state: %+v", paused)
	}

	// Update hold without passing tags -> preserves existing tags.
	ac, err := st.SetMachineState("", MachineHoldAfterCurrent, "drain", nil)
	if err != nil {
		t.Fatal(err)
	}
	if ac.Hold != MachineHoldAfterCurrent || len(ac.Tags) != 2 {
		t.Fatalf("tags not preserved: %+v", ac)
	}

	// Invalid hold rejected.
	if _, err := st.SetMachineState("", "bogus", "", nil); err == nil {
		t.Fatal("expected error for invalid hold")
	}

	// Active holds injected into ReadTask brief & Rules.
	holds := []string{"PC-1 uploading 3GB — hold commits"}
	if _, err := st.SaveProjectContext("Game", ProjectContextPatch{ActiveHolds: &holds}); err != nil {
		t.Fatal(err)
	}
	taskID, _, err := st.StartTask(StartTaskRequest{Project: "Game", Provider: "codex", OpID: "hold-read", Text: "inspect"})
	if err != nil {
		t.Fatal(err)
	}
	runs, err := st.NextTaskRunIntents(10)
	if err != nil || len(runs) == 0 {
		t.Fatalf("NextTaskRunIntents: %v, %v", runs, err)
	}
	run, err := st.TaskRun(runs[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.BeginTaskRun(run.ID, "res"); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTaskRunProcess(run.ID, platform.Observation{PID: 9, PGID: 9, StartToken: "s", BootID: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := st.BindTaskSession(run.ID, "019a0000-0000-7000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	_ = taskID
	brief, err := st.ReadTask(run.ID, run.Receipt, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(brief.ActiveHolds) != 1 || !strings.Contains(brief.Rules, "ACTIVE PROJECT HOLD: PC-1 uploading 3GB — hold commits") {
		t.Fatalf("active hold not injected into ReadTask: holds=%+v rules=%q", brief.ActiveHolds, brief.Rules)
	}
}
