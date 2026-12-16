package core

import (
	"testing"
	"time"
)

func TestRemoteLaunchClockSkew(t *testing.T) {
	p := newNetPair(t)
	id := p.startRemote(t, "remote-clock", "codex", "Clock test")
	p.carry(t, true)
	p.carry(t, false)
	run := p.b.launch(t, p.mirror(t, id).ID, "019a0000-0000-7000-8000-0000000000a1")
	p.carry(t, false)
	s := p.a.st
	var received string
	if err := s.db.QueryRow("SELECT created_at FROM task_events WHERE task_id=? AND kind=?", id, taskLaunchObserved).Scan(&received); err != nil {
		t.Fatal(err)
	}
	// Simulate a saved event from an executor whose clock is behind.
	raw := time.Now().UTC().Add(-52 * time.Second).Format(time.RFC3339Nano)
	if _, err := s.db.Exec("UPDATE task_events SET text=? WHERE task_id=? AND kind=?", raw, id, taskLaunchObserved); err != nil {
		t.Fatal(err)
	}
	check := func(archived bool) {
		t.Helper()
		feed, err := s.TaskFeed(id)
		if err != nil || feed.Task.StartedAt != received || feed.Task.PendingLaunch {
			t.Fatalf("feed start %q, want %q, error %v", feed.Task.StartedAt, received, err)
		}
		rows, err := s.SharedTasks(time.Now().Add(-time.Hour))
		if err != nil || len(rows) != 1 || rows[0].StartedAt != received || rows[0].Archived != archived {
			t.Fatalf("shared launch %+v, error %v", rows, err)
		}
		if archived {
			worker, err := p.b.st.TaskFeed(run.TaskID)
			if err != nil || worker.Task.ActiveDurationMS == nil || rows[0].ActiveDurationMS == nil || feed.Task.ActiveDurationMS == nil ||
				*rows[0].ActiveDurationMS != *worker.Task.ActiveDurationMS || *feed.Task.ActiveDurationMS != *worker.Task.ActiveDurationMS {
				t.Fatal("clock offset entered measured duration")
			}
		} else {
			view, err := s.WindowView("Game", "")
			if err != nil || len(view.Tasks) != 1 || view.Tasks[0].StartedAt != received || view.Tasks[0].ActiveStartedAt == "" {
				t.Fatalf("running launch %+v, error %v", view.Tasks, err)
			}
		}
	}
	check(false)
	p.b.dispose(t, run, DispositionReport, "Done")
	if _, err := p.b.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	p.carry(t, false)
	if err := s.SetTaskArchive(id, "archive", 0); err != nil {
		t.Fatal(err)
	}
	check(true)
	var saved string
	if err := s.db.QueryRow("SELECT text FROM task_events WHERE task_id=? AND kind=?", id, taskLaunchObserved).Scan(&saved); err != nil || saved != raw {
		t.Fatalf("saved launch %q, error %v", saved, err)
	}
}

func TestRemoteLaunchTimeBounds(t *testing.T) {
	const created = "2026-12-16T10:00:00Z"
	const received = "2026-12-16T10:00:02Z"
	const reported = "2026-12-16T11:00:01+01:00"
	for _, tc := range []struct{ start, finish, want string }{
		{reported, "", reported},
		{reported, "2026-12-16T10:00:01.5Z", reported},
		{"2026-12-16T10:00:54Z", "", received},
		{"2026-12-16T09:59:08Z", "2026-12-16T10:00:01Z", ""},
		{"", "", ""},
	} {
		if got := remoteLaunchTime(created, tc.start, received, tc.finish); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}
