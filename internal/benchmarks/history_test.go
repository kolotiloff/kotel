package benchmarks

import (
	"context"
	"fmt"
	"testing"
)

// BenchmarkHistory measures one window refresh with 50 runs of two participants and nine suites.
func BenchmarkHistory(b *testing.B) {
	s, err := OpenStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	parts := []Participant{{ID: "a"}, {ID: "b"}}
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	for i := 0; i < 50; i++ {
		r, err := s.CreateRun(Run{Participants: parts, Benchmarks: ids, Status: "completed"})
		if err != nil {
			b.Fatal(err)
		}
		for _, p := range parts {
			for _, id := range ids {
				if err := s.UpsertTrial(Trial{ID: fmt.Sprintf("%d-%s-%s", i, p.ID, id), RunID: r.ID, ParticipantID: p.ID, BenchmarkID: id, Status: "passed", Score: 100, Passed: true, DurationMs: 1000, OutputTokens: 25}); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if rows, err := s.ListRuns(50, false); err != nil || len(rows) != 50 {
			b.Fatal(err, len(rows))
		}
	}
}

func TestPartialHistoryDistinguishesZeroErrorAndMissing(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.CreateRun(Run{Status: "completed", Participants: []Participant{{ID: "a"}, {ID: "b"}}, Benchmarks: []string{"x", "y"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range []Trial{
		{ID: "1", RunID: r.ID, ParticipantID: "a", BenchmarkID: "x", Status: "failed", DurationMs: 100},
		{ID: "2", RunID: r.ID, ParticipantID: "a", BenchmarkID: "y", Status: "passed", Score: 100, DurationMs: 100},
		{ID: "3", RunID: r.ID, ParticipantID: "b", BenchmarkID: "y", Status: "error", ErrorText: "executable file not found in $PATH"},
	} {
		if err := s.UpsertTrial(tr); err != nil {
			t.Fatal(err)
		}
	}
	for _, full := range []bool{false, true} {
		rs, err := s.ListRuns(50, full)
		if err != nil || len(rs) != 1 {
			t.Fatal(rs, err)
		}
		got := rs[0]
		if v, ok := got.Scores["x"]["a"]; !ok || v != 0 || got.Status != "partial" || got.Errors["y"]["b"] == "" || len(got.Perf) != 1 || len(got.Scores["y"]) != 1 || len(got.Scores["x"]) != 1 {
			t.Fatalf("%+v", got)
		}
	}
}

func TestPromptRateEvidenceByRun(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const rate = 75375.0
	for _, tc := range []struct {
		id      string
		version int
		want    float64
	}{{"legacy", 1, 0}, {"measured", 2, rate}} {
		run, err := s.CreateRun(Run{ID: tc.id, GraderVersion: tc.version, Status: "completed",
			Participants: []Participant{{ID: "a"}}, Benchmarks: []string{"x"}})
		if err != nil {
			t.Fatal(err)
		}
		tr := Trial{ID: run.ID, RunID: run.ID, ParticipantID: "a", BenchmarkID: "x", Status: "passed",
			Score: 100, Passed: true, PromptTokS: rate, GenTokS: 42, TTFTMs: 400, InputTokens: 30150}
		if err := s.UpsertTrial(tr); err != nil {
			t.Fatal(err)
		}
		got, ok, err := s.GetRun(run.ID)
		if err != nil || !ok || len(got.Trials) != 1 || got.Trials[0].PromptTokS != tc.want || got.Trials[0].InputTokens != tr.InputTokens {
			t.Fatalf("trial %s: %+v, %v", run.ID, got.Trials, err)
		}
		var raw float64
		if err := s.db.QueryRow("SELECT prompt_tok_s FROM benchmark_trials WHERE run_id = ?", run.ID).Scan(&raw); err != nil || raw != rate {
			t.Fatalf("stored rate changed: %v, %v", raw, err)
		}
	}
	page, err := s.SharedResults("")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListRuns(10, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, runs := range [][]Run{list, page.Runs} {
		if len(runs) != 2 {
			t.Fatalf("got %d runs", len(runs))
		}
		for _, r := range runs {
			id := r.Participants[0].ID
			p := r.Perf[id]
			want := rate
			if r.ID == "legacy" {
				want = 0
			}
			if p.PromptTokS != want || p.GenTokS != 42 || p.TTFTMs != 400 || r.Scores["x"][id] != 100 {
				t.Fatalf("%s: %+v", r.ID, p)
			}
		}
	}
}

func TestRunnerRejectsIncompleteSelectionsAndCloses(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	runner := NewRunner(s, t.TempDir(), func(ctx context.Context, _ TrialInput) TrialOutput { <-ctx.Done(); return TrialOutput{Err: ctx.Err()} })
	p := Participant{ID: "a"}
	for _, req := range []StartRunRequest{
		{Participants: []Participant{p, p}, BenchmarkIDs: []string{"ifbench"}},
		{Participants: []Participant{p}, BenchmarkIDs: []string{"ifbench", "ifbench"}},
		{Participants: []Participant{p}, BenchmarkIDs: []string{"ifbench", "missing"}},
	} {
		if _, err := runner.Start(req); err == nil {
			t.Fatal("invalid selection accepted")
		}
	}
	req := StartRunRequest{Participants: []Participant{p}, BenchmarkIDs: []string{"ifbench"}}
	r, err := runner.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	runner.Close()
	if row, ok, e := s.GetRun(r.ID); e != nil || !ok || row.Status != "cancelled" {
		t.Fatal(row, e)
	}
	if _, err := runner.Start(req); err == nil {
		t.Fatal("restart on closed runner")
	}
}

func TestRepeatedTrialDoesNotStandInForMissingModel(t *testing.T) {
	r := Run{Participants: []Participant{{ID: "a"}, {ID: "b"}}, Benchmarks: []string{"x"}, Status: "completed"}
	tr := Trial{ParticipantID: "a", BenchmarkID: "x", Status: "passed", Score: 100}
	aggregateRunMetrics(&r, []Trial{tr, tr})
	if r.Status != "partial" {
		t.Fatalf("missing model incorrectly ranked: %+v", r)
	}
}
