package benchmarks

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDatasetSnapshotDigests(t *testing.T) {
	manifest, err := os.ReadFile("datasets/SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	// Git may check out the text manifest with CRLF. Hash the raw JSONL bytes.
	list := strings.ReplaceAll(string(manifest), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(list, "\n"), "\n")
	files, err := datasets.ReadDir("datasets")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".jsonl.gz") {
			continue
		}
		data, err := datasets.ReadFile("datasets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		if _, err := io.Copy(h, z); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%x  %s", h.Sum(nil), strings.TrimSuffix(name, ".gz")))
	}
	if len(got) != len(publicSets) || !reflect.DeepEqual(got, lines) {
		t.Fatalf("check dataset revisions and uncompressed JSONL against SHA256SUMS: %v", got)
	}
}

func TestPublicCasePlan(t *testing.T) {
	ids := []string{"crux", "bfcl", "bbh", "arc2"}
	for limit, expected := range map[int]int{0: 80, 20: 80, 100: 400, 250: 870, 500: 1620, 777: 2451, -1: 8431} {
		counts := taskCounts(ids, limit)
		jobs := expandSuites(publicSets, counts)
		if len(jobs) != expected || !reflect.DeepEqual(counts, taskCounts([]string{"bbh", "bfcl", "arc2", "crux"}, limit)) {
			t.Fatal(limit, len(jobs), counts)
		}
		if limit == 500 && counts["arc2"] != 120 {
			t.Fatal(counts)
		}
		if limit == 100 && counts["crux"] != 100 {
			t.Fatal(counts)
		}
	}
	if n := taskCounts([]string{"arc2"}, 500)["arc2"]; n != 120 {
		t.Fatal(n)
	}
}

func TestEveryReferenceGradesAndEveryCaseHasAnID(t *testing.T) {
	for _, set := range publicSets {
		ids := map[string]bool{}
		for _, row := range set.rows() {
			if row.ID == "" || ids[row.ID] {
				t.Fatal(set.id, row.ID)
			}
			ids[row.ID] = true
			answer := row.Answer
			switch set.id {
			case "ifeval":
				if len(row.Checks) == 0 || row.Input == "" {
					t.Fatal(row.ID)
				}
				for _, c := range row.Checks {
					c.matches("sample")
				}
				continue
			case "bfcl":
				var refs []callOptions
				if err := json.Unmarshal(answer, &refs); err != nil {
					t.Fatal(err)
				}
				var calls []proposedCall
				for _, r := range refs {
					for name, args := range r {
						values := map[string]any{}
						for arg, options := range args {
							if len(options) == 0 {
								t.Fatal(row.ID, arg)
							}
							if options[0] != "" {
								values[arg] = options[0]
							}
						}
						calls = append(calls, proposedCall{name: values})
					}
				}
				answer, _ = json.Marshal(calls)
			case "arc2":
				var outputs []json.RawMessage
				if err := json.Unmarshal(answer, &outputs); err != nil {
					t.Fatal(err)
				}
				var guesses [][]json.RawMessage
				for _, grid := range outputs {
					guesses = append(guesses, []json.RawMessage{grid})
				}
				answer, _ = json.Marshal(guesses)
			}
			data := []byte(fmt.Sprintf(`{"answer":%s}`, answer))
			if score, passed, _, _ := row.grade(set.id, data); !passed || score != 100 {
				t.Fatalf("reference rejected for %s %s", set.id, row.ID)
			}
		}
	}
}

