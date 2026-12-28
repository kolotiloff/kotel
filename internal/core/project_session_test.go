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

func TestSplitTaskSessionOwnershipAfterReopen(t *testing.T) {
	f := splitSessionFixture(t)
	const session = "fixture-existing-conversation"
	first, run := startSessionTask(t, f, "Game", "first")
	if err := f.st.BindTaskSession(run.ID, session); err != nil {
		t.Fatal(err)
	}
	path, err := f.st.WorkerTaskDatabase(f.path, first)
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
