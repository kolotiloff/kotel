package core

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// workPlan returns the query plan of counting work under where.
func workPlan(t *testing.T, db interface {
	Query(string, ...any) (*sql.Rows, error)
}, where string) string {
	t.Helper()
	rows, err := db.Query(`EXPLAIN QUERY PLAN SELECT COUNT(*) FROM tasks t WHERE ` + where)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(plan, "; ")
}

// T-272: counting the work an update waits for reads only the tasks and
// runs in a current state, never every task a project ever had.
func checkWorkPlan(t *testing.T, name string, db interface {
	Query(string, ...any) (*sql.Rows, error)
}) {
	t.Helper()
	for _, where := range []string{liveWorkWhere, activeWorkWhere} {
		plan := workPlan(t, db, where)
		if strings.Contains(plan, "SCAN") || !strings.Contains(plan, "tasks_state") || !strings.Contains(plan, "task_runs_state") {
			t.Fatalf("%s reads more than current work: %s", name, plan)
		}
	}
}

func TestWorkCountUsesStateIndexes(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	checkWorkPlan(t, "computer database", st.db)

	f := newSplitRunFixture(t)
	s, err := openSplitStore(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files, err := splitProjectFiles(context.Background(), s.db)
	if err != nil || len(files) == 0 {
		t.Fatalf("project files: %v %v", files, err)
	}
	for _, file := range files {
		db, err := s.split.open(file)
		if err != nil {
			t.Fatal(err)
		}
		checkWorkPlan(t, file, db)
	}
	// A project database made before T-272 gets the indexes when opened.
	db, _ := s.split.open(files[0])
	if _, err := db.Exec(`DROP INDEX tasks_state; DROP INDEX task_runs_state`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = openSplitStore(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if db, err = s.split.open(files[0]); err != nil {
		t.Fatal(err)
	}
	checkWorkPlan(t, "older "+files[0], db)
}

// T-513: single-file queues look up mirrors, agent counters and peer
// bindings in tasks on every refresh, even with no active work.
func TestWindowAndPeerLookupIndexes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	checks := []struct{ index, where string }{
		{"tasks_origin", `origin_peer='peer' AND origin_task='task' AND project='game'
 AND origin_broker=(SELECT value FROM meta WHERE key='net_broker')`},
		{"tasks_agent_state", `computer='host' AND provider='local' AND state='done'`},
		{"tasks_agent_day", `computer='host' AND provider='local' AND created_at>='2026-01-01'`},
		{"tasks_remote_route", `remote_computer='host' AND NOT (remote_broker='net' AND remote_peer='peer')`},
		{"tasks_incoming_route", `origin_computer='host' AND NOT (origin_broker='net' AND origin_peer='peer')`},
	}
	for _, phase := range []string{"fresh", "upgraded"} {
		t.Run(phase, func(t *testing.T) {
			st, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			for _, check := range checks {
				plan := workPlan(t, st.db, check.where)
				if !strings.Contains(plan, "SEARCH") || !strings.Contains(plan, check.index+" ") {
					t.Errorf("expected a lookup using %s, got %s", check.index, plan)
				}
			}
			if phase == "fresh" {
				for _, check := range checks {
					if _, err := st.db.Exec("DROP INDEX " + check.index); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
