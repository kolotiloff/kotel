package benchmarks

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBenchmarkElapsed(t *testing.T) {
	r := Run{CreatedAt: "2026-12-13T23:59:59.800Z", FinishedAt: "2026-12-14T00:00:10.100Z", Status: "partial", GraderVersion: 4, Repeats: 2}
	trials := []Trial{
		{BenchmarkID: "crux", ParticipantID: "a", Attempt: 2, Status: "error", StartedAt: "2026-12-14T00:00:09.250Z", FinishedAt: "2026-12-14T00:00:10.000Z"},
		{BenchmarkID: "crux", ParticipantID: "b", Attempt: 1, Status: "failed", StartedAt: "2026-12-14T00:00:01.000Z", FinishedAt: "2026-12-14T00:00:04.000Z"},
		{BenchmarkID: "crux", ParticipantID: "a", Attempt: 1, Status: "passed", StartedAt: "2026-12-14T00:00:00.000Z", FinishedAt: "2026-12-14T00:00:02.000Z", DurationMs: 1500},
		{BenchmarkID: "bbh", ParticipantID: "a", Attempt: 1, Status: "cancelled", StartedAt: "2026-12-14T00:00:06Z", FinishedAt: "2026-12-14T00:00:06Z", DurationMs: 427},
	}
	aggregateRunMetrics(&r, trials)
	if r.ElapsedMs != 10300 || r.SuiteTimings["crux"].ElapsedMs != 4750 || r.SuiteTimings["bbh"].ElapsedMs != 427 || r.Outcomes["crux"]["a"].ElapsedMs != 2750 || trials[2].ElapsedMs != 2000 || trials[2].DurationMs != 1500 {
		t.Fatal(r, trials)
	}
	for _, status := range []string{"running", "interrupted"} {
		r.Status = status
		r.aggregateTiming([]Trial{{BenchmarkID: "bbh"}})
		if r.ElapsedMs != 0 || r.SuiteTimings["bbh"].ElapsedMs != 0 {
			t.Fatal(r)
		}
	}
}

func TestTrialIncludesPreparationFailure(t *testing.T) {
	r := NewRunner(nil, t.TempDir(), nil)
	var preparation time.Duration
	trial := r.runOneTrial(context.Background(), "run", Participant{}, suiteSpec{prepare: func(string) (string, error) {
		// An immediate error can start and finish in the same Windows clock
		// tick. Measure a real preparation interval on the timestamp clock.
		start := time.Now().UTC()
		time.Sleep(20 * time.Millisecond)
		preparation = time.Now().UTC().Sub(start)
		return "", errors.New("prepare")
	}}, 1)
	trial.measure()
	if trial.Status != "error" || trial.ErrorText != "prepare" || trial.ElapsedMs < max(1, preparation.Milliseconds()) || trial.DurationMs != 0 {
		t.Fatal(trial)
	}
}

func TestParallelTrialTimers(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	runner := NewRunner(store, t.TempDir(), func(ctx context.Context, in TrialInput) TrialOutput {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return TrialOutput{Err: errors.New("fixture")}
	})
	run, err := runner.Start(StartRunRequest{Participants: []Participant{{ID: "a", Label: "Qwen 3", Computer: "local"}, {ID: "b", Label: "Qwen 3", Computer: "peer"}}, TaskLimit: 1, BenchmarkIDs: []string{"crux"}})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Wait()
	defer runner.Cancel()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("parallel tasks did not start")
		}
	}
	snapshot := runner.Active()
	if len(snapshot.CurrentTrials) != 2 || snapshot.CurrentTrials[0].Computer == snapshot.CurrentTrials[1].Computer || snapshot.CurrentSuite == "" {
		t.Fatal(snapshot)
	}
	for _, trial := range snapshot.CurrentTrials {
		if _, err := time.Parse(time.RFC3339Nano, trial.StartedAt); err != nil {
			t.Fatal(err)
		}
	}
	snapshot.CurrentTrials[0].Label = "modified"
	if runner.Active().CurrentTrials[0].Label == "modified" {
		t.Fatal("active state escaped")
	}
	close(release)
	runner.Wait()
	report, ok, err := store.GetRun(run.ID)
	timing := report.SuiteTimings["crux"]
	if !ok || err != nil || runner.Active() != nil || timing.Trials != 2 || timing.Estimated || timing.ElapsedMs < 1 || report.ElapsedMs < timing.ElapsedMs {
		t.Fatal(err, report)
	}
}
