package core

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func splitSessionFixture(t *testing.T) taskFixture {
	t.Helper()
	f := newTaskFixture(t)
	if err := f.st.CreateProject("Site", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ActivateProjectStorage(context.Background(), f.path); err != nil {
		t.Fatal(err)
	}
	f.st = mustOpen(t, f.path)
	return f
}

func startSessionTask(t *testing.T, f taskFixture, project, operation string) (string, TaskRun) {
	t.Helper()
	task, created, err := f.st.StartTask(StartTaskRequest{Project: project, OpID: operation, Provider: "codex", Text: "Check project work"})
	if err != nil || !created {
		t.Fatalf("start %s: created=%v err=%v", project, created, err)
	}
	return task, f.launch(t, task, "")
}

func finishSessionTask(t *testing.T, f taskFixture, task string, run TaskRun, session string) {
	t.Helper()
	if err := f.st.BindTaskSession(run.ID, session); err != nil {
		t.Fatal(err)
	}
	path, err := f.st.WorkerTaskDatabase(f.path, task)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := OpenTaskRunStore(context.Background(), path, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	workerFixture := taskFixture{st: worker}
	workerFixture.dispose(t, run, DispositionReport, "First successful local report")
	if final, err := worker.FinishTaskRun(run.ID, cleanExit); err != nil || final != "finished" {
		t.Fatalf("first finish: %s %v", final, err)
	}
	if err := worker.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSplitTaskSessionOwnershipAfterReopen(t *testing.T) {
	f := splitSessionFixture(t)
	const session = "fixture-existing-conversation"
	first, run := startSessionTask(t, f, "Game", "first")
	finishSessionTask(t, f, first, run, session)
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	f.st = mustOpen(t, f.path)
	if _, err := f.st.RevokeInherited(); err != nil {
		t.Fatal(err)
	}
	second, other := startSessionTask(t, f, "Site", "second")
	if err := f.st.BindTaskSession(other.ID, session); !errors.Is(err, ErrIdentity) || strings.Contains(err.Error(), session) {
		t.Fatalf("expected a safe identity refusal: %v", err)
	}
	if saved := f.sessionOf(t, second); saved != "" {
		t.Fatal("refusal changed session ownership")
	}
	if err := f.st.BindTaskSession(other.ID, "fixture-independent-conversation"); err != nil {
		t.Fatalf("independent conversation denied: %v", err)
	}
	if err := f.st.ContinueTask(first, "follow-up", "Review the same work", AudienceCoordinator); err != nil {
		t.Fatal(err)
	}
	resumed := f.launch(t, first, session)
	if resumed.Ordinal != 2 || f.sessionOf(t, first) != session {
		t.Fatal("same-project continuation lost its conversation")
	}
}

func TestSplitTaskSessionOwnershipRejectsStoredDuplicates(t *testing.T) {
	f := splitSessionFixture(t)
	const session = "fixture-previously-duplicated-conversation"
	game, first := startSessionTask(t, f, "Game", "first")
	finishSessionTask(t, f, game, first, session)
	site, second := startSessionTask(t, f, "Site", "second")
	finishSessionTask(t, f, site, second, "fixture-second-conversation")
	if err := f.st.ContinueTask(game, "bind-follow-up", "Check existing work", AudienceCoordinator); err != nil {
		t.Fatal(err)
	}
	alreadyStarted := f.launch(t, game, "")

	// Older clients could persist a duplicate because each project had
	// its own unique index. Recreate only that historic database state.
	project, err := f.st.projectStore("Site")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := project.db.Exec("UPDATE tasks SET session_id=? WHERE id=?", session, site); err != nil {
		t.Fatal(err)
	}
	const reason = "conversation already belongs to another task"
	if err := f.st.BindTaskSession(alreadyStarted.ID, session); !errors.Is(err, ErrIdentity) || !strings.Contains(err.Error(), reason) {
		t.Fatalf("known conflicting session was bound: %v", err)
	}
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	f.st = mustOpen(t, f.path)
	if _, err := f.st.RevokeInherited(); err != nil {
		t.Fatal(err)
	}
	if err := f.st.ContinueTask(site, "launch-follow-up", "Check the other project", AudienceCoordinator); err != nil {
		t.Fatal(err)
	}
	runs, err := f.st.TaskRuns(site)
	if err != nil || len(runs) != 2 {
		t.Fatalf("follow-up intent: count=%d err=%v", len(runs), err)
	}
	intent := runs[1]
	if _, _, err := f.st.BeginTaskRun(intent.ID, "fixture-must-not-launch"); !errors.Is(err, ErrIdentity) || !strings.Contains(err.Error(), reason) {
		t.Fatalf("conflicting continuation was accepted at launch: %v", err)
	}
	rejected, err := f.st.TaskRun(intent.ID)
	if err != nil || rejected.State != "failed" || rejected.Reservation != "" ||
		rejected.Observation.PID != 0 || !strings.Contains(rejected.Detail, reason) || strings.Contains(rejected.Detail, session) {
		t.Fatalf("the refusal was not recorded before launch: state=%q err=%v", rejected.State, err)
	}
	if eligible, err := f.st.NextTaskRunIntents(10); err != nil || len(eligible) != 0 {
		t.Fatalf("a refused continuation can be retried: count=%d err=%v", len(eligible), err)
	}
	if f.sessionOf(t, game) != session || f.sessionOf(t, site) != session {
		t.Fatal("the saved conversation owners were changed")
	}
}

func TestSplitTaskSessionOwnershipSerializesConnections(t *testing.T) {
	f := splitSessionFixture(t)
	secondConnection := mustOpen(t, f.path)
	game, first := startSessionTask(t, f, "Game", "first")
	site, second := startSessionTask(t, f, "Site", "second")
	const session = "fixture-concurrent-conversation"
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		results <- f.st.BindTaskSession(first.ID, session)
	}()
	go func() {
		<-start
		results <- secondConnection.BindTaskSession(second.ID, session)
	}()
	close(start)

	winners := 0
	for range 2 {
		err := <-results
		if err == nil {
			winners++
		} else if !errors.Is(err, ErrIdentity) {
			t.Fatalf("concurrent bind: %v", err)
		}
	}
	gameSession, siteSession := f.sessionOf(t, game), f.sessionOf(t, site)
	if winners != 1 || (gameSession == session) == (siteSession == session) {
		t.Fatalf("expected a single durable owner, got %d successful bindings", winners)
	}
}
