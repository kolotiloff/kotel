package localui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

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
