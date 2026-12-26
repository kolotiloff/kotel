package localui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/control"
)

func TestTeamChatDesktopOnly(t *testing.T) {
	const host = "127.0.0.1:1234"
	for _, desktop := range []bool{false, true} {
		d := Desktop{}
		if desktop {
			d.setupRoot = t.TempDir()
		}
		calls := 0
		h := newDesktopHandler(host, "fixture", func(_ context.Context, req control.Request) (control.Response, error) {
			if !desktop || req.Cmd != "team-chat" || string(req.Payload) != `{"action":"state"}` {
				t.Fatal("unexpected chat request")
			}
			calls++
			return control.Response{OK: true, Overview: json.RawMessage(`{"state":"join"}`)}, nil
		}, nil, nil, d)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/", nil))
		html := w.Body.String()
		for _, asset := range []string{"/team-chat.js", "/team-chat.css"} {
			if strings.Contains(html, asset) != desktop {
				t.Fatal("chat bootstrap", asset)
			}
			if desktop {
				w = httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+asset, nil))
				if w.Code != 200 || w.Body.Len() == 0 {
					t.Fatal("chat asset", asset)
				}
			}
		}
		for _, tc := range []struct {
			token, origin string
			want          int
		}{{"wrong", "", 401}, {"fixture", "https://example.invalid", 403}, {"fixture", "http://" + host, 200}} {
			w = httptest.NewRecorder()
			req := httptest.NewRequest("POST", "http://"+host+"/api/team-chat", strings.NewReader(`{"action":"state"}`))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(w, req)
			want := tc.want
			if want == 200 && !desktop {
				want = 404
			}
			if w.Code != want {
				t.Fatalf("status %d want %d", w.Code, want)
			}
			if want == 200 && (calls != 1 || !strings.Contains(w.Body.String(), `"result":{"state":"join"}`)) {
				t.Fatal("missing chat state")
			}
		}
	}
	for _, key := range []string{"kotel-chat-alerts", "kotel-chat-coordinators", "kotel-chat-preview", "kotel-chat-badge"} {
		if !validWindowSetting(key, "off") || !validWindowSetting(key, "on") || validWindowSetting(key, "no") {
			t.Fatal(key)
		}
	}
}
