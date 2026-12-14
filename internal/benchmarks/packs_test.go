package benchmarks

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPackImportsRejectUnexpectedInputAndKeepOtherFiles(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"hle", "gpqa", "../unknown"} {
		if err := InstallPack(context.Background(), root, key, strings.NewReader("not a dataset"), nil); err == nil {
			t.Fatal("accepted unknown input", key)
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := InstallPack(cancelled, root, "hle", strings.NewReader(""), nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "benchmark-data")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("partial install %v: %v", entries, err)
	}
	for _, name := range []string{"hle-mc.json", packs[0].output, packs[1].output, "other.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := InstallPack(context.Background(), root, "hle", nil, nil); err == nil {
		t.Fatal("would overwrite existing pack")
	}
	if err := RemovePack(root, "hle"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{packs[1].output, "other.json"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != "keep" {
			t.Fatal(name, err)
		}
	}
	entries, err = os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}

func TestHLEJudgeStoredIndependentlyOfRunAndProfile(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	conf := Config{JudgeID: "model-one", JudgeLabel: "First", Steps: 50, Versions: map[string]string{"hle-text": "revision"}}
	if err = s.SetHLEJudge(conf.JudgeID, conf.JudgeLabel); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveProfile(Profile{Name: "test", Config: conf}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateRun(Run{Config: conf}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id, label, err := s.HLEJudge()
	if err != nil || id != conf.JudgeID || label != conf.JudgeLabel {
		t.Fatal(id, label, err)
	}
	if err = s.SetHLEJudge("", ""); err != nil {
		t.Fatal(err)
	}
	if id, label, err = s.HLEJudge(); err != nil || id != "" || label != "" {
		t.Fatal(id, label, err)
	}
	profiles, err := s.ListProfiles()
	if err != nil || len(profiles) != 1 || !reflect.DeepEqual(profiles[0].Config, conf) {
		t.Fatal(profiles, err)
	}
	runs, err := s.ListRuns(1, false)
	if err != nil || len(runs) != 1 || !reflect.DeepEqual(runs[0].Config, conf) {
		t.Fatal(runs, err)
	}
}

func TestHLEModeRequirements(t *testing.T) {
	text := sampleSet{id: "hle-text~2158~abc"}
	full := sampleSet{id: "hle-full~2500~abc"}
	choice := sampleSet{id: "hle-choice~591~abc"}
	judge := Participant{ID: "judge", Provider: "codex", Available: true}
	local := Participant{ID: "solver", Provider: "local", Local: true, Engine: "qwen4_fast", Work: &WorkLimits{MaxSteps: 50}}
	req := StartRunRequest{Participants: []Participant{local}}
	if configure(&req, []sampleSet{text}) == nil {
		t.Fatal("missing judge accepted")
	}
	req.Judge = &judge
	req.JudgeID = judge.ID
	req.Steps = 20
	if err := configure(&req, []sampleSet{text}); err != nil {
		t.Fatal(err)
	}
	if req.Participants[0].Work.MaxSteps != 20 || local.Work.MaxSteps != 50 {
		t.Fatal("step override mutated agent settings")
	}
	if configure(&req, []sampleSet{full}) == nil {
		t.Fatal("text-only transport received images")
	}
	req.Participants = []Participant{judge}
	if configure(&req, []sampleSet{full, choice}) == nil {
		t.Fatal("overlapping modes accepted")
	}
	if err := configure(&req, []sampleSet{choice}); err != nil || req.JudgeID != "" {
		t.Fatal(err, req.JudgeID)
	}
	req.Versions[choice.id] = "obsolete"
	if configure(&req, []sampleSet{choice}) == nil {
		t.Fatal("changed dataset accepted")
	}
}

func TestHLESeparateGrading(t *testing.T) {
	const ref = "private reference"
	row := sample{ID: "question", Input: "Question", Answer: json.RawMessage(`"private reference"`), Free: true}
	job := publicExercise(sampleSet{id: "hle-text~2158~abc"}, row)
	job.judge = &Participant{ID: "judge"}
	for reply, status := range map[string]string{"YES": "passed", "NO": "failed", "unknown": "error"} {
		var solver string
		r := NewRunner(nil, t.TempDir(), func(ctx context.Context, in TrialInput) TrialOutput {
			if in.Judge {
				if solver == in.Workspace || !strings.Contains(in.Prompt, ref) || in.Participant.ID != "judge" {
					t.Fatal("incorrect judge routing")
				}
				if _, err := os.Stat(filepath.Join(in.Workspace, "answer.json")); !os.IsNotExist(err) {
					t.Fatal("judge sees solver output directory")
				}
				return TrialOutput{Reply: reply}
			}
			solver = in.Workspace
			if strings.Contains(in.Prompt, ref) {
				t.Fatal("reference leaked into question")
			}
			if err := os.WriteFile(filepath.Join(solver, "answer.json"), []byte(`{"answer":"example"}`), 0600); err != nil {
				t.Fatal(err)
			}
			return TrialOutput{}
		})
		result := r.runOneTrial(context.Background(), "test", Participant{ID: "solver"}, job, 1)
		if result.Status != status || result.Passed != (status == "passed") {
			t.Fatal(reply, result.Status)
		}
	}
}
