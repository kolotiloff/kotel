package benchmarks

import (
	"context"
	"os"
	"path/filepath"

	"testing"
)

func TestVersionOneMigrationAndUnscoredFailure(t *testing.T) {
	d := t.TempDir()
	db, err := OpenStore(d)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.CreateRun(Run{ID: "old", Status: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.db.Exec("ALTER TABLE benchmark_runs DROP COLUMN grader_version"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = OpenStore(d)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	old, ok, err := db.GetRun("old")
	if err != nil || !ok || old.GraderVersion != 1 {
		t.Fatal(old, err)
	}
	r := NewRunner(db, t.TempDir(), func(_ context.Context, in TrialInput) TrialOutput {
		return TrialOutput{Err: context.DeadlineExceeded}
	})
	_, err = r.Start(StartRunRequest{Participants: []Participant{{ID: "pc"}}, TaskLimit: 1, BenchmarkIDs: []string{"crux"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	runs, err := db.ListRuns(50, false)
	if err != nil || len(runs) != 2 {
		t.Fatal(err)
	}
	if runs[0].GraderVersion != GraderVersion || runs[1].GraderVersion != 1 || runs[0].Status != "failed" || len(runs[0].Scores) != 0 || len(runs[0].Errors) != 1 {
		t.Fatal(runs)
	}
}

func TestGradingRejectsMissingUnsafeAndAmbiguousArtifacts(t *testing.T) {
	d := t.TempDir()
	s := publicExercise(publicSets[0], publicSets[0].rows()[0])
	for _, val := range []string{`{"answer":null}`, `{"answer":"g","Answer":"g"}`, `{"answer":"a","answer":"g"}`, `{"answer":"g"}{}`, `{"answer":"g"} // comment`, `{"answer":"G"}`, `{"answer":"g","x":1}`, `panic("unexpected")`} {
		if err := writeFiles(d, map[string]string{"answer.json": val}); err != nil {
			t.Fatal(err)
		}
		if _, ok, _, _ := s.verify(d, `{"answer":"g"}`); ok {
			t.Fatal(val)
		}
	}
	if err := os.Symlink(filepath.Join(d, "answer.json"), filepath.Join(d, "link.json")); err == nil {
		if _, e := artifact(d, "link.json"); e == nil {
			t.Fatal("symlink accepted")
		}
	}
}

func TestArtifactDiagnostics(t *testing.T) {
	d := t.TempDir()
	s := publicExercise(publicSets[0], publicSets[0].rows()[0])
	check := func(want string) {
		t.Helper()
		if _, pass, note, _ := s.verify(d, ""); pass || note != want {
			t.Fatalf("pass=%t, note=%q, want %q", pass, note, want)
		}
	}
	check("required result file missing")
	if score, pass, note, _ := s.verify(d, `{"answer":"g"}`); score != 0 || pass || note != "chat reply without result file" {
		t.Fatalf("chat must not count as a submission: %v %v %q", score, pass, note)
	}
	path := filepath.Join(d, "answer.json")
	for _, tc := range []struct {
		data []byte
		note string
	}{
		{[]byte{0xff}, "result file not UTF-8"},
		{make([]byte, (256<<10)+1), "result file too large"},
	} {
		if err := os.WriteFile(path, tc.data, 0600); err != nil {
			t.Fatal(err)
		}
		check(tc.note)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	check("result file not regular")
	if note := artifactNote(&os.PathError{Op: "read", Path: path, Err: os.ErrPermission}); note != "result file unreadable" {
		t.Fatal(note)
	}
}

func TestBFCLTimeoutObservesFileWithoutGrading(t *testing.T) {
	set, ok := dataset("bfcl")
	if !ok {
		t.Fatal("missing dataset")
	}
	spec := publicExercise(set, set.rows()[0])
	for _, tc := range []struct{ kind, note string }{
		{"missing", "timeout without result file"},
		{"stream", "timeout during model stream without result file"},
		{"present", "timeout with result file"},
		{"directory", "result file not regular"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			runner := NewRunner(nil, t.TempDir(), func(_ context.Context, in TrialInput) TrialOutput {
				path := filepath.Join(in.Workspace, "answer.json")
				var err error
				switch tc.kind {
				case "present":
					err = os.WriteFile(path, []byte(`{"answer":"private"}`), 0600)
				case "directory":
					err = os.Mkdir(path, 0700)
				}
				if err != nil {
					t.Fatal(err)
				}
				return TrialOutput{Err: ErrTrialTimeLimit, StreamTimedOut: tc.kind != "missing", DurationMs: 240001, Steps: 2, Reply: "private"}
			})
			got := runner.runOneTrial(context.Background(), "run", Participant{ID: "p"}, spec, 1)
			if got.Status != "failed" || got.VerifierNote != tc.note || got.ErrorText != ErrTrialTimeLimit.Error() || got.Response != "" || got.Score != 0 || got.Passed || got.Steps != 2 || got.DurationMs != 240001 {
				t.Fatalf("%+v", got)
			}
		})
	}
}
