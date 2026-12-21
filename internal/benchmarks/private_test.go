package benchmarks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateDatasetIsolation(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "benchmark-data")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "hle-mc.json")
	if err := os.WriteFile(file, []byte(`[{"id":"q","input":"Synthetic exercise","answer":"A"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	defs := s.Catalog()
	if len(defs) != len(Catalog())+1 {
		t.Fatal(defs)
	}
	id := defs[len(defs)-1].ID
	if taskCounts([]string{id}, 20)[id] != 1 {
		t.Fatal(id)
	}
	exec := func(_ context.Context, in TrialInput) TrialOutput {
		if !strings.Contains(in.Prompt, "Synthetic exercise") {
			return TrialOutput{Err: os.ErrInvalid}
		}
		return TrialOutput{Err: writeFiles(in.Workspace, map[string]string{"answer.json": `{"answer":"A"}`})}
	}
	runner := NewRunner(s, root, exec)
	req := StartRunRequest{Participants: []Participant{{ID: "test"}}, BenchmarkIDs: []string{id}}
	run, err := runner.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	runner.Wait()
	report, ok, err := s.ReportPage(run.ID, 0)
	if !ok || err != nil || report.Scores[id]["test"] != 100 || len(report.Trials) != 1 || report.Trials[0].Response != "" {
		t.Fatal(report, err)
	}
	if data, _ := json.Marshal(report); strings.Contains(string(data), "Synthetic exercise") {
		t.Fatal("private prompt exposed in report")
	}
	other, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := NewRunner(other, t.TempDir(), exec).Start(req); err == nil {
		t.Fatal("replayed private benchmark on another profile")
	}
	if err := os.WriteFile(file, []byte(`[{"id":"q","input":"Changed","answer":"A"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if privateSets(root)[0].id == id {
		t.Fatal("changed set reused its identity")
	}
}

func TestInstructionScoring(t *testing.T) {
	tests := map[string][2]string{
		"no_comma": {"x", "x,"}, "quotation": {`"x"`, "x"},
		"number_words": {"one two", "one"}, "letter_frequency": {"Xx", "x"},
		"frequency": {"one ONE", "one"}, "existence": {"one two", "one"},
		"forbidden_words": {"island", "is land"}, "number_placeholders": {"[a][b]", "[a]"},
		"number_bullet_lists": {"* x\n- y", "**hi**"}, "number_highlighted_sections": {"**one** and *two*", "**one**"},
		"number_paragraphs": {"x***y", "x"}, "two_responses": {"x******y", "x******x"},
		"multiple_sections": {"Section 1\nSection 2", "Section 1"},
		"postscript":        {"P.S. y", "PS y"}, "repeat_prompt": {"hi there", "there hi"},
		"end_checker": {"x End", "x End."}, "json_format": {"{}", "{"},
		"title": {"<<Title>>", "<< >>"}, "constrained_response": {"My answer is no.", "No."},
	}
	for k, example := range tests {
		rule := constraint{Kind: k, Relation: "at least", Keyword: "one", Letter: "x", Keywords: []string{"one", "two"}, Forbidden: []string{"is"},
			Frequency: 2, Words: 2, LetFrequency: 2, LetRelation: "at least", Title: "Section", Sections: 2, Highlights: 2, Bullets: 2, Paragraphs: 2, Placeholders: 2, End: "End", Postscript: "P.S.", Prompt: "hi"}
		if !rule.matches(example[0]) || rule.matches(example[1]) {
			t.Error(k)
		}
	}
	set, _ := dataset("ifeval")
	for _, row := range set.rows() {
		for _, c := range row.Checks {
			if _, ok := tests[c.Kind]; !ok {
				t.Fatal(c.Kind)
			}
		}
	}
	row := sample{Checks: []constraint{{Kind: "no_comma"}, {Kind: "title"}}}
	if points, pass, _, _ := row.grade("ifeval", []byte(`{"answer":"a"}`)); pass || points != 50 {
		t.Fatal(pass, points)
	}
	if points, pass, _, _ := row.grade("ifeval", []byte(`{"answer":"<<A>>"}`)); !pass || points != 100 {
		t.Fatal(pass, points)
	}
}

func TestCatalogCountsAndNotices(t *testing.T) {
	ids := []string{}
	for _, s := range Catalog() {
		ids = append(ids, s.ID)
	}
	if len(expandSuites(publicSets, taskCounts(ids, -1))) != 28296 || len(expandSuites(publicSets, taskCounts(ids, 20))) != 240 {
		t.Fatal("unexpected sample size")
	}
	if !strings.Contains(DatasetNotices(), "Copyright (c) 2023 Meta") {
		t.Fatal("missing dataset notices")
	}
}