func TestRepeatCoverageAndIsolation(t *testing.T) {
	root := t.TempDir()
	db, err := OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seen := map[string]int{}
	runner := NewRunner(db, root, func(_ context.Context, in TrialInput) TrialOutput {
		seen[in.SuiteName]++
		if seen[in.SuiteName] == 2 && in.BenchmarkID == "crux" {
			return TrialOutput{Err: ErrTrialTimeLimit}
		}
		answer := map[string]string{"crux": "g", "bbh": "(D)"}[in.BenchmarkID]
		return TrialOutput{Err: writeFiles(in.Workspace, map[string]string{"answer.json": fmt.Sprintf(`{"answer":%q}`, answer)})}
	})
	req := StartRunRequest{Participants: []Participant{{ID: "p"}}, BenchmarkIDs: []string{"crux", "bbh"}, TaskLimit: 1, Repeats: 2, SaveProfile: true}
	for _, bad := range []StartRunRequest{
		{Participants: req.Participants, BenchmarkIDs: []string{"swe-pro"}},
		{Participants: req.Participants, BenchmarkIDs: req.BenchmarkIDs, TaskLimit: MaximumTaskLimit() + 1},
		{Participants: req.Participants, BenchmarkIDs: req.BenchmarkIDs, Repeats: 6},
	} {
		if _, e := runner.Start(bad); e == nil {
			t.Fatal("invalid launch", bad)
		}
	}
	r, err := runner.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	runner.Wait()
	profiles, e := db.ListProfiles()
	if e != nil || len(profiles) != 1 || profiles[0].TaskLimit != 1 || profiles[0].Repeats != 2 {
		t.Fatal(profiles, e)
	}
	report, found, e := db.GetRun(r.ID)
	if e != nil || !found || len(report.Trials) != 4 || len(seen) != 2 {
		t.Fatal(report, e)
	}
	for _, tr := range report.Trials {
		if tr.CaseID == "" || tr.TaskID != "" {
			t.Fatal(tr)
		}
	}
	if report.Scores["crux"]["p"] != 50 || report.Outcomes["crux"]["p"].Timeouts != 1 || report.Outcomes["crux"]["p"].Stable != 0 || report.Outcomes["crux"]["p"].AnyPass != 1 || report.Outcomes["bbh"]["p"].Stable != 1 {
		t.Fatal(report)
	}
	list, e := db.ListRuns(1, false)
	if e != nil || len(list) != 1 || !reflect.DeepEqual(list[0].Outcomes, report.Outcomes) || len(list[0].Trials) > 0 {
		t.Fatal(list, e)
	}
	if err := db.DeleteRun(r.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if e := db.db.QueryRow("SELECT COUNT(*) FROM benchmark_trials").Scan(&left); e != nil || left != 0 {
		t.Fatal(left, e)
	}
}

func TestHistoryPagedMetricsAndPrivacy(t *testing.T) {
	db, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	start := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	r, err := db.CreateRun(Run{CreatedAt: start.Format(time.RFC3339), Benchmarks: []string{"crux"}, TaskLimit: 101, Participants: []Participant{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range publicSets[0].rows()[:101] {
		tr := Trial{RunID: r.ID, ParticipantID: "a", BenchmarkID: "crux", CaseID: row.ID, Status: "passed", Score: 100, Passed: true, Response: "sample answer"}
		at := start.Add(time.Duration(i)*time.Second + time.Millisecond)
		tr.StartedAt = at.Format(time.RFC3339Nano)
		tr.FinishedAt = at.Add(250 * time.Millisecond).Format(time.RFC3339Nano)
		if i == 100 {
			tr.Status = "failed"
			tr.Passed = false
			tr.Score = 50
		}
		if err = db.UpsertTrial(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.UpdateRunStatus(r.ID, "completed", start.Add(101*time.Second).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for offset := 0; ; {
		page, ok, err := db.ReportPage(r.ID, offset)
		o := page.Outcomes["crux"]["a"]
		if err != nil || !ok || page.Status != "completed" || len(page.Trials) != min(50, 101-offset) || o.Solved != 100 || o.MeanPoints != 99.5 || page.Scores["crux"]["a"] != 10000.0/101 {
			t.Fatal(err, ok, offset, len(page.Trials), o)
		}
		if page.ElapsedMs != 101000 || page.SuiteTimings["crux"].ElapsedMs != 25250 || o.ElapsedMs != 25250 {
			t.Fatal(offset, page.ElapsedMs, page.SuiteTimings, o)
		}
		for _, tr := range page.Trials {
			if tr.ElapsedMs != 250 {
				t.Fatal(tr.ElapsedMs)
			}
			if got[tr.CaseID] || tr.Question == "" || tr.Response != "sample answer" {
				t.Fatal(tr.CaseID)
			}
			got[tr.CaseID] = true
		}
		if page.NextOffset == 0 {
			break
		}
		offset = page.NextOffset
	}
	if len(got) != 101 {
		t.Fatal(len(got))
	}
	shared, e := db.SharedResults("")
	if e != nil || len(shared.Runs) != 1 || shared.Runs[0].Trials != nil || shared.Runs[0].Counts["crux"] != 101 || shared.Runs[0].ElapsedMs != 101000 || shared.Runs[0].SuiteTimings["crux"].ElapsedMs != 25250 {
		t.Fatal(shared, e)
	}
}

func TestSubmittedAnswerPreview(t *testing.T) {
	s := publicExercise(publicSets[0], publicSets[0].rows()[0])
	for data, want := range map[string]string{`{"answer":"a\nb"}`: "a\nb", `{"answer":[1,2]}`: "[1,2]", `{"other":"private"}`: "", `{"answer":1,"log":"private"}`: "", `{"answer":"` + strings.Repeat("猫", 4100) + `"}`: strings.Repeat("猫", 4095) + "…"} {
		dir := t.TempDir()
		if err := writeFiles(dir, map[string]string{"answer.json": data}); err != nil {
			t.Fatal(err)
		}
		if _, _, _, got := s.verify(dir, ""); got != want {
			t.Fatal(len(got))
		}
	}
}

func TestBFCLSubmissionInstructions(t *testing.T) {
	set, ok := dataset("bfcl")
	if !ok {
		t.Fatal("missing BFCL")
	}
	row := set.rows()[0]
	dir := t.TempDir()
	job := publicExercise(set, row)
	prompt, err := job.prepare(dir)
	if err != nil || !strings.Contains(prompt, "Do not execute any of those functions.") ||
		!strings.Contains(prompt, string(row.Functions)+"\nRequest:\n"+row.Input+"\n\nEnd of simulation data.") ||
		!strings.Contains(prompt, "create answer.json in the current directory") {
		t.Fatal("function simulation and submission must be separate", err)
	}
	var req StartRunRequest
	if err := configure(&req, []sampleSet{set}); err != nil || req.Versions["bfcl"] != publicRevisions["bfcl"]+"+prompt2" {
		t.Fatal("missing BFCL prompt revision", err)
	}
	req.Versions["bfcl"] = publicRevisions["bfcl"]
	if err := configure(&req, []sampleSet{set}); err == nil {
		t.Fatal("silently changed the exercise when repeating a historical run")
	}
}

func TestBFCLCallDiagnostics(t *testing.T) {
	row := sample{Answer: json.RawMessage(`[{"find":{"id":[1,2]}},{"open":{"id":[3]}}]`)}
	for _, tc := range []struct {
		answer string
		score  float64
		note   string
	}{
		{`[{"open":{"id":3}}, {"find":{"id":2}}]`, 100, "2/2 checks"},
		{`[{"find":{"id":"1"}},{"open":{"id":3}}]`, 50, "1/2 checks arguments"},
		{`[{"open":{"id":3}},{"find":{"id":9}}]`, 50, "1/2 checks arguments"},
		{`[{"open":{"id":3}},{"open":{"id":3}}]`, 50, "1/2 checks functions"},
		{`[{"wrong":{}},{"open":{"id":3}}]`, 50, "1/2 checks functions"},
		{`[{"open":{"id":3}},{}]`, 50, "1/2 checks structure"},
		{`[{"open":{"id":3}},{"find":null}]`, 50, "1/2 checks structure"},
		{`[{"find":{"id":1}},{"open":{"id":3}},{"extra":{}}]`, 0, "3/2 calls"},
		{`[{"find":{"id":1}}]`, 0, "1/2 calls"},
		{`[]`, 0, "0/2 calls"},
		{`null`, 0, "invalid answer.json"},
		{`[{}]`, 0, "invalid call list"},
		{`[{"open":null}]`, 0, "invalid call list"},
		{`{"open":{"id":3}}`, 0, "invalid call list"},
	} {
		score, pass, note, _ := row.grade("bfcl", []byte(`{"answer":`+tc.answer+`}`))
		if score != tc.score || pass != (tc.score == 100) || note != tc.note {
			t.Errorf("%s: got %v %v %q", tc.answer, score, pass, note)
		}
	}
}

func TestBFCLRejectedSubmissionShape(t *testing.T) {
	row := sample{Answer: json.RawMessage(`[{"run":{}}]`)}
	for raw, want := range map[string]string{
		`{"answer":[`:                         "incomplete result json",
		`{"answer":[]}{}`:                     "trailing result data",
		`{"answer":[]} unexpected`:            "trailing result data",
		" \t\n":                               "empty result json",
		"  ```json\n{}\n```":                  "fenced result json",
		`{"answer":[1,]}`:                     "malformed result json at byte 14",
		`{"answer":"я",}`:                     "malformed result json at byte 16",
		`[{"run":{}}]`:                        "invalid answer wrapper",
		`{"calls":[{"run":{}}]}`:              "invalid answer wrapper",
		`{"answer":[{"run":{}}],"other":1}`:   "invalid answer wrapper",
		`{"answer":[],"answer":[{"run":{}}]}`: "invalid answer.json",
		`{"answer":[{"run":{"x":1,"x":2}}]}`:  "invalid answer.json",
	} {
		if score, passed, note, response := row.grade("bfcl", []byte(raw)); score != 0 || passed || note != want || response != "" {
			t.Errorf("%s: %g %v %q", raw, score, passed, note)
		}
	}
}
