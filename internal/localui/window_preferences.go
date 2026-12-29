package localui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

const sleepModeRoute = "/api/sleep-mode"
const onboardingRoute = "/api/onboarding"

func serveWindowPreference(w http.ResponseWriter, r *http.Request, root string, call caller, decoder *json.Decoder) {
	if r.URL.Path == onboardingRoute && root == "" {
		http.NotFound(w, r)
		return
	}
	var payload struct {
		Mode   string `json:"mode"`
		Action string `json:"action"`
		Model  string `json:"model"`
	}
	if decoder != nil {
		if err := decoder.Decode(&payload); err != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
	}
	switch r.URL.Path {
	case sleepModeRoute:
		if decoder != nil && (payload.Action != "" || payload.Model != "" || payload.Mode != "off" && payload.Mode != "working" && payload.Mode != "always") {
			http.Error(w, "invalid sleep mode", http.StatusBadRequest)
			return
		}
		response, err := call(r.Context(), control.Request{Cmd: "sleep-mode", Action: payload.Mode})
		if err != nil || !response.OK || len(response.Overview) == 0 {
			reject(w, http.StatusServiceUnavailable, "unconfirmed", "Режим сна недоступен.")
			return
		}
		writeJSON(w, response.Overview)
	case onboardingRoute:
		if decoder == nil {
			writeJSON(w, map[string]any{"pending": platform.WindowSetupPending(root), "model": platform.WindowDefaultModel(root)})
			return
		}
		if payload.Mode != "" || (payload.Action != "default-model" && payload.Model != "") {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		switch payload.Action {
		case "dismiss":
			if err := platform.DismissWindowSetup(root); err != nil {
				reject(w, http.StatusServiceUnavailable, "unconfirmed", "Не удалось сохранить настройку.")
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		case "default-model":
			provider, model, valid := strings.Cut(payload.Model, ":")
			if !valid || !core.TaskProviders[provider] ||
				!core.ValidTaskModel(model) {
				http.Error(w, "invalid default model", http.StatusBadRequest)
				return
			}
			if err := platform.SetWindowDefaultModel(root, payload.Model); err != nil {
				reject(w, http.StatusServiceUnavailable, "unconfirmed", "Не удалось сохранить настройку.")
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		case "direct-chat":
			// Workers require an executable working directory. Give a local
			// chat its own empty working directory without asking for a project.
			folder := filepath.Join(root, "local-chat")
			if err := os.MkdirAll(folder, 0o700); err != nil {
				reject(w, http.StatusServiceUnavailable, "unconfirmed", "Не удалось подготовить папку чата.")
				return
			}
			const project = "Личный чат"
			response, err := call(r.Context(), control.Request{Cmd: "project-create", Alias: project, Workspace: folder})
			if err != nil || !response.OK {
				reject(w, http.StatusServiceUnavailable, "unconfirmed", "Не удалось подготовить личный чат.")
				return
			}
			writeJSON(w, map[string]any{"ok": true, "project": project})
		default:
			http.Error(w, "invalid request", http.StatusBadRequest)
		}
	}
}

const preferencesRoute = "/api/window-preferences"

// Share only UI preferences across loopback ports and upgrades. Never migrate
// arbitrary browser storage (drafts, access tokens, outstanding commands).
var preferencesMu sync.Mutex

func validWindowSetting(key, value string) bool {
	if suffix, ok := strings.CutPrefix(key, "kotel-chat-"); ok && key != "kotel-chat-coordinators" {
		group, option, _ := strings.Cut(suffix, "-")
		switch group {
		case "general", "admins", "coordinators", "workers":
			return (option == "alerts" || option == "sound" || option == "badge") && (value == "on" || value == "off")
		}
	}
	if len(value) > 256<<10 || (len(value) > 8192 && key != "kotel-task-panes" && key != "kotel-pane-layout") {
		return false
	}
	switch key {
	case "kotel-task-notices", "kotel-task-sounds", "kotel-chat-badge", "kotel-chat-alerts", "kotel-chat-coordinators", "kotel-chat-sound", "kotel-chat-preview", "kotel-chat-direct":
		return value == "on" || value == "off"
	case "messenger-theme":
		return value == "dark" || value == "light" || value == "system"
	case "messenger-lang":
		return value == "ru" || value == "en"
	case "messenger-chat-font":
		return value == "inter" || value == "system" || value == "system-readable" || value == "source-sans"
	case "kotel-pane-layout":
		// Earlier windows stored a layout name before split trees used JSON.
		if value == "grid" || value == "stack" || value == "columns" {
			return true
		}
		fallthrough
	case "kotel-task-panes", "kotel-conversation-audio", "kotel-chat-position":
		return value == "" || json.Valid([]byte(value))
	case "kotel-active-pane", "kotel-limits-computer", "kotel-sidebar-group", "messenger-notice-dismissal",
		"messenger-stats-sort", "messenger-stats-agent", "messenger-stats-period",
		"messenger-width-nav", "messenger-width-nav-split", "messenger-width-queue",
		"voice-mode", "voice-language", "voice-silence", "messenger-project", "messenger-second-project", "messenger-welcome-done":
		return true
	}
	return false
}

func servePreferences(w http.ResponseWriter, root string, decoder *json.Decoder) {
	if root == "" {
		http.Error(w, "preferences unavailable", 503)
		return
	}
	preferencesMu.Lock()
	defer preferencesMu.Unlock()
	path := filepath.Join(root, "window-preferences.json")
	// A different version may own fields with non-string values. Preserve
	// them on disk while exposing only recognized choices to the window.
	values := map[string]json.RawMessage{}
	raw, err := platform.ReadFile(path)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || json.Unmarshal(raw, &values) != nil || values == nil) {
		http.Error(w, "preferences unavailable", 503)
		return
	}
	if decoder == nil {
		visible := make(map[string]string)
		for k, field := range values {
			var value string
			if len(field) > 0 && field[0] == '"' && json.Unmarshal(field, &value) == nil && validWindowSetting(k, value) {
				visible[k] = value
			}
		}
		writeJSON(w, visible)
		return
	}
	var changes map[string]*string
	if decoder.Decode(&changes) != nil || decoder.Decode(new(any)) != io.EOF || len(changes) == 0 {
		http.Error(w, "invalid preferences", 400)
		return
	}
	for k, v := range changes {
		if v == nil || !validWindowSetting(k, *v) {
			http.Error(w, "invalid preference", 400)
			return
		}
		values[k], _ = json.Marshal(*v) // Strings are always encodable.
	}
	raw, err = json.Marshal(values)
	if err != nil || platform.WritePrivateFile(path, raw) != nil {
		http.Error(w, "preferences could not be saved", 503)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
