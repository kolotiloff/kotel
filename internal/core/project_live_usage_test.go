package core

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func TestActiveProjectMigratesRemoteLiveUsage(t *testing.T) {
	pair := newNetPair(t)
	task := pair.startRemote(t, "upgrade", "codex", "Keep this remote task")
	pair.carry(t, true)
	pair.carry(t, false)
	if err := ActivateProjectStorage(context.Background(), pair.a.path); err != nil {
		t.Fatal(err)
	}
	open := func() *Store {
		t.Helper()
		s, err := Open(pair.a.path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if s.split == nil {
			t.Fatal("lost selected project generation")
		}
		return s
	}
	s := open()
	before, err := s.TaskFeed(task)
	if err != nil || len(before.Items) == 0 || before.Task.Remote == nil || before.Task.State != "running" {
		t.Fatalf("selected generation lost the remote task: %+v, %v", before.Task, err)
	}
	if err := s.CreateProject("New", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	dir := s.split.root
	s.Close()
	// Inspect the newly published file without letting the project opener repair it.
	db, err := sql.Open("sqlite", workerProjectDSN(filepath.Join(dir, projectMigrationFile("New"))))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("SELECT remote_live_tokens,remote_live_ordinal FROM tasks LIMIT 0")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	db, err = sql.Open("sqlite", workerProjectDSN(filepath.Join(dir, projectMigrationFile("Game"))))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct {
		name            string
		tokens, ordinal bool
	}{{"neither", false, false}, {"tokens only", true, false}, {"ordinal only", false, true}, {"both manually repaired", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec("UPDATE tasks SET remote_live_tokens=123,remote_live_ordinal=7 WHERE id=?", task); err != nil {
				t.Fatal(err)
			}
			if !tc.tokens {
				if _, err := db.Exec("ALTER TABLE tasks DROP COLUMN remote_live_tokens"); err != nil {
					t.Fatal(err)
				}
			}
			if !tc.ordinal {
				if _, err := db.Exec("ALTER TABLE tasks DROP COLUMN remote_live_ordinal"); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 2; i++ {
				s := open()
				feed, err := s.TaskFeed(task)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(feed.Items, before.Items) {
					t.Fatal("remote task history changed")
				}
				peer := feed.Task.Remote
				if peer == nil || peer.ID != before.Task.Remote.ID || peer.Name != before.Task.Remote.Name ||
					peer.From != before.Task.Remote.From || peer.Lost {
					t.Fatalf("remote task peer changed: %+v", peer)
				}
				got := feed.Task.Quiet
				if tc.tokens && (got == nil || got.LiveTokens == nil || *got.LiveTokens != 123) ||
					!tc.tokens && got != nil && got.LiveTokens != nil {
					t.Fatalf("remote tokens changed: %+v", got)
				}
				var ordinal int
				if err := db.QueryRow("SELECT remote_live_ordinal FROM tasks WHERE id=?", task).Scan(&ordinal); err != nil ||
					tc.ordinal && ordinal != 7 || !tc.ordinal && ordinal != 0 {
					t.Fatalf("remote ordinal = %d, %v", ordinal, err)
				}
				s.Close()
			}
		})
	}

	// When only the ordinal survived a partial repair, the first measurement
	// for that same run must still be accepted through the network mailbox.
	if _, err := db.Exec("UPDATE tasks SET remote_live_tokens=NULL,remote_live_ordinal=1 WHERE id=?", task); err != nil {
		t.Fatal(err)
	}
	pair.a.st = open()
	mirror := pair.mirror(t, task)
	run := pair.b.launch(t, mirror.ID, "019a0000-0000-7000-8000-0000000000b1")
	if err := pair.b.st.NoteLiveTokens(run.ID, 250); err != nil {
		t.Fatal(err)
	}
	pair.carry(t, false)
	feed, err := pair.a.st.TaskFeed(task)
	if err != nil || feed.Task.Quiet == nil || feed.Task.Quiet.LiveTokens == nil || *feed.Task.Quiet.LiveTokens != 250 {
		t.Fatalf("first measurement after partial repair: %+v, %v", feed.Task.Quiet, err)
	}
}

// A project already activated before T-477 is opened independently of the
// machine queue. Both ends must be able to record the first worker launch.
func TestExistingProjectUpgradesRemoteTaskTiming(t *testing.T) {
	pair := newNetPair(t)
	task := pair.startRemote(t, "timing-upgrade", "codex", "Check existing project")
	pair.carry(t, true)
	pair.carry(t, false)
	mirror := pair.mirror(t, task)
	for _, f := range []*taskFixture{&pair.b, &pair.a} {
		activateTimingFixture(t, f)
		reopenBeforeTaskTiming(t, f)
	}
	pair.b.launch(t, mirror.ID, "")
	pair.carry(t, false)
	feed, err := pair.a.st.TaskFeed(task)
	if err != nil {
		t.Fatal(err)
	}
	if feed.Task.PendingLaunch || feed.Task.ActiveStartedAt == "" {
		t.Fatal("missing launch after upgrade")
	}
}

// A receiver can have accepted tasks left in launching when its old
// project database failed to record the worker. Startup must upgrade
// the schema before interrupting those runs, without resubmitting them.
func TestExistingProjectInterruptsInheritedLaunchesAfterUpgrade(t *testing.T) {
	pair := newNetPair(t)
	startRemoteLocalAgent(t, pair)
	pair.carry(t, false)
	pair.startRemote(t, "diagnostics", "codex", "Check project")
	pair.carry(t, true)
	pair.carry(t, false)
	activateTimingFixture(t, &pair.b)
	runs, err := pair.b.st.NextTaskRunIntents(10)
	if err != nil || len(runs) != 2 {
		t.Fatal(len(runs), err)
	}
	for _, id := range runs {
		if _, _, err := pair.b.st.BeginTaskRun(id, "reservation-"+id); err != nil {
			t.Fatal(err)
		}
	}
	reopenBeforeTaskTiming(t, &pair.b)
	if _, err := pair.b.st.RevokeInherited(); err != nil {
		t.Fatal(err)
	}
	for _, id := range runs {
		r, err := pair.b.st.TaskRun(id)
		if err != nil || r.State != "interrupted" {
			t.Fatal(r.State, err)
		}
	}
	if n, err := pair.b.st.LiveWork(); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if intents, err := pair.b.st.NextTaskRunIntents(10); err != nil || len(intents) != 0 {
		t.Fatal(intents, err)
	}
}

func activateTimingFixture(t *testing.T, f *taskFixture) {
	t.Helper()
	if err := ActivateProjectStorage(context.Background(), f.path); err != nil {
		t.Fatal(err)
	}
	s, err := Open(f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.st = s
	t.Cleanup(func() { f.st.Close() })
}

func reopenBeforeTaskTiming(t *testing.T, f *taskFixture) {
	t.Helper()
	file := filepath.Join(f.st.split.root, projectMigrationFile("Game"))
	f.st.Close()
	db, err := sql.Open("sqlite", workerProjectDSN(file))
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"remote_active_duration_ms", "remote_active_started_at", "remote_active_run_ordinal"} {
		if _, err := db.Exec("ALTER TABLE tasks DROP COLUMN " + col); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	db.Close()
	f.st, err = Open(f.path)
	if err != nil {
		t.Fatal(err)
	}
}
