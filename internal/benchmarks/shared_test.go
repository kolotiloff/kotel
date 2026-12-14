package benchmarks

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSharedResults(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var ids []string
	for i := 0; i < 12; i++ {
		r, err := s.CreateRun(Run{Config: Config{JudgeID: "PRIVATE_JUDGE", JudgeLabel: "Judge", Steps: 20, Versions: map[string]string{"x": "revision"}}, CreatedAt: "2026-01-01T00:00:00Z", ProfileName: "PRIVATE_PROFILE", Note: "PRIVATE_NOTE", Status: "partial", Participants: []Participant{{ID: "PRIVATE_ID", Label: "Model A", Model: "PRIVATE_CONFIG"}, {ID: "b", Label: "Model B"}}, Benchmarks: []string{"x", "y"}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
		for _, trial := range []Trial{
			{RunID: r.ID, ParticipantID: "PRIVATE_ID", BenchmarkID: "x", Status: "passed", Score: 100, DurationMs: 200, VerifierNote: "PRIVATE_LOG"},
			{RunID: r.ID, ParticipantID: "PRIVATE_ID", BenchmarkID: "y", Status: "failed", Score: 0, DurationMs: 100},
			{RunID: r.ID, ParticipantID: "b", BenchmarkID: "y", Status: "error", ErrorText: "PRIVATE_ERROR"},
		} {
			if err := s.UpsertTrial(trial); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.CreateRun(Run{Status: "running"}); err != nil {
		t.Fatal(err)
	}
	page, err := s.SharedResults("")
	if err != nil || len(page.Runs) != 10 || page.Next != ids[2] || page.Runs[0].ID != ids[11] {
		t.Fatalf("first page %v %v", page, err)
	}
	if v := page.Runs[0]; v.JudgeID == "" || v.JudgeLabel != "Judge" || v.Steps != 20 || v.Versions["x"] != "revision" {
		t.Fatal("comparison metadata lost")
	}
	raw, err := json.Marshal(page)
	if err != nil || strings.Contains(string(raw), "PRIVATE_") {
		t.Fatal("private fields in shared result")
	}
	next, err := s.SharedResults(page.Next)
	if err != nil || len(next.Runs) != 2 || next.Next != "" || next.Runs[1].ID != ids[0] {
		t.Fatal("pagination failed")
	}
	r := page.Runs[0]
	a, b := r.Participants[0].ID, r.Participants[1].ID
	if v, ok := r.Scores["y"][a]; !ok || v != 0 || r.Scores["x"][a] != 100 || len(r.Scores["x"]) != 1 || r.Errors["y"][b] == "" || r.Perf[a].TrialsCount != 2 || a != next.Runs[0].Participants[0].ID {
		t.Fatalf("lost coverage %+v", r)
	}
}
