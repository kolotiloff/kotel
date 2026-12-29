package localui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestOnboardingRoutesReuseProjectCreationAndPersistPreferences(t *testing.T) {
	root := t.TempDir()
	if err := platform.MarkFreshWindowSetup(root, filepath.Join(root, "queue.sqlite")); err != nil {
		t.Fatal(err)
	}
	created := false
	handler := newDesktopHandler(actionHost, "secret", func(_ context.Context, req control.Request) (control.Response, error) {
		created = true
		if req.Cmd != "project-create" || req.Alias == "" || req.Workspace != filepath.Join(root, "local-chat") {
			t.Fatalf("unexpected project request: %#v", req)
		}
		if fi, err := os.Stat(req.Workspace); err != nil || !fi.IsDir() {
			t.Fatalf("workspace was not prepared: %v", err)
		}
		return control.Response{OK: true}, nil
	}, nil, nil, Desktop{setupRoot: root})
	const model = "codex:gpt-6.2-sol[effort=medium]"
	for _, body := range []string{
		`{"action":"default-model","model":"` + model + `"}`,
		`{"action":"direct-chat"}`,
		`{"action":"dismiss"}`,
	} {
		if got := postAction(handler, "onboarding", body); got.Code != http.StatusOK {
			t.Fatalf("rejected %s: %d %s", body, got.Code, got.Body)
		}
	}
	if !created {
		t.Fatal("direct chat did not ask the client to create a workspace")
	}
	request := httptest.NewRequest(http.MethodGet, "http://"+actionHost+onboardingRoute, nil)
	request.Header.Set("Authorization", "Bearer secret")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var state struct {
		Model   string
		Pending bool
	}
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil || response.Code != http.StatusOK || state.Pending || state.Model != model {
		t.Fatalf("unexpected saved setup preference: %d %s (%v)", response.Code, response.Body, err)
	}
}

func TestLegacyLayoutAndAppearanceImportTogether(t *testing.T) {
	root := t.TempDir()
	handler := newDesktopHandler(actionHost, "secret", nil, nil, nil, Desktop{setupRoot: root})
	for _, layout := range []string{"grid", "columns", "stack"} {
		body := `{"messenger-theme":"dark","kotel-pane-layout":"` + layout + `"}`
		if got := postAction(handler, "window-preferences", body); got.Code != http.StatusOK {
			t.Fatal(got.Code, got.Body.String())
		}
		req := httptest.NewRequest("GET", "http://"+actionHost+preferencesRoute, nil)
		req.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		var values map[string]string
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &values) != nil || values["messenger-theme"] != "dark" || values["kotel-pane-layout"] != layout {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if validWindowSetting("kotel-pane-layout", "bogus") || validWindowSetting("kotel-task-panes", "grid") {
		t.Fatal("layout compatibility must not bypass JSON validation")
	}
}

func TestPreferencesSurviveWindowReplacement(t *testing.T) {
	root := t.TempDir()
	handler := newDesktopHandler(actionHost, "secret", nil, nil, nil, Desktop{setupRoot: root})
	for _, body := range []string{`{"messenger-theme":"dark","messenger-lang":"en","voice-mode":"hold"}`, `{"kotel-task-sounds":"on","kotel-task-notices":"off"}`, `{"messenger-chat-font":"inter","kotel-sidebar-group":"agent","kotel-limits-computer":"pc1"}`} {
		if got := postAction(handler, "window-preferences", body); got.Code != 200 {
			t.Fatal(got.Code, got.Body.String())
		}
	}
	for _, body := range []string{`{"messenger-theme":"red"}`, `{"kotel-task-notices":"invalid"}`, `{"messenger-theme":"light","voice-mode":null}`, `{"messenger-ui-token":"x"}`, `{"messenger-theme":"light","unknown":"value"}`} {
		if got := postAction(handler, "window-preferences", body); got.Code != 400 {
			t.Fatal(got.Code)
		}
	}
	const host = "127.0.0.1:5987"
	handler = newDesktopHandler(host, "different", nil, nil, nil, Desktop{setupRoot: root})
	req := httptest.NewRequest("GET", "http://"+host+preferencesRoute, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	req.Header.Set("Authorization", "Bearer different")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	var values map[string]string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &values) != nil || len(values) != 8 || values["kotel-task-sounds"] != "on" || values["kotel-task-notices"] != "off" ||
		values["kotel-limits-computer"] != "pc1" || values["messenger-theme"] != "dark" || values["voice-mode"] != "hold" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWindowPreferencesPreserveUnrecognizedFields(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "window-preferences.json")
	seed := `{"messenger-theme":"dark","messenger-chat-font":7,"future":{"size":12},"messenger-ui-token":"private","messenger-project":null}`
	if err := os.WriteFile(path, []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	servePreferences(w, root, nil)
	var got map[string]string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 1 || got["messenger-theme"] != "dark" {
		t.Fatalf("one incompatible field hid the theme or leaked other fields: %d %s", w.Code, w.Body)
	}
	h := newDesktopHandler(actionHost, "secret", nil, nil, nil, Desktop{setupRoot: root})
	if response := postAction(h, "window-preferences", `{"messenger-chat-font":"inter"}`); response.Code != 200 {
		t.Fatal(response.Code)
	}
	data, err := os.ReadFile(path)
	var disk map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &disk) != nil || string(disk["future"]) != `{"size":12}` || string(disk["messenger-theme"]) != `"dark"` || string(disk["messenger-chat-font"]) != `"inter"` {
		t.Fatal("editing a supported field lost saved settings", err)
	}
	for _, broken := range []string{`{"messenger-theme":`, "null", "[]"} {
		if err := os.WriteFile(path, []byte(broken), 0600); err != nil {
			t.Fatal(err)
		}
		resp := postAction(h, "window-preferences", `{"messenger-theme":"light"}`)
		raw, err := os.ReadFile(path)
		if resp.Code != 503 || err != nil || string(raw) != broken {
			t.Fatal("unreadable profile overwritten")
		}
	}
}
