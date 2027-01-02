package localui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/control"
)

func isLocalAgentRoute(path string) bool {
	return path == "/api/local-agents" || isLocalAgentMutation(path)
}

func isLocalAgentMutation(path string) bool {
	switch path {
	case "/api/cli-check-updates", "/api/cli-update", "/api/cli-update-status", "/api/harness-check-updates", "/api/harness-install", "/api/harness-uninstall", "/api/component-cancel",
		"/api/local-model-order",
		"/api/openai-settings", "/api/cli-sign-in", "/api/cli-sign-in-request",
		"/api/local-endpoint-save",
		"/api/local-endpoint-delete",
		"/api/local-endpoint-probe",
		"/api/local-endpoint-benchmark",
		"/api/local-agent-save",
		"/api/local-agent-delete",
		"/api/local-engine-install",
		"/api/local-engine-uninstall",
		"/api/local-engine-check-updates",
		"/api/local-model-inspect",
		"/api/local-models-network",
		"/api/local-model-load",
		"/api/local-model-unload",
		"/api/local-model-remote-load",
		"/api/local-model-remote-unload":
		return true
	}
	return false
}

func serveLocalAgentRoute(w http.ResponseWriter, r *http.Request, call caller) {
	if r.URL.Path == "/api/local-agents" {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		req := control.Request{Cmd: "local-agents-state"}
		if r.URL.Query().Get("progress") == "1" {
			req.Action = "progress"
		}
		resp, err := call(ctx, req)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			writeJSON(w, map[string]any{"ok": false, "error": err.Error(), "detail": err.Error()})
			return
		}
		if !resp.OK {
			w.WriteHeader(http.StatusConflict)
			writeJSON(w, map[string]any{"ok": false, "error": resp.Error, "detail": resp.Error})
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
	var check any
	if err := json.Unmarshal(body, &check); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	deadline := 5 * time.Second
	var req control.Request
	switch r.URL.Path {
	case "/api/cli-check-updates", "/api/cli-update", "/api/cli-update-status", "/api/harness-check-updates", "/api/harness-install", "/api/harness-uninstall", "/api/component-cancel":
		deadline = 20 * time.Second
		if r.URL.Path == "/api/harness-install" {
			deadline = 6 * time.Minute
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(deadline + time.Second))
		}
		req = control.Request{Cmd: strings.TrimPrefix(r.URL.Path, "/api/"), Payload: body}
	case "/api/local-model-order":
		req = control.Request{Cmd: "local-model-order", Payload: body}
	case "/api/cli-sign-in-request":
		req = control.Request{Cmd: "cli-sign-in", Payload: body}
		w.Header().Set("Cache-Control", "no-store")
	case "/api/cli-sign-in":
		req = control.Request{Cmd: "cli-sign-in-dialog", Payload: body}
		w.Header().Set("Cache-Control", "no-store")
	case "/api/openai-settings":
		deadline = 2 * time.Minute
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(deadline + time.Second))
		req = control.Request{Cmd: "openai-settings", Payload: body}
	case "/api/local-endpoint-save":
		req = control.Request{Cmd: "local-endpoint-save", Payload: body}
	case "/api/local-endpoint-delete":
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		req = control.Request{Cmd: "local-endpoint-delete", Alias: strings.TrimSpace(in.ID)}
	case "/api/local-endpoint-probe":
		deadline = 22 * time.Second
		req = control.Request{Cmd: "local-endpoint-probe", Payload: body}
	case "/api/local-endpoint-benchmark":
		deadline = 95 * time.Second
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(100 * time.Second))
		req = control.Request{Cmd: "local-endpoint-benchmark", Payload: body}
	case "/api/local-agent-save":
		req = control.Request{Cmd: "local-agent-save", Payload: body}
	case "/api/local-agent-delete":
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		req = control.Request{Cmd: "local-agent-delete", Alias: strings.TrimSpace(in.ID)}
	case "/api/local-engine-install":
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		deadline = 20 * time.Minute
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(20*time.Minute + 15*time.Second))
		req = control.Request{Cmd: "local-engine-install", Alias: strings.TrimSpace(in.ID)}
	case "/api/local-engine-uninstall":
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		req = control.Request{Cmd: "local-engine-uninstall", Alias: strings.TrimSpace(in.ID)}
	case "/api/local-engine-check-updates":
		deadline = 20 * time.Second
		req = control.Request{Cmd: "local-engine-check-updates"}
	case "/api/local-model-inspect":
		var in struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.Path) == "" {
			http.Error(w, "path is required", http.StatusBadRequest)
			return
		}
		req = control.Request{Cmd: "local-model-inspect", Alias: strings.TrimSpace(in.Path)}
	case "/api/local-models-network":
		var in struct {
			Computer string `json:"computer"`
		}
		_ = json.Unmarshal(body, &in)
		req = control.Request{Cmd: "local-models-network", Alias: strings.TrimSpace(in.Computer)}
	case "/api/local-model-remote-load":
		deadline = 195 * time.Second
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(200 * time.Second))
		req = control.Request{Cmd: "local-model-remote-load", Payload: body}
	case "/api/local-model-remote-unload":
		deadline = 55 * time.Second
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(60 * time.Second))
		req = control.Request{Cmd: "local-model-remote-unload", Payload: body}
	case "/api/local-model-load":
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		deadline = 190 * time.Second
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(195 * time.Second))
		req = control.Request{Cmd: "local-model-load", Alias: strings.TrimSpace(in.ID)}
	case "/api/local-model-unload":
		var in struct {
			ID    string `json:"id"`
			Force bool   `json:"force"`
		}
		if err := json.Unmarshal(body, &in); err != nil || strings.TrimSpace(in.ID) == "" {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		deadline = 15 * time.Second
		req = control.Request{Cmd: "local-model-unload", Alias: strings.TrimSpace(in.ID), Payload: body}
	default:
		http.NotFound(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), deadline)
	defer cancel()
	resp, err := call(ctx, req)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		writeJSON(w, map[string]any{"ok": false, "error": err.Error(), "detail": err.Error()})
		return
	}
	if !resp.OK {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"ok": false, "error": resp.Error, "detail": resp.Error})
		return
	}
	if req.Cmd == "cli-sign-in-dialog" {
		var action struct{ Action string }
		if json.Unmarshal(body, &action) != nil {
			http.Error(w, "invalid action", 400)
			return
		}
		if action.Action == "open" {
			var link string
			if json.Unmarshal(resp.Overview, &link) != nil || !strings.HasPrefix(link, "https://") || openURLFunc(link) != nil {
				http.Error(w, "Не удалось открыть браузер", 500)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
			return
		}
	}
	writeJSON(w, map[string]any{"ok": true, "result": resp.Overview})
}
