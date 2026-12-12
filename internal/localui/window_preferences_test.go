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
	for _, body := range []string{`{"messenger-theme":"dark","messenger-lang":"en","voice-mode":"hold"}`, `{"messenger-chat-font":"inter","kotel-sidebar-group":"agent"}`} {
		if got := postAction(handler, "window-preferences", body); got.Code != 200 {
			t.Fatal(got.Code, got.Body.String())
		}
	}
	for _, body := range []string{`{"messenger-theme":"red"}`, `{"messenger-ui-token":"x"}`, `{"messenger-theme":"light","unknown":"value"}`} {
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
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &values) != nil || len(values) != 5 || values["messenger-theme"] != "dark" || values["voice-mode"] != "hold" {
		t.Fatal(w.Code, w.Body.String())
	}
}
