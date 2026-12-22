package localui

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/dictation"
)

type fakeDictation struct {
	lang   string
	err    error
	action string
}

func (f *fakeDictation) State() dictation.State             { return dictation.State{Supported: true} }
func (f *fakeDictation) Action(a, id, enabled string) error { f.action = a + " " + id; return f.err }
func (f *fakeDictation) Transcribe(_ context.Context, b []byte, lang string) (string, error) {
	f.lang = lang
	return "Тест", f.err
}
func TestDictationWindow(t *testing.T) {
	const host = "127.0.0.1:38081"
	const origin = "http://" + host
	const media = "application/octet-stream"
	const route = transcribeRoute + "?language=ru"
	f := new(fakeDictation)
	run := func(d Desktop, method, path, site, token, content, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Origin", site)
		req.Header.Set("Content-Type", content)
		w := httptest.NewRecorder()
		newDesktopHandler(host, "fixture", nil, nil, nil, d).ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d", method, path, w.Code, want)
		}
		if path == "/" && (d.Dictation != nil) != strings.Contains(w.Header().Get("Permissions-Policy"), "microphone=(self)") {
			t.Fatal("unexpected permission scope")
		}
		return w.Body.String()
	}
	for _, d := range []Desktop{{}, {Dictation: f}} {
		page := run(d, "GET", "/", "", "", "", "", 200)
		if (d.Dictation != nil) != strings.Contains(page, "desktop-dictation.js") {
			t.Fatal("unexpected bridge")
		}
	}
	d := Desktop{Dictation: f}
	run(Desktop{}, "GET", dictationRoute, "", "fixture", "", "", 404)
	run(d, "GET", route, "", "fixture", "", "", 405)
	run(d, "POST", route, "", "fixture", media, "aa", 403)
	run(d, "POST", route, "https://outside.test", "fixture", media, "aa", 403)
	run(d, "POST", route, origin, "wrong", media, "aa", 401)
	run(d, "POST", route, origin, "fixture", "text/plain", "aa", 400)
	run(d, "POST", transcribeRoute+"?language=--invalid", origin, "fixture", media, "aa", 400)
	for _, input := range []string{"", "a", string(bytes.Repeat([]byte{0}, dictation.MaxPCMBytes+2))} {
		run(d, "POST", route, origin, "fixture", media, input, 400)
	}
	if f.lang != "" {
		t.Fatal("invalid request reached recognizer")
	}
	run(d, "POST", dictationRoute, origin, "fixture", "application/json", `{"action":"download","model":"tiny","url":"forbidden"}`, 400)
	if f.action != "" {
		t.Fatal("unknown fields accepted")
	}
	run(d, "POST", dictationRoute, origin, "fixture", "application/json", `{"action":"download","model":"tiny"}`, 200)
	if f.action != "download tiny" {
		t.Fatal(f.action)
	}
	got := run(d, "POST", route, origin, "fixture", media, "aa", http.StatusOK)
	if f.lang != "ru" || !strings.Contains(got, "Тест") {
		t.Fatal(got)
	}
	f.err = dictation.ErrNotReady
	run(d, "POST", route, origin, "fixture", media, "aa", 409)
	f.err = context.Canceled
	run(d, "POST", route, origin, "fixture", media, "aa", 422)
}
