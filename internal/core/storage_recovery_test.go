package core

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestQueueStorageFailedCommitDoesNotLeak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	s := mustOpen(t, path)
	calls := 0
	err := s.tx(func(tx *sql.Tx) error {
		calls++
		// A statement can succeed with a deferred constraint and then fail at COMMIT.
		if _, e := tx.Exec(`PRAGMA defer_foreign_keys=ON;
UPDATE control SET paused=1;
INSERT INTO aliases(alias,session_key) VALUES('fixture','missing')`); e != nil {
			t.Fatal(e)
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") || calls != 1 {
		t.Fatalf("commit %v calls=%d", err, calls)
	}
	if paused, err := s.Paused(); err != nil || paused {
		t.Errorf("uncommitted change visible: paused=%v err=%v", paused, err)
	}
	if err := s.Pause(); err != nil {
		t.Fatalf("next transaction blocked: %v", err)
	}
	other := mustOpen(t, path)
	if paused, err := other.Paused(); err != nil || !paused {
		t.Fatal(paused, err)
	}
}

func TestQueueStorageRefusesBeforeWAL(t *testing.T) {
	for _, v := range []string{"bad", "99"} {
		t.Run(v, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "queue.sqlite")
			db, err := sql.Open("sqlite", dsn(path))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
 INSERT INTO meta VALUES('schema_version',?)`, v); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := ErrRejected
			if v == "99" {
				want = ErrNewerSchema
			}
			if s, err := Open(path); !errors.Is(err, want) {
				s.Close()
				t.Fatalf("incompatible queue: %v", err)
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
				t.Fatalf("refusal changed database: %v", err)
			}
		})
	}
}

func TestQueueStorageUpgradeRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	s := mustOpen(t, path)
	if _, err := s.db.Exec(`UPDATE control SET paused=1;
 ALTER TABLE local_agents DROP COLUMN harness;
 DELETE FROM meta WHERE key='default_models_filled';
 CREATE TRIGGER fail_upgrade BEFORE INSERT ON meta WHEN NEW.key='schema_version'
 BEGIN SELECT RAISE(ABORT,'late upgrade failure'); END`); err != nil {
		t.Fatal(err)
	}
	if failed, err := Open(path); err == nil || !strings.Contains(err.Error(), "late upgrade failure") {
		failed.Close()
		t.Fatalf("interruption: %v", err)
	}
	var partial bool
	if err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('local_agents') WHERE name='harness')
 OR EXISTS(SELECT 1 FROM meta WHERE key='default_models_filled')`).Scan(&partial); err != nil || partial {
		t.Fatalf("partially migrated=%v err=%v", partial, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER fail_upgrade"); err != nil {
		t.Fatal(err)
	}
	reopened := mustOpen(t, path)
	if paused, err := reopened.Paused(); err != nil || !paused {
		t.Fatal(paused, err)
	}
	if _, err := reopened.db.Exec("SELECT harness FROM local_agents LIMIT 0"); err != nil {
		t.Fatal(err)
	}
}

func TestSplitStorageIncompleteSnapshotMove(t *testing.T) {
	f := newSplitRunFixture(t)
	// The old multi-statement upgrade stopped after dropping the source.
	if _, err := f.computer.Exec(`INSERT INTO task_local_snapshots VALUES('t','a','{"agent":{"model":"saved"}}','when');
 ALTER TABLE task_local_snapshots RENAME TO task_local_snapshots_new`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		s, err := openSplitStore(context.Background(), f.root)
		if err != nil {
			t.Fatal(err)
		}
		snap, ok, err := s.TaskLocalSnapshot("t")
		s.Close()
		if err != nil || !ok || snap.Agent.Model != "saved" {
			t.Fatalf("missing saved task settings: ok=%v err=%v", ok, err)
		}
	}
}

func TestSplitStorageRejectsForeignProjectBeforeUpgrade(t *testing.T) {
	f := newSplitRunFixture(t)
	db := f.projects[projectMigrationFile("Game")]
	if _, err := db.Exec(`UPDATE meta SET value='unrelated' WHERE key='computer_id'; ALTER TABLE tasks DROP COLUMN hard_budget_tokens`); err != nil {
		t.Fatal(err)
	}
	s, err := openSplitStore(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.eachProjectStore(func(*Store) error { return nil }); !errors.Is(err, ErrRejected) {
		t.Errorf("catalog accepted foreign file: %v", err)
	}
	var modified bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('tasks') WHERE name='hard_budget_tokens')`).Scan(&modified); err != nil || modified {
		t.Fatalf("foreign file upgraded=%v err=%v", modified, err)
	}
}

func TestSplitStorageSnapshotCopies(t *testing.T) {
	for _, tc := range []string{"before copy", "after copy", "conflict"} {
		t.Run(tc, func(t *testing.T) {
			f := newSplitRunFixture(t)
			// Older catalogs have a reference to a table moved into the project.
			if _, err := f.computer.Exec(`PRAGMA foreign_keys=OFF;
 DROP TABLE task_local_snapshots;
 CREATE TABLE task_local_snapshots(task_id TEXT PRIMARY KEY REFERENCES "tasks"(id), agent_id TEXT NOT NULL,snapshot_json TEXT NOT NULL,created_at TEXT NOT NULL);
 INSERT INTO task_local_snapshots VALUES ('t','a','{"agent":{"model":"original"}}','then');
 CREATE TABLE task_local_snapshots_new (task_id TEXT PRIMARY KEY,agent_id TEXT NOT NULL,snapshot_json TEXT NOT NULL,created_at TEXT NOT NULL);
 PRAGMA foreign_keys=ON`); err != nil {
				t.Fatal(err)
			}
			if tc != "before copy" {
				if _, err := f.computer.Exec(`INSERT INTO task_local_snapshots_new SELECT * FROM task_local_snapshots`); err != nil {
					t.Fatal(err)
				}
			}
			if tc == "conflict" {
				if _, err := f.computer.Exec(`UPDATE task_local_snapshots_new SET snapshot_json='{}'; ALTER TABLE local_agents DROP COLUMN harness`); err != nil {
					t.Fatal(err)
				}
			}
			s, err := openSplitStore(context.Background(), f.root)
			if tc == "conflict" {
				if !errors.Is(err, ErrRejected) {
					s.Close()
					t.Fatalf("accepted conflict: %v", err)
				}
				var preserved bool
				if err := f.computer.QueryRow(`SELECT (SELECT count(*) FROM task_local_snapshots)=1
 AND (SELECT count(*) FROM task_local_snapshots_new)=1
 AND EXISTS(SELECT 1 FROM pragma_foreign_key_list('task_local_snapshots'))
 AND NOT EXISTS(SELECT 1 FROM pragma_table_info('local_agents') WHERE name='harness')`).Scan(&preserved); err != nil || !preserved {
					t.Fatalf("conflict was not rolled back: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			snap, ok, err := s.TaskLocalSnapshot("t")
			if err != nil || !ok || snap.Agent.Model != "original" {
				t.Fatal(ok, err)
			}
			if err := s.SaveTaskLocalSnapshot("another", snap); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestQueueStorageActiveLocalTasks(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(map[bool]string{false: "queue", true: "split"}[split], func(t *testing.T) {
			f := newTaskFixture(t)
			s := f.st
			if err := s.CreateProject("Site", t.TempDir()); err != nil {
				t.Fatal(err)
			}
			if split {
				if err := ActivateProjectStorage(context.Background(), f.path); err != nil {
					t.Fatal(err)
				}
				s = mustOpen(t, f.path)
			}
			for _, id := range []string{"one", "two"} {
				if err := s.SaveLocalEndpoint(localagent.EndpointConfig{ID: id, Name: id, BaseURL: "http://127.0.0.1:1", Model: "fixture"}); err != nil {
					t.Fatal(err)
				}
				if err := s.SaveLocalAgent(localagent.AgentConfig{ID: "a-" + id, Name: id, EndpointID: id}); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.SyncLocalProvider(""); err != nil {
				t.Fatal(err)
			}
			start := func(project, id, op string) string {
				t.Helper()
				task, _, err := s.StartTask(StartTaskRequest{Project: project, OpID: op, Provider: "local", Model: "a-" + id, Text: op, ByOwner: true})
				if err != nil {
					t.Fatal(err)
				}
				return task
			}
			a := start("Game", "one", "first")
			b := start("Site", "two", "second")
			c := start("Site", "one", "third")
			rows, err := s.ActiveTasksForLocalEndpoint("one")
			if err != nil || len(rows) != 2 || rows[0].TaskID != a || rows[1].TaskID != c || rows[0].AgentID != "a-one" {
				t.Fatalf("active: %+v %v", rows, err)
			}
			if _, err := s.CancelTask(a); err != nil {
				t.Fatal(err)
			}
			corrupt := func(task string) {
				t.Helper()
				if _, err := s.db.Exec("UPDATE task_local_snapshots SET snapshot_json='?' WHERE task_id=?", task); err != nil {
					t.Fatal(err)
				}
			}
			corrupt(a)
			rows, err = s.ActiveTasksForLocalEndpoint("one")
			if err != nil || len(rows) != 1 || rows[0].TaskID != c {
				t.Fatalf("after cancel: %+v %v", rows, err)
			}
			// Changing an endpoint must not redirect an existing task with
			// its frozen configuration. The worker verifies the original
			// catalog, including when there is no separate machine path.
			runs, err := s.TaskRuns(b)
			if err != nil || len(runs) != 1 {
				t.Fatal(err, len(runs))
			}
			path, err := s.WorkerTaskDatabase(f.path, b)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SaveLocalEndpoint(localagent.EndpointConfig{ID: "two", Name: "updated", BaseURL: "http://127.0.0.1:2", Model: "edited"}); err != nil {
				t.Fatal(err)
			}
			openWorker := func(want bool) {
				t.Helper()
				worker, cfg, err := OpenLocalTaskRun(context.Background(), path, runs[0].ID)
				if worker != nil {
					worker.Close()
				}
				if want {
					if err != nil || cfg.Snapshot.Endpoint.BaseURL != "http://127.0.0.1:1" || cfg.Snapshot.EffectiveModel() != "fixture" || cfg.Folder == "" {
						t.Fatalf("changed launch settings: %v", err)
					}
				} else if err == nil || worker != nil {
					t.Fatal("opened unavailable local task")
				}
			}
			openWorker(true)
			if err := s.SetLocalEndpointAutoLoadBlocked("two", true); err != nil {
				t.Fatal(err)
			}
			openWorker(false)
			if err := s.SetLocalEndpointAutoLoadBlocked("two", false); err != nil {
				t.Fatal(err)
			}
			openWorker(true)
			if _, err := s.db.Exec("UPDATE task_local_snapshots SET agent_id='other' WHERE task_id=?", b); err != nil {
				t.Fatal(err)
			}
			openWorker(false)
			if _, err := s.db.Exec("UPDATE task_local_snapshots SET agent_id='a-two' WHERE task_id=?", b); err != nil {
				t.Fatal(err)
			}
			corrupt(b)
			openWorker(false)
			if _, err := s.ActiveTasksForLocalEndpoint("two"); err == nil {
				t.Fatal("unreadable active snapshot reported as idle")
			}
		})
	}
}

func TestQueueStorageReadsDuringWrite(t *testing.T) {
	f := newTaskFixture(t)
	task := f.start(t, "recorded", "claude", "keep committed history")
	reader := mustOpen(t, f.path)
	runs, err := reader.TaskRuns(task)
	if err != nil || len(runs) != 1 {
		t.Fatal(err)
	}
	if _, err := reader.db.Exec("PRAGMA busy_timeout=1"); err != nil {
		t.Fatal(err)
	}
	tx, err := f.st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE tasks SET text='uncommitted' WHERE id=?", task); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.WindowView("Game", ""); err != nil {
		t.Errorf("window: %v", err)
	}
	if _, err := reader.ProjectActivity("Game"); err != nil {
		t.Errorf("sidebar: %v", err)
	}
	if feed, err := reader.TaskFeed(task); err != nil || len(feed.Items) == 0 || feed.Items[0].Text != "keep committed history" {
		t.Errorf("feed: %v", err)
	}
	if tasks, err := reader.Tasks("Game", 10); err != nil || len(tasks) != 1 || tasks[0].Text != "keep committed history" {
		t.Errorf("list: %v", err)
	}
	if got, err := reader.TaskRuns(task); err != nil || len(got) != 1 || got[0].ID != runs[0].ID {
		t.Errorf("runs: %v", err)
	}
	if got, err := reader.TaskRun(runs[0].ID); err != nil || got.ID != runs[0].ID {
		t.Errorf("run: %v", err)
	}
}

func TestSplitStorageRemoteReadsDuringWrite(t *testing.T) {
	p := newNetPair(t)
	task := p.startRemote(t, "preserve", "codex", "original request")
	p.carry(t, true)
	p.carry(t, false)
	if err := ActivateProjectStorage(context.Background(), p.a.path); err != nil {
		t.Fatal(err)
	}
	writer := mustOpen(t, p.a.path)
	reader := mustOpen(t, p.a.path)
	project, err := writer.projectStore("Game")
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := reader.projectStore("Game")
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{reader.db, scoped.db} {
		if _, err := db.Exec("PRAGMA busy_timeout=1"); err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := writer.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Rollback()
	history, err := project.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer history.Rollback()
	if _, err := history.Exec("UPDATE tasks SET text='uncommitted' WHERE id=?", task); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.WindowView("Game", ""); err != nil {
		t.Errorf("window: %v", err)
	}
	if _, err := reader.ProjectActivity("Game"); err != nil {
		t.Errorf("sidebar: %v", err)
	}
	if feed, err := reader.TaskFeed(task); err != nil || feed.Task.Remote == nil || feed.Task.Remote.Unaccepted || len(feed.Items) == 0 || feed.Items[0].Text != "original request" {
		t.Errorf("remote feed: %v", err)
	}
}

func TestSplitStorageFailedRouteCommit(t *testing.T) {
	f := newSplitRunFixture(t)
	s, err := openSplitStore(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Commit the project, then fail at COMMIT of its machine route.
	if _, err := f.computer.Exec(`CREATE TABLE deferred_check(id TEXT REFERENCES projects(name) DEFERRABLE INITIALLY DEFERRED);
 CREATE TRIGGER fail_route AFTER INSERT ON task_storage_routes BEGIN INSERT INTO deferred_check VALUES ('missing'); END`); err != nil {
		t.Fatal(err)
	}
	req := StartTaskRequest{Project: "Game", OpID: "single", Provider: "codex", Text: "one task"}
	if _, _, err := s.StartTask(req); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Fatalf("commit: %v", err)
	}
	if ids, err := s.NextTaskRunIntents(10); err != nil || len(ids) != 0 {
		t.Fatalf("uncommitted route visible: count=%d %v", len(ids), err)
	}
	if _, err := f.computer.Exec("DROP TRIGGER fail_route"); err != nil {
		t.Fatal(err)
	}
	// Only the same explicit request is allowed to complete registration.
	id, created, err := s.StartTask(req)
	if err != nil || created || id == "" {
		t.Fatalf("repair created=%v err=%v", created, err)
	}
	if runs, err := s.TaskRuns(id); err != nil || len(runs) != 1 {
		t.Fatal("unexpected run count", len(runs), err)
	}
	if ids, err := s.NextTaskRunIntents(10); err != nil || len(ids) != 1 {
		t.Fatal("unexpected intent count", len(ids), err)
	}
}

func TestSplitStorageSelectorVersion(t *testing.T) {
	f := newTaskFixture(t)
	generation := projectGenerationPrefix + strings.Repeat("a", 32)
	if _, err := f.st.db.Exec(`INSERT INTO meta VALUES('project_storage_generation',?)`, generation); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		version string
		want    error
	}{{"5", ErrNewerSchema}, {"3", ErrRejected}, {"bad", ErrRejected}} {
		if _, err := f.st.db.Exec(`UPDATE meta SET value=? WHERE key='schema_version'`, tc.version); err != nil {
			t.Fatal(err)
		}
		if s, err := Open(f.path); !errors.Is(err, tc.want) {
			s.Close()
			t.Errorf("version %s: %v", tc.version, err)
		}
		if err := ActivateProjectStorage(context.Background(), f.path); !errors.Is(err, tc.want) || errors.Is(err, ErrProjectStorageNotActivated) {
			t.Errorf("activation with selector version %s: %v", tc.version, err)
		}
	}
}

func TestSplitStorageWatcherRefusesAnotherComputer(t *testing.T) {
	f := newTaskFixture(t)
	ctx := context.Background()
	if err := ActivateProjectStorage(ctx, f.path); err != nil {
		t.Fatal(err)
	}
	s := mustOpen(t, f.path)
	project, err := s.projectStore("Game")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := project.db.Exec(`UPDATE meta SET value='unrelated' WHERE key='computer_id'`); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenTaskEventReader(f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if events, cursor, err := reader.TaskEvents(ctx, "Game", AudienceCoordinator, 7, 20); !errors.Is(err, ErrRejected) || len(events) != 0 || cursor != 7 {
		t.Fatalf("foreign project: count=%d cursor=%d err=%v", len(events), cursor, err)
	}
}
