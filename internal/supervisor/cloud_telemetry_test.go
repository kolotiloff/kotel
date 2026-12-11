package supervisor

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

func TestRecordCloudTaskTelemetry(t *testing.T) {
	store, err := core.Open(filepath.Join(t.TempDir(), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	sup := &Supervisor{store: store}
	taskID := "task-cloud-tel-1"

	// Turn 1: 400 output tokens in ~4s => ~100 tok/s, 50% cache hit.
	sup.recordCloudTaskTelemetry(taskID, time.Now().Add(-4*time.Second), &core.TaskUsage{
		InputTokens:  1000,
		CachedTokens: 500,
		OutputTokens: 400,
	}, 1400, 200000)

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

	// Turn 2: 200 output tokens in ~4s => ~50 tok/s, 100% cache hit.
	sup.recordCloudTaskTelemetry(taskID, time.Now().Add(-4*time.Second), &core.TaskUsage{
		InputTokens:  1000,
		CachedTokens: 1000,
		OutputTokens: 200,
	}, 2600, 200000)

	tel2, err := store.TaskTelemetry(taskID)
	if err != nil {
		t.Fatalf("TaskTelemetry after turn 2: %v", err)
	}
	if len(tel2.Steps) != 2 || tel2.Steps[1].Step != 2 {
		t.Fatalf("expected 2 cumulative steps, got %+v", tel2.Steps)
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
