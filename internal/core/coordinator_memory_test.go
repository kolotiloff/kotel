package core

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

func TestReadTaskDoesNotUseLegacyProjectContext(t *testing.T) {
	const (
		legacyPayload   = `{"goal":"Old goal","active_holds":["Hold commits while uploading"]}`
		legacyUpdatedAt = "2026-01-02T03:04:05Z"
		workerRules     = "Use the documented build command."
		request         = "Inspect the build files."
		report          = "Build inspection summary."
	)
	for _, tc := range []struct {
		name          string
		split, legacy bool
	}{
		{name: "single/fresh"},
		{name: "single/legacy", legacy: true},
		{name: "split/fresh", split: true},
		{name: "split/legacy", split: true, legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			var f taskFixture
			var db *sql.DB
			var openStore func() (*Store, error)
			if tc.split {
				layout := newSplitRunFixture(t)
				db = layout.projects[projectMigrationFile("Game")]
				openStore = func() (*Store, error) { return openSplitStore(ctx, layout.root) }
			} else {
				f = newTaskFixture(t)
				db = f.st.db
				openStore = func() (*Store, error) { return Open(f.path) }
			}
			if tc.legacy {
				if _, err := db.Exec(`CREATE TABLE project_context (
 project TEXT PRIMARY KEY, payload TEXT NOT NULL DEFAULT '{}', version INTEGER NOT NULL DEFAULT 0,
 events_since_update INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL DEFAULT ''
);
 INSERT INTO project_context VALUES ('Game', ?, 5, 7, ?)`, legacyPayload, legacyUpdatedAt); err != nil {
					t.Fatal(err)
				}
			}

			st, err := openStore()
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			f.st = st
			if err := st.SetProjectWorkerRules("Game", workerRules); err != nil {
				t.Fatal(err)
			}
			id := f.start(t, "documented-work", "claude", request)
			run := f.launch(t, id, f.sessionOf(t, id))
			path, err := st.WorkerTaskDatabase(f.path, id)
			if err != nil {
				t.Fatal(err)
			}
			worker, err := OpenTaskRunStore(ctx, path, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer worker.Close()
			brief, err := worker.ReadTask(run.ID, run.Receipt, false)
			if err != nil || brief.Task != request || brief.Rules != workerRules {
				t.Fatalf("task brief: %+v, %v", brief, err)
			}
			raw, err := json.Marshal(brief)
			if err != nil || strings.Contains(string(raw), "active_holds") || strings.Contains(string(raw), "Hold commits while uploading") {
				t.Fatalf("task brief exposed legacy context: %s, %v", raw, err)
			}
			if err := worker.RecordDisposition(run.ID, run.Receipt, DispositionReport, report); err != nil {
				t.Fatal(err)
			}
			if state, err := st.FinishTaskRun(run.ID, cleanExit); err != nil || state != "finished" {
				t.Fatalf("finish: %q, %v", state, err)
			}
			entries, err := st.SearchTaskArchive("Game", "inspection", "done", "", 1)
			if err != nil || len(entries) != 1 || entries[0].TaskID != id || entries[0].Summary != report {
				t.Fatalf("search report: %+v, %v", entries, err)
			}
			if tc.legacy {
				var payload, updatedAt string
				var rows, version, events int
				if err := db.QueryRow(`SELECT (SELECT count(*) FROM project_context), payload, version, events_since_update, updated_at
 FROM project_context WHERE project='Game'`).Scan(&rows, &payload, &version, &events, &updatedAt); err != nil || rows != 1 ||
					payload != legacyPayload || version != 5 || events != 7 || updatedAt != legacyUpdatedAt {
					t.Fatalf("legacy context changed: %d %q %d %d %q, %v", rows, payload, version, events, updatedAt, err)
				}
			} else {
				var exists bool
				if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='project_context')`).Scan(&exists); err != nil || exists {
					t.Fatalf("fresh storage created project_context: %t, %v", exists, err)
				}
			}
		})
	}
}

func TestTaskArchiveFTS5SearchAndFilters(t *testing.T) {
	st := newTaskFixture(t).st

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

func TestMachineStateCRUD(t *testing.T) {
	st := newTaskFixture(t).st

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
}
