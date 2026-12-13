package localui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/control"
)

func TestBenchmarkProgressWithOlderClient(t *testing.T) {
	for _, tc := range []struct {
		name, refusal, state, want string
		status                     int
	}{
		{"running", "неизвестная команда", `{"active":{"run_id":"one"},"profiles":["private"]}`, `"active":{"run_id":"one"}`, 200},
		{"idle", "unsupported", `{"runs":[],"profiles":["private"]}`, `"active":null`, 200},
		{"malformed", "unsupported", "null", "", 502},
		{"state refused", "неизвестная команда", "", "", 409},
		{"busy", "busy", "", "", 409},
		{"timeout", "", "", "", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var commands []string
			call := func(ctx context.Context, req control.Request) (control.Response, error) {
				commands = append(commands, req.Cmd)
				if req.Cmd == "benchmarks-progress" {
					if tc.refusal == "" {
						return control.Response{}, context.DeadlineExceeded
					}
					return control.Response{Error: tc.refusal}, nil
				}
				return control.Response{OK: tc.state != "", Overview: json.RawMessage(tc.state)}, nil
			}
			w := httptest.NewRecorder()
			serveBenchmarkRoute(w, httptest.NewRequest("GET", "/api/benchmarks?progress=1", nil), call)
			want := "benchmarks-progress,benchmarks-state"
			if tc.name == "timeout" || tc.name == "busy" {
				want = "benchmarks-progress"
			}
			if strings.Join(commands, ",") != want || w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("commands %v, status %d, body %s", commands, w.Code, w.Body)
			}
		})
	}
}

func TestBenchmarkSummaryFromOlderClient(t *testing.T) {
	// Old clients return a complete score matrix even for missing programs.
	const report = `{
        "id":"old","status":"completed","participants":[{"id":"a"},{"id":"b"}],"benchmarks":["one","two"],
        "scores":{"one":{"a":100,"b":0},"two":{"a":0,"b":0}},
        "perf":{"b":{"gen_tok_s":50}},
        "trials":[
            {"run_id":"old","benchmark_id":"one","participant_id":"a","status":"passed","score":100,"gen_tok_s":10,"prompt_tok_s":75375,"verifier_note":"private"},
            {"run_id":"old","benchmark_id":"two","participant_id":"a","status":"failed","score":0,"gen_tok_s":20},
            {"run_id":"old","benchmark_id":"one","participant_id":"b","status":"error","error_text":"executable file not found in $PATH"},
            {"run_id":"old","benchmark_id":"two","participant_id":"b","status":"error","error_text":"offline"}
        ]}`
	read := func(raw string) *httptest.ResponseRecorder {
		call := func(ctx context.Context, req control.Request) (control.Response, error) {
			if req.Cmd != "benchmarks-run-report" || req.Alias != "old" {
				t.Fatalf("unexpected request %q for %q", req.Cmd, req.Alias)
			}
			return control.Response{OK: true, Overview: json.RawMessage(raw)}, nil
		}
		w := httptest.NewRecorder()
		serveBenchmarkRoute(w, httptest.NewRequest("GET", "/api/benchmarks/run-report?id=old&summary=1", nil), call)
		return w
	}
	w := read(report)
	var response struct {
		Result benchmarks.Run `json:"result"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("bad summary: %d", w.Code)
	}
	r := response.Result
	zero, ok := r.Scores["two"]["a"]
	if r.GraderVersion != 1 || r.Status != "partial" || len(r.Trials) != 0 || !ok || zero != 0 || r.Scores["one"]["a"] != 100 ||
		len(r.Scores["one"]) != 1 || len(r.Scores["two"]) != 1 || len(r.Errors) != 2 || !strings.Contains(r.Errors["one"]["b"], "PATH") ||
		len(r.Perf) != 1 || r.Perf["a"].GenTokS != 15 || r.Perf["a"].PromptTokS != 0 {
		t.Fatalf("unexpected scores, errors or metrics: %+v", r)
	}
	for _, invalid := range []string{"null", strings.Replace(report, `"id":"old"`, `"id":"other"`, 1), strings.Replace(report, `"run_id":"old"`, `"run_id":"other"`, 1)} {
		if got := read(invalid).Code; got != 502 {
			t.Fatalf("bad report returned %d", got)
		}
	}
}
