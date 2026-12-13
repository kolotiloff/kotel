package supervisor

import (
	"context"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestRecordCloudTaskTelemetry(t *testing.T) {
	sup, _ := netComputer(t, context.Background(), "telemetry")
	store := sup.store
	taskID, _, err := store.StartTask(core.StartTaskRequest{Project: "Game", Provider: "codex", OpID: "telemetry", Text: "Measure"})
	if err != nil {
		t.Fatal(err)
	}
	start := func(used int64) core.TaskRun {
		t.Helper()
		ids, err := store.NextTaskRunIntents(1)
		if err != nil || len(ids) != 1 {
			t.Fatalf("run: %v %v", ids, err)
		}
		run, _, err := store.BeginTaskRun(ids[0], "fixture-"+ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if err = store.RecordTaskRunProcess(run.ID, platform.Observation{PID: 7, PGID: 7, StartToken: "fixture", BootID: "fixture"}); err != nil {
			t.Fatal(err)
		}
		if err = store.NoteTaskContext(run.ID, &core.ContextWindow{UsedTokens: used, CapacityTokens: 200000}); err != nil {
			t.Fatal(err)
		}
		return run
	}
	run := start(1400)

	// Turn 1: 400 output tokens in ~4s => ~100 tok/s, 50% cache hit.
	if err := sup.recordCloudTaskTelemetry(run, 4*time.Second, &core.TaskUsage{
		InputTokens:  1000,
		CachedTokens: 500,
		OutputTokens: 400,
	}); err != nil {
		t.Fatal(err)
	}

	tel, err := store.TaskTelemetry(taskID)
	if err != nil {
		t.Fatalf("TaskTelemetry after turn 1: %v", err)
	}
	if tel == nil {
		t.Fatal("expected telemetry after turn 1, got nil")
	}
	if len(tel.Steps) != 1 || tel.Steps[0].Step != 1 {
		t.Fatalf("expected 1 step numbered 1, got %+v", tel.Steps)
	}
	if tel.TokensPerSec < 80 || tel.TokensPerSec > 120 {
		t.Fatalf("expected ~100 tok/s, got %.1f", tel.TokensPerSec)
	}
	if tel.CacheHitPercent != 50.0 {
		t.Fatalf("expected 50.0%% cache hit, got %.1f%%", tel.CacheHitPercent)
	}
	if tel.ContextUsed != 1400 || tel.ContextCapacity != 200000 {
		t.Fatalf("unexpected context %d/%d", tel.ContextUsed, tel.ContextCapacity)
	}

	session, err := core.NewSessionUUID()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.BindTaskSession(run.ID, session); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadTask(run.ID, run.Receipt, true); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordDisposition(run.ID, run.Receipt, core.DispositionReport, "Complete"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FinishTaskRun(run.ID, core.RunEvidence{ExitObserved: true, GroupEmpty: true, ProviderOK: true}); err != nil {
		t.Fatal(err)
	}
	if err := store.ContinueTask(taskID, "next", "Continue", core.AudienceCoordinator); err != nil {
		t.Fatal(err)
	}
	run = start(2600)
	// Turn 2: 200 output tokens in ~4s => ~50 tok/s, 100% cache hit.
	if err := sup.recordCloudTaskTelemetry(run, 4*time.Second, &core.TaskUsage{
		InputTokens:  1000,
		CachedTokens: 1000,
		OutputTokens: 200,
	}); err != nil {
		t.Fatal(err)
	}

	tel2, err := store.TaskTelemetry(taskID)
	if err != nil {
		t.Fatalf("TaskTelemetry after turn 2: %v", err)
	}
	if len(tel2.Steps) != 2 || tel2.Steps[1].Step != 2 {
		t.Fatalf("expected 2 cumulative steps, got %+v", tel2.Steps)
	}
	if tel2.ContextUsed != 2600 || tel2.ContextCapacity != 200000 {
		t.Fatalf("wrong context after continuation: %+v", tel2)
	}
	if tel2.PromptTokens != 2000 || tel2.CachedTokens != 1500 || tel2.OutputTokens != 600 {
		t.Fatalf("unexpected cumulative tokens: prompt=%d cached=%d out=%d", tel2.PromptTokens, tel2.CachedTokens, tel2.OutputTokens)
	}
	if tel2.CacheHitPercent != 75.0 {
		t.Fatalf("expected 75.0%% cumulative cache hit, got %.1f%%", tel2.CacheHitPercent)
	}
	if tel2.AvgTokensPerSec < 60 || tel2.AvgTokensPerSec > 90 {
		t.Fatalf("expected avg ~75 tok/s, got %.1f", tel2.AvgTokensPerSec)
	}
}
