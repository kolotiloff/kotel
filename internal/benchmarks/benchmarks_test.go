package benchmarks

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreAndRunnerEndToEnd(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	if _, err := os.Stat(filepath.Join(dir, "benchmarks.sqlite")); err != nil {
		t.Fatalf("expected benchmarks.sqlite to exist: %v", err)
	}

	participants := []Participant{
		{ID: "pc1-local-qwen", Computer: "PC-1", Provider: "local", Model: "la-1[effort=high]", Engine: "qwen4_fast", Effort: "high", Label: "Qwen4 High", Sub: "PC-1, qwen4_fast", Local: true, Available: true, ContextCap: 65536},
		{ID: "mac-codex", Computer: "MacBook", Provider: "codex", Model: "gpt-5-codex", Effort: "high", Label: "Codex High", Sub: "MacBook, Облако", Local: false, Available: true, ContextCap: 200000},
	}

	exec := func(ctx context.Context, in TrialInput) TrialOutput {
		switch in.BenchmarkID {
		case "crux":
			_ = os.WriteFile(filepath.Join(in.Workspace, "answer.json"), []byte(`{"answer":"g"}`), 0o644)
			return TrialOutput{DurationMs: 1200, TTFTMs: 200, InputTokens: 500, OutputTokens: 120, Steps: 2}
		case "bbh":
			if in.Participant.Local {
				_ = os.WriteFile(filepath.Join(in.Workspace, "answer.json"), []byte(`{"answer":"(D)"}`), 0o644)
				return TrialOutput{DurationMs: 800, TTFTMs: 150, GenTokS: 110.5, PromptTokS: 1800, InputTokens: 600, OutputTokens: 80, Steps: 1}
			}
			// Simulate wrong answer for cloud to test score difference
			_ = os.WriteFile(filepath.Join(in.Workspace, "answer.json"), []byte(`{"answer":"(A)"}`), 0o644)
			return TrialOutput{DurationMs: 2000, TTFTMs: 400, InputTokens: 700, OutputTokens: 160, Steps: 1}
		}
		return TrialOutput{}
	}

	runner := NewRunner(store, filepath.Join(dir, "work"), exec)
	run, err := runner.Start(StartRunRequest{
		ProfileName:  "Quick test",
		SaveProfile:  true,
		Participants: participants,
		TaskLimit:    1, BenchmarkIDs: []string{"crux", "bbh"},
		KotelVersion: "v1.0.37",
	})
	if err != nil {
		t.Fatalf("runner.Start: %v", err)
	}
	runner.Wait()

	got, ok, err := store.GetRun(run.ID)
	if err != nil || !ok {
		t.Fatalf("GetRun: ok=%v err=%v", ok, err)
	}
	if got.Status != "completed" {
		t.Fatalf("expected completed status, got %q", got.Status)
	}
	if got.Scores["crux"]["pc1-local-qwen"] != 100 || got.Scores["crux"]["mac-codex"] != 100 {
		t.Fatalf("unexpected CRUXEval scores: %+v", got.Scores["crux"])
	}
	if got.Scores["bbh"]["pc1-local-qwen"] != 100 || got.Scores["bbh"]["mac-codex"] != 0 {
		t.Fatalf("unexpected BBH scores: %+v", got.Scores["bbh"])
	}
	if got.Perf["pc1-local-qwen"].CostPerTaskUSD != 0 {
		t.Fatalf("local cost must be 0, got %v", got.Perf["pc1-local-qwen"].CostPerTaskUSD)
	}
	if got.Perf["mac-codex"].GenTokS <= 0 || got.Perf["mac-codex"].CostPerTaskUSD <= 0 {
		t.Fatalf("expected effective tok/s and cost for cloud participant, got %+v", got.Perf["mac-codex"])
	}

	profiles, err := store.ListProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].Name != "Quick test" {
		t.Fatalf("expected saved profile, got %+v err=%v", profiles, err)
	}
}

func TestAllCatalogSuitesPrepareAndVerify(t *testing.T) {
	if len(Catalog()) != 12 {
		t.Fatalf("expected 12 public datasets, got %d", len(Catalog()))
	}
	for _, set := range publicSets {
		s := publicExercise(set, set.rows()[0])
		d := t.TempDir()
		prompt, err := s.prepare(d)
		if err != nil {
			t.Fatalf("suite %s prepare failed: %v", s.def.ID, err)
		}
		if prompt == "" {
			t.Fatalf("suite %s returned empty prompt", s.def.ID)
		}
		score, passed, _, _ := s.verify(d, "")
		if passed || score != 0 {
			t.Fatalf("suite %s should not pass on untouched workspace (score=%v passed=%v)", s.def.ID, score, passed)
		}
	}
}
