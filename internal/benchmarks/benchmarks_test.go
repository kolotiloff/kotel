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
		case "ifbench":
			_ = os.WriteFile(filepath.Join(in.Workspace, "brief.md"), []byte("# Release Brief\n- Item one\n- Item two\n- Item three\nSTATUS: READY\n"), 0o644)
			return TrialOutput{DurationMs: 1200, TTFTMs: 200, InputTokens: 500, OutputTokens: 120, Steps: 2}
		case "arc-agi-2":
			if in.Participant.Local {
				_ = os.WriteFile(filepath.Join(in.Workspace, "grid.json"), []byte(`{"output":[[5,4,0],[0,3,1],[9,0,2]]}`), 0o644)
				return TrialOutput{DurationMs: 800, TTFTMs: 150, GenTokS: 110.5, PromptTokS: 1800, InputTokens: 600, OutputTokens: 80, Steps: 1}
			}
			// Simulate wrong answer for cloud to test score difference
			_ = os.WriteFile(filepath.Join(in.Workspace, "grid.json"), []byte(`{"output":[[1,1,1],[1,1,1],[1,1,1]]}`), 0o644)
			return TrialOutput{DurationMs: 2000, TTFTMs: 400, InputTokens: 700, OutputTokens: 160, Steps: 1}
		}
		return TrialOutput{}
	}

	runner := NewRunner(store, filepath.Join(dir, "work"), exec)
	run, err := runner.Start(StartRunRequest{
		ProfileName:  "Quick test",
		SaveProfile:  true,
		Participants: participants,
		BenchmarkIDs: []string{"ifbench", "arc-agi-2"},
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
	if got.Scores["ifbench"]["pc1-local-qwen"] != 100 || got.Scores["ifbench"]["mac-codex"] != 100 {
		t.Fatalf("unexpected ifbench scores: %+v", got.Scores["ifbench"])
	}
	if got.Scores["arc-agi-2"]["pc1-local-qwen"] != 100 || got.Scores["arc-agi-2"]["mac-codex"] != 0 {
		t.Fatalf("unexpected arc-agi-2 scores: %+v", got.Scores["arc-agi-2"])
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
	if len(Catalog()) != 16 {
		t.Fatalf("expected 16 built-in benchmarks, got %d", len(Catalog()))
	}
	for _, s := range suiteSpecs {
		d := t.TempDir()
		prompt, err := s.prepare(d)
		if err != nil {
			t.Fatalf("suite %s prepare failed: %v", s.def.ID, err)
		}
		if prompt == "" {
			t.Fatalf("suite %s returned empty prompt", s.def.ID)
		}
		score, passed, _ := s.verify(d, "")
		if passed || score >= 100 {
			t.Fatalf("suite %s should not pass on untouched workspace (score=%v passed=%v)", s.def.ID, score, passed)
		}
	}
}
