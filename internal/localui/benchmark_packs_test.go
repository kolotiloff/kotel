package localui

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/control"
)

func TestBenchmarkSettingsRoutes(t *testing.T) {
	var calls []control.Request
	call := func(_ context.Context, req control.Request) (control.Response, error) {
		calls = append(calls, req)
		return control.Response{OK: true, Overview: []byte(`{"active":{"run_id":"busy"}}`)}, nil
	}
	host := "127.0.0.1:8080"
	handler := newDesktopHandler(host, "fixture", call, nil, nil, Desktop{setupRoot: t.TempDir()})
	serve := func(method, path, body string, auth bool) (int, string) {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		if auth {
			r.Header.Set("Authorization", "Bearer fixture")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for _, path := range []string{packRoute + "?key=hle&op=import", "/api/benchmarks/judge"} {
		if code, _ := serve("POST", path, "{}", false); code < 400 {
			t.Fatal("no auth", path)
		}
	}
	if code, out := serve("GET", packRoute, "", true); code != 200 || !strings.Contains(out, `"key":"hle"`) || !strings.Contains(out, `"included"`) {
		t.Fatal(code, out)
	}
	if _, out := serve("POST", packRoute+"?key=hle&op=import", "bad data", true); !strings.Contains(out, "не соответствует") {
		t.Fatal(out)
	}
	if _, out := serve("POST", packRoute+"?key=hle&op=download", `{"token":"test-placeholder"}`, true); strings.Contains(out, "test-placeholder") || !strings.Contains(out, `"ok":false`) {
		t.Fatal(out)
	}
	if len(calls) != 0 {
		t.Fatal("private input should stay local")
	}
	if _, out := serve("POST", packRoute+"?key=hle&op=remove", "{}", true); !strings.Contains(out, "после завершения") {
		t.Fatal(out)
	}
	if code, _ := serve("POST", "/api/benchmarks/judge", "{}", true); code != 400 {
		t.Fatal(code)
	}
	if code, _ := serve("POST", "/api/benchmarks/judge", `{"id":"judge"}`, true); code != 200 || len(calls) != 2 || calls[1].Cmd != "benchmarks-judge" || calls[1].Alias != "judge" {
		t.Fatal(code, calls)
	}
}
