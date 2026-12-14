package localui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/control"
)

func isBenchmarkRoute(path string) bool {
	return path == "/api/benchmarks" || path == "/api/benchmarks/run-report" || isBenchmarkMutation(path)
}

func isBenchmarkMutation(path string) bool {
	switch path {
	case "/api/benchmarks/start", "/api/benchmarks/judge",
		"/api/benchmarks/cancel",
		"/api/benchmarks/profile-save",
		"/api/benchmarks/profile-delete",
		"/api/benchmarks/run-delete":
		return true
	}
	return false
}

func serveBenchmarkRoute(w http.ResponseWriter, r *http.Request, call caller) {
	if r.URL.Path == "/api/benchmarks" || r.URL.Path == "/api/benchmarks/run-report" {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/api/benchmarks" && r.URL.Query().Get("licenses") == "1" {
			writeJSON(w, map[string]any{"ok": true, "result": benchmarks.DatasetNotices()})
			return
		}
		peer := r.URL.Query().Get("peer")
		deadline := 5 * time.Second
		if peer != "" {
			if len(peer) > 80 || len(r.URL.Query().Get("before")) > 80 || r.URL.Path != "/api/benchmarks" || r.URL.Query().Has("progress") {
				http.Error(w, "invalid source", 400)
				return
			}
			deadline = 18 * time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), deadline)
		defer cancel()
		req := control.Request{Cmd: "benchmarks-state"}
		if peer != "" {
			req = control.Request{Cmd: "benchmarks-shared", Computer: peer, Before: r.URL.Query().Get("before")}
		} else if r.URL.Path == "/api/benchmarks" && r.URL.Query().Get("progress") == "1" {
			req.Cmd = "benchmarks-progress"
		} else if r.URL.Path == "/api/benchmarks/run-report" {
			req = control.Request{Cmd: "benchmarks-run-report", Alias: strings.TrimSpace(r.URL.Query().Get("id"))}
			if r.URL.Query().Has("offset") {
				offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
				if err != nil || offset < 0 || r.URL.Query().Has("summary") || req.Alias == "" {
					http.Error(w, "invalid page", 400)
					return
				}
				req.Payload, _ = json.Marshal(map[string]int{"offset": offset})
			}
		}
		resp, err := call(ctx, req)
		// A newer window can attach to a 1.0.38 client. Only an explicit
		// capability refusal permits the older, read-only progress lookup.
		if req.Cmd == "benchmarks-progress" && err == nil && !resp.OK && (resp.Error == "неизвестная команда" || resp.Error == "unsupported") {
			resp, err = call(ctx, control.Request{Cmd: "benchmarks-state"})
			if err == nil && resp.OK {
				var snapshot *struct {
					Active json.RawMessage `json:"active"`
				}
				if json.Unmarshal(resp.Overview, &snapshot) != nil || snapshot == nil {
					http.Error(w, "invalid benchmark state", http.StatusBadGateway)
					return
				}
				writeJSON(w, map[string]any{"ok": true, "result": snapshot})
				return
			}
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if !resp.OK {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": resp.Error})
			return
		}
		if req.Cmd == "benchmarks-run-report" && r.URL.Query().Get("summary") == "1" {
			var run benchmarks.Run
			if json.Unmarshal(resp.Overview, &run) != nil || req.Alias == "" || run.ID != req.Alias || run.Status == "" || len(run.Benchmarks) == 0 || len(run.Participants) == 0 {
				http.Error(w, "invalid benchmark report", http.StatusBadGateway)
				return
			}
			for _, t := range run.Trials {
				if t.RunID != run.ID {
					http.Error(w, "invalid benchmark trial", http.StatusBadGateway)
					return
				}
			}
			run = run.TrialSummary()
			writeJSON(w, map[string]any{"ok": true, "result": run})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "result": resp.Overview})
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	var req control.Request
	switch r.URL.Path {
	case "/api/benchmarks/judge":
		var in struct {
			ID *string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || in.ID == nil {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		req = control.Request{Cmd: "benchmarks-judge", Alias: *in.ID}
	case "/api/benchmarks/start":
		req = control.Request{Cmd: "benchmarks-start", Payload: body}
	case "/api/benchmarks/cancel":
		req = control.Request{Cmd: "benchmarks-cancel"}
	case "/api/benchmarks/profile-save":
		req = control.Request{Cmd: "benchmarks-profile-save", Payload: body}
	case "/api/benchmarks/profile-delete", "/api/benchmarks/run-delete":
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		cmd := "benchmarks-profile-delete"
		if r.URL.Path == "/api/benchmarks/run-delete" {
			cmd = "benchmarks-run-delete"
		}
		req = control.Request{Cmd: cmd, Alias: strings.TrimSpace(in.ID)}
	default:
		http.NotFound(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	resp, err := call(ctx, req)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if !resp.OK {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": resp.Error})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "result": resp.Overview})
}
