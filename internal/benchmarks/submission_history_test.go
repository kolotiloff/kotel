package benchmarks

import (
	"context"
	"reflect"
	"testing"
)

func TestBFCLHistoryAfterReopen(t *testing.T) {
	// Use the first bundled case, multiple_13. One participant encounters both
	// a trial timeout and a provider failure with the same reported duration.
	const calls = `[{"corporate_finance.revenue_forecast":{"company":"XYZ","product":"A","sales_units_increase_percentage":10}}]`
	const correct = `{"answer":` + calls + `}`
	type fixture struct {
		file, reply, status, note, response string
		err                                 error
	}
	checks := map[string]fixture{
		"correct":   {file: correct, status: "passed", note: "1/1 checks", response: calls},
		"wrong":     {file: `{"answer":[]}`, status: "failed", note: "0/1 calls", response: "[]"},
		"broken":    {file: `{"answer":[`, status: "failed", note: "incomplete result json"},
		"duplicate": {file: `{"answer":[],"answer":` + calls + `}`, status: "failed", note: "invalid answer.json"},
		"missing":   {reply: correct, status: "failed", note: "chat reply without result file"},
		"late":      {file: correct, status: "failed", note: "timeout with result file", err: ErrTrialTimeLimit},
		"mixed":     {status: "failed", note: "timeout during model stream without result file", err: ErrTrialTimeLimit},
	}
	expected := func(id string, attempt int) fixture {
		if id == "mixed" && attempt == 2 {
			return fixture{status: "error", err: context.DeadlineExceeded}
		}
		return checks[id]
	}
	root := t.TempDir()
	store, err := OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	var participants []Participant
	for id := range checks {
		participants = append(participants, Participant{Computer: "fixture", ID: id, Label: id})
	}
	attempts := map[string]int{}
	runner := NewRunner(store, t.TempDir(), func(_ context.Context, in TrialInput) TrialOutput {
		id := in.Participant.ID
		attempts[id]++
		c := expected(id, attempts[id])
		if c.file != "" {
			if err := writeFiles(in.Workspace, map[string]string{"answer.json": c.file}); err != nil {
				return TrialOutput{Err: err}
			}
		}
		return TrialOutput{
			Reply: c.reply, Err: c.err, StreamTimedOut: id == "mixed" && c.err == ErrTrialTimeLimit,
			Steps: attempts[id], DurationMs: 240001, InputTokens: 120, CachedInputTokens: 50, OutputTokens: 19,
		}
	})
	run, err := runner.Start(StartRunRequest{Participants: participants, TaskLimit: 1, Repeats: 2, BenchmarkIDs: []string{"bfcl"}})
	if err != nil {
		t.Fatal(err)
	}
	runner.Wait()
	before, ok, err := store.ReportPage(run.ID, 0)
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	// Earlier versions stored only the last answer of an ambiguous file.
	if _, err := store.db.Exec("UPDATE benchmark_trials SET response=? WHERE run_id=? AND participant_id='duplicate'", calls, run.ID); err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	page, ok, err := store.ReportPage(run.ID, 0)
	if err != nil || !ok || !reflect.DeepEqual(before, page) {
		t.Fatal("history changed after reopen", err)
	}
	if page.Status != "partial" || len(page.Trials) != 2*len(checks) || page.SuiteTimings["bfcl"].Trials != len(page.Trials) {
		t.Fatal("missing trials or unexpected status")
	}
	for _, tr := range page.Trials {
		c := expected(tr.ParticipantID, tr.Attempt)
		if tr.CaseID != "multiple_13" || tr.Status != c.status || tr.VerifierNote != c.note || tr.Response != c.response || tr.Passed != (c.status == "passed") {
			t.Errorf("%s attempt %d: status %s, note %q, response %q", tr.ParticipantID, tr.Attempt, tr.Status, tr.VerifierNote, tr.Response)
		}
		if tr.Steps != tr.Attempt || tr.DurationMs != 240001 || tr.InputTokens != 120 || tr.CachedInputTokens != 50 || tr.OutputTokens != 19 {
			t.Errorf("worker counters changed for %s", tr.ParticipantID)
		}
	}
	for id := range checks {
		score, ranked := page.Scores["bfcl"][id]
		want := 0.0
		if id == "correct" {
			want = 100
		}
		if ranked != (id != "mixed") || score != want {
			t.Errorf("score for %s = %v, ranked %t", id, score, ranked)
		}
	}
	partial := page.Outcomes["bfcl"]["mixed"]
	if partial.Scored != 1 || partial.Timeouts != 1 || partial.Errors != 1 || page.Timeouts["bfcl"]["mixed"] != 240 || page.Perf["mixed"].TrialsCount != 1 {
		t.Fatalf("provider deadline counted as a scored timeout: %+v", partial)
	}
	for _, full := range []bool{false, true} {
		rows, err := store.ListRuns(1, full)
		if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0].TrialSummary(), page.TrialSummary()) {
			t.Fatalf("history summary mismatch, full=%t, err=%v", full, err)
		}
	}
	shared, err := store.SharedResults("")
	if err != nil || len(shared.Runs) != 1 {
		t.Fatal("shared history", err)
	}
	summary := shared.Runs[0]
	for _, p := range summary.Participants {
		if p.Label == "mixed" {
			if summary.Timeouts["bfcl"][p.ID] != 240 || summary.Outcomes["bfcl"][p.ID] != partial {
				t.Error("shared history lost the mixed participant timeout")
			}
			return
		}
	}
	t.Fatal("shared history lost the mixed participant")
}
