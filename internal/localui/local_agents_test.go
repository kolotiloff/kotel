package localui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/control"
)

func TestLocalAgentsRoutesAndPreview(t *testing.T) {
	engines := []map[string]any{
		{
			"id":          "llama.cpp",
			"name":        "llama.cpp",
			"description": "Универсальный движок для GGUF на macOS, Windows и Linux",
			"state":       "installed",
			"version":     "b13146",
			"managed":     true,
			"can_install": true,
		},
		{
			"id":          "qwen4_fast",
			"name":        "NInfer",
			"description": "Максимальная скорость для Qwen4 на NVIDIA GPU",
			"state":       "not_installed",
			"can_install": true,
		},
		{
			"id":          "strata",
			"name":        "Strata",
			"description": "Крупные MoE-модели с гибридным VRAM и RAM",
			"state":       "not_installed",
			"can_install": true,
		},
		{
			"id":          "ollama",
			"name":        "Ollama",
			"description": "Локальный сервер моделей",
			"state":       "not_installed",
			"can_install": true,
		},
	}
	endpoints := []map[string]any{
		{
			"id":             "ep-mac",
			"name":           "Qwen3 4B",
			"mode":           "managed",
			"model_path":     "/Users/demo/Models/Qwen3-4B-Q4_K_M.gguf",
			"base_url":       "http://127.0.0.1:18089",
			"model":          "Qwen3-4B-Q4_K_M",
			"engine":         "llama.cpp",
			"context_window": 32768,
			"memory_mode":    "vram+ram",
			"runtime_state":  "loaded",
		},
		{
			"id":             "ep-4090",
			"name":           "RTX 4090 Qwen4",
			"mode":           "remote",
			"base_url":       "http://127.0.0.1:8080",
			"model":          "Qwen4-35B-A3B",
			"engine":         "qwen4_fast",
			"context_window": 65536,
			"memory_mode":    "vram",
		},
	}
	agents := []map[string]any{
		{
			"id":           "la-dev",
			"name":         "Qwen разработчик",
			"endpoint_id":  "ep-4090",
			"effort":       "high",
			"read_only":    false,
			"instructions": "Пиши чистый код и проверяй тесты перед отчётом.",
		},
		{
			"id":           "la-rev",
			"name":         "Qwen ревьюер",
			"endpoint_id":  "ep-4090",
			"effort":       "medium",
			"read_only":    true,
			"instructions": "Только анализ и ревью изменений.",
		},
		{
			"id":          "la-mac",
			"name":        "Быстрый помощник на Mac",
			"endpoint_id": "ep-mac",
			"effort":      "low",
			"read_only":   true,
		},
	}

	networkModels := []map[string]any{
		{
			"computer":          "dev-gpu-pc",
			"computer_name":     "GPU-PC",
			"is_self":           false,
			"online":            true,
			"id":                "ep-qwen4",
			"name":              "Qwen4-35B-A3B",
			"engine":            "qwen4_fast",
			"model":             "Qwen4-35B-A3B",
			"mode":              "managed",
			"state":             "loaded",
			"auto_load_blocked": false,
			"shared":            true,
			"active_tasks":      0,
		},
	}

	stateJSON := func() json.RawMessage {
		raw, _ := json.Marshal(map[string]any{
			"engines":        engines,
			"endpoints":      endpoints,
			"network_models": networkModels,
			"agents":         agents,
		})
		return raw
	}

	demoTelemetry := map[string]any{
		"tokens_per_sec":     248.4,
		"avg_tokens_per_sec": 214.2,
		"ttft_ms":            180,
		"cache_hit_percent":  94.2,
		"calls":              5,
		"prompt_tokens":      138400,
		"cached_tokens":      130370,
		"output_tokens":      4420,
		"context_used":       18400,
		"context_capacity":   40960,
		"breakdown": map[string]any{
			"tools":     7200,
			"assistant": 4800,
			"skills":    2600,
			"system":    2100,
			"user":      1700,
		},
		"steps": []map[string]any{
			{"step": 1, "action": "read_task", "tokens_per_sec": 192.0, "ttft_ms": 420, "prompt_tokens": 6200, "cached_tokens": 4100, "output_tokens": 340, "cache_hit_percent": 66.1},
			{"step": 2, "action": "read_file", "tokens_per_sec": 224.5, "ttft_ms": 165, "prompt_tokens": 18900, "cached_tokens": 17800, "output_tokens": 610, "cache_hit_percent": 94.2},
			{"step": 3, "action": "edit_file", "tokens_per_sec": 238.1, "ttft_ms": 150, "prompt_tokens": 31200, "cached_tokens": 29900, "output_tokens": 1120, "cache_hit_percent": 95.8},
			{"step": 4, "action": "run_command", "tokens_per_sec": 241.0, "ttft_ms": 140, "prompt_tokens": 38900, "cached_tokens": 37400, "output_tokens": 890, "cache_hit_percent": 96.1},
			{"step": 5, "action": "Ответ модели", "tokens_per_sec": 248.4, "ttft_ms": 180, "prompt_tokens": 43200, "cached_tokens": 41170, "output_tokens": 1460, "cache_hit_percent": 95.3},
		},
	}
	demoTask := map[string]any{
		"id":           "task-local-demo",
		"title":        "Оптимизация контроллера игрока",
		"agent":        "local",
		"state":        "done",
		"folder":       "/Users/demo/Kotel",
		"model":        "la-dev",
		"ran_model":    "Qwen4-35B-A3B",
		"created_at":   "2026-12-10T11:40:00Z",
		"updated_at":   "2026-12-10T11:42:15Z",
		"finished_at":  "2026-12-10T11:42:15Z",
		"can_continue": true,
		"context_window": map[string]any{
			"used_tokens":     18400,
			"capacity_tokens": 40960,
		},
		"usage": map[string]any{
			"input_tokens":      138400,
			"cache_read_tokens": 130370,
			"output_tokens":     4420,
		},
		"telemetry": demoTelemetry,
	}

	call := func(_ context.Context, req control.Request) (control.Response, error) {
		switch req.Cmd {
		case "status":
			return control.Response{OK: true, Status: &control.Status{TasksEnabled: true, CLILaunch: "enabled", Version: "1.0.32-dev"}}, nil
		case "overview", "window-view":
			raw, _ := json.Marshal(map[string]any{
				"computer": "MacBook-Pro",
				"project":  "Kotel",
				"projects": []map[string]any{{"name": "Kotel", "folder": "/Users/demo/Kotel"}},
				"agents": []map[string]any{
					{"agent": "claude", "provider": "claude", "cli": "/usr/local/bin/claude", "profile": "worker", "models": []string{"claude-sonnet-5-5[effort=medium]"}},
					{"agent": "codex", "provider": "codex", "cli": "/usr/local/bin/codex", "profile": "worker", "models": []string{"gpt-6.2-sol[effort=medium]"}},
					{"agent": "local", "provider": "local", "cli": "local-worker", "profile": "worker", "models": []string{"la-dev", "la-rev", "la-mac"}},
				},
				"tasks": []any{demoTask},
			})
			return control.Response{OK: true, Overview: raw}, nil
		case "task-feed":
			raw, _ := json.Marshal(map[string]any{
				"task": demoTask,
				"items": []map[string]any{
					{"id": "m1", "kind": "owner", "text": "Проверь PlayerController.cs и убери лишние аллокации в Update().", "created_at": "2026-12-10T11:40:00Z"},
					{"id": "m2", "kind": "report", "text": "Убрал выделение массивов в Update(), закэшировал буфер RaycastHit и прогнал тесты сборки — всё зелёное.", "created_at": "2026-12-10T11:42:15Z"},
				},
			})
			return control.Response{OK: true, Overview: raw}, nil
		case "usage-stats":
			raw, _ := json.Marshal(map[string]any{
				"since":   "2026-12-04T00:00:00Z",
				"project": "Kotel",
				"total": map[string]any{
					"tasks":         42,
					"tokens":        12800000,
					"input_tokens":  12215000,
					"cached_tokens": 11580000,
					"output_tokens": 585000,
				},
				"days": []map[string]any{
					{"day": "2026-12-04", "tasks": 4, "tokens": 920000, "input_tokens": 880000, "cached_tokens": 820000, "output_tokens": 40000},
					{"day": "2026-12-05", "tasks": 5, "tokens": 1140000, "input_tokens": 1090000, "cached_tokens": 1020000, "output_tokens": 50000},
					{"day": "2026-12-06", "tasks": 6, "tokens": 1820000, "input_tokens": 1740000, "cached_tokens": 1650000, "output_tokens": 80000},
					{"day": "2026-12-07", "tasks": 6, "tokens": 1760000, "input_tokens": 1680000, "cached_tokens": 1590000, "output_tokens": 80000},
					{"day": "2026-12-08", "tasks": 10, "tokens": 3640000, "input_tokens": 3470000, "cached_tokens": 3320000, "output_tokens": 170000},
					{"day": "2026-12-09", "tasks": 5, "tokens": 1620000, "input_tokens": 1545000, "cached_tokens": 1460000, "output_tokens": 75000},
					{"day": "2026-12-10", "tasks": 6, "tokens": 1900000, "input_tokens": 1810000, "cached_tokens": 1720000, "output_tokens": 90000},
				},
				"agents": []map[string]any{
					{"key": "local", "tasks": 19, "tokens": 5840000, "input_tokens": 5560000, "cached_tokens": 5310000, "output_tokens": 280000},
					{"key": "claude", "tasks": 14, "tokens": 4420000, "input_tokens": 4220000, "cached_tokens": 4010000, "output_tokens": 200000},
					{"key": "codex", "tasks": 9, "tokens": 2540000, "input_tokens": 2435000, "cached_tokens": 2260000, "output_tokens": 105000},
				},
				"models": []map[string]any{
					{"key": "Qwen4-35B-A3B", "tasks": 19, "tokens": 5840000, "input_tokens": 5560000, "cached_tokens": 5310000, "output_tokens": 280000},
					{"key": "claude-sonnet-5-5", "tasks": 14, "tokens": 4420000, "input_tokens": 4220000, "cached_tokens": 4010000, "output_tokens": 200000},
					{"key": "gpt-6.2-sol", "tasks": 9, "tokens": 2540000, "input_tokens": 2435000, "cached_tokens": 2260000, "output_tokens": 105000},
				},
				"computers": []map[string]any{
					{"key": "mac", "name": "MacBook-Pro", "this": true, "tasks": 24, "tokens": 7120000, "input_tokens": 6800000, "cached_tokens": 6460000, "output_tokens": 320000},
					{"key": "gpu-pc", "name": "GPU-PC", "tasks": 18, "tokens": 5680000, "input_tokens": 5415000, "cached_tokens": 5120000, "output_tokens": 265000},
				},
				"recent": []map[string]any{
					{"id": "task-local-demo", "title": "Оптимизация контроллера игрока", "project": "Kotel", "agent": "local", "model": "Qwen4-35B-A3B", "computer": "GPU-PC", "at": "2026-12-10T11:42:15Z", "tokens": 142820, "input_tokens": 138400, "cached_tokens": 130370, "output_tokens": 4420, "duration_ms": 135000},
					{"id": "task-2", "title": "Проверка сетевого прокси моделей", "project": "Kotel", "agent": "claude", "model": "claude-sonnet-5-5", "computer": "MacBook-Pro", "at": "2026-12-10T09:18:00Z", "tokens": 412000, "input_tokens": 398000, "cached_tokens": 374000, "output_tokens": 14000, "duration_ms": 210000},
				},
				"top": []map[string]any{
					{"id": "task-2", "title": "Проверка сетевого прокси моделей", "project": "Kotel", "agent": "claude", "model": "claude-sonnet-5-5", "computer": "MacBook-Pro", "at": "2026-12-10T09:18:00Z", "tokens": 412000, "input_tokens": 398000, "cached_tokens": 374000, "output_tokens": 14000, "duration_ms": 210000},
					{"id": "task-local-demo", "title": "Оптимизация контроллера игрока", "project": "Kotel", "agent": "local", "model": "Qwen4-35B-A3B", "computer": "GPU-PC", "at": "2026-12-10T11:42:15Z", "tokens": 142820, "input_tokens": 138400, "cached_tokens": 130370, "output_tokens": 4420, "duration_ms": 135000},
				},
			})
			return control.Response{OK: true, Overview: raw}, nil
		case "local-agents-state":
			return control.Response{OK: true, Overview: stateJSON()}, nil
		case "local-endpoint-probe":
			raw, _ := json.Marshal(map[string]any{
				"ok":              true,
				"selected_model":  "Qwen4-35B-A3B",
				"tool_calling_ok": true,
				"ttft_ms":         312,
				"tokens_per_sec":  254.6,
			})
			return control.Response{OK: true, Overview: raw}, nil
		case "local-endpoint-benchmark":
			raw, _ := json.Marshal(map[string]any{
				"ok":                true,
				"model":             "Qwen4-35B-A3B",
				"tool_calling_ok":   true,
				"task_passed":       true,
				"ttft_ms":           410,
				"warm_ttft_ms":      115,
				"tokens_per_sec":    268.4,
				"cache_hit_percent": 94.2,
				"task_duration_ms":  4820,
			})
			return control.Response{OK: true, Overview: raw}, nil
		case "local-engine-install":
			for _, eng := range engines {
				if eng["id"] == req.Alias {
					eng["state"] = "installed"
					eng["managed"] = true
					eng["update_available"] = false
					if eng["latest_version"] != nil {
						eng["version"] = eng["latest_version"]
					} else if eng["version"] == nil {
						eng["version"] = "latest"
					}
				}
			}
			return control.Response{OK: true, Overview: stateJSON()}, nil
		case "local-engine-uninstall":
			for _, eng := range engines {
				if eng["id"] == req.Alias {
					eng["state"] = "not_installed"
					eng["managed"] = false
					eng["update_available"] = false
				}
			}
			return control.Response{OK: true, Overview: stateJSON()}, nil
		case "local-engine-check-updates":
			for _, eng := range engines {
				if eng["id"] == "llama.cpp" && eng["state"] == "installed" {
					eng["latest_version"] = "b13200"
					eng["update_available"] = eng["version"] != "b13200"
				}
			}
			return control.Response{OK: true, Overview: stateJSON()}, nil
		case "local-model-inspect":
			raw, _ := json.Marshal(map[string]any{
				"path":           req.Alias,
				"name":           "Qwen3 4B Instruct",
				"architecture":   "qwen3",
				"context_length": 40960,
			})
			return control.Response{OK: true, Overview: raw}, nil
		case "local-model-load":
			for _, ep := range endpoints {
				if ep["id"] == req.Alias {
					ep["runtime_state"] = "loaded"
				}
			}
			return control.Response{OK: true, Overview: stateJSON()}, nil
		case "local-model-unload":
			for _, ep := range endpoints {
				if ep["id"] == req.Alias {
					ep["runtime_state"] = "unloaded"
					ep["auto_load_blocked"] = true
				}
			}
			return control.Response{OK: true, Overview: stateJSON()}, nil
		case "local-model-remote-load":
			for _, nm := range networkModels {
				nm["state"] = "loaded"
				nm["auto_load_blocked"] = false
			}
			return control.Response{OK: true, Overview: json.RawMessage(`{"ok":true,"loaded":true}`)}, nil
		case "local-model-remote-unload":
			for _, nm := range networkModels {
				nm["state"] = "unloaded"
				nm["auto_load_blocked"] = true
			}
			return control.Response{OK: true, Overview: json.RawMessage(`{"ok":true,"unloaded":true,"auto_load_blocked":true}`)}, nil
		case "local-endpoint-save", "local-endpoint-delete", "local-agent-save", "local-agent-delete":
			return control.Response{OK: true, Overview: stateJSON()}, nil
		default:
			return control.Response{OK: true, Overview: json.RawMessage(`{}`)}, nil
		}
	}

	const token = "preview-token-t455"
	srv := httptest.NewServer(nil)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	srv.Config.Handler = newDesktopHandler(host, token, call, func(context.Context) any {
		return map[string]any{"os": "darwin", "agents": []any{}}
	}, nil, Desktop{})

	// Verify GET /local-agents.js and GET /api/local-agents.
	jsResp, err := http.Get(srv.URL + "/local-agents.js")
	if err != nil {
		t.Fatalf("GET /local-agents.js: %v", err)
	}
	jsResp.Body.Close()
	if jsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /local-agents.js, got %d", jsResp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/local-agents", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	apiResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/local-agents: %v", err)
	}
	apiResp.Body.Close()
	if apiResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/local-agents, got %d", apiResp.StatusCode)
	}

	benchReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/local-endpoint-benchmark", strings.NewReader(`{"base_url":"http://127.0.0.1:8080"}`))
	benchReq.Header.Set("Authorization", "Bearer "+token)
	benchReq.Header.Set("Content-Type", "application/json")
	benchResp, err := http.DefaultClient.Do(benchReq)
	if err != nil {
		t.Fatalf("POST /api/local-endpoint-benchmark: %v", err)
	}
	benchResp.Body.Close()
	if benchResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/local-endpoint-benchmark, got %d", benchResp.StatusCode)
	}

	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/local-engine-install", `{"id":"llama.cpp"}`},
		{"/api/local-engine-check-updates", `{}`},
		{"/api/local-model-inspect", `{"path":"/tmp/Qwen3-4B.gguf"}`},
		{"/api/local-model-load", `{"id":"ep-mac"}`},
		{"/api/local-model-unload", `{"id":"ep-mac"}`},
		{"/api/local-model-remote-unload", `{"computer":"dev-gpu-pc","model_id":"ep-qwen4"}`},
		{"/api/local-model-remote-load", `{"computer":"dev-gpu-pc","model_id":"ep-qwen4"}`},
	} {
		r, _ := http.NewRequest(http.MethodPost, srv.URL+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatalf("POST %s: %v", tc.path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for POST %s, got %d", tc.path, resp.StatusCode)
		}
	}

	if waitVal := strings.TrimSpace(os.Getenv("KOTEL_UI_PREVIEW_WAIT")); waitVal != "" {
		waitSec := 90
		if n, err := strconv.Atoi(waitVal); err == nil && n > 1 {
			waitSec = n
		}
		fmt.Printf("PREVIEW_URL=http://%s/#%s\n", host, token)
		time.Sleep(time.Duration(waitSec) * time.Second)
	}
}

func TestDesktopComponentRoutes(t *testing.T) {
	for _, cmd := range []string{"cli-check-updates", "cli-update", "cli-update-status", "harness-check-updates", "harness-install", "component-cancel", "local-engine-check-updates"} {
		t.Run(cmd, func(t *testing.T) {
			const host = "127.0.0.1:1234"
			calls := 0
			h := newDesktopHandler(host, "secret", func(_ context.Context, req control.Request) (control.Response, error) {
				calls++
				if req.Cmd != cmd || (cmd != "local-engine-check-updates" && string(req.Payload) != `{"id":"fixture"}`) {
					t.Fatalf("request %+v", req)
				}
				return control.Response{OK: true, Overview: json.RawMessage(`[]`)}, nil
			}, nil, nil, Desktop{})
			for _, test := range []struct {
				method, key string
				code        int
			}{{"GET", "secret", 405}, {"POST", "wrong", 401}, {"POST", "secret", 200}} {
				req := httptest.NewRequest(test.method, "http://"+host+"/api/"+cmd, strings.NewReader(`{"id":"fixture"}`))
				req.Header.Set("Authorization", "Bearer "+test.key)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != test.code {
					t.Fatalf("response %d", w.Code)
				}
			}
			if calls != 1 {
				t.Fatal(calls)
			}
		})
	}
}

func TestLocalDownloadProgressRoute(t *testing.T) {
	for _, tc := range []struct{ suffix, action string }{{"", ""}, {"?progress=1", "progress"}, {"?progress=0", ""}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/local-agents"+tc.suffix, nil)
		serveLocalAgentRoute(w, r, func(_ context.Context, req control.Request) (control.Response, error) {
			if req.Cmd != "local-agents-state" || req.Action != tc.action {
				t.Fatalf("unexpected command: %+v", req)
			}
			return control.Response{OK: true, Overview: json.RawMessage("{}")}, nil
		})
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "\"result\":{}") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestLocalModelOrderRoute(t *testing.T) {
	const path = "/api/local-model-order"
	const payload = `{"computer":"peer","ids":["z","a"]}`
	if !isLocalAgentMutation(path) {
		t.Fatal("missing mutation route")
	}
	w := httptest.NewRecorder()
	serveLocalAgentRoute(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload)), func(_ context.Context, req control.Request) (control.Response, error) {
		if req.Cmd != "local-model-order" || string(req.Payload) != payload {
			t.Fatal(req.Cmd, string(req.Payload))
		}
		return control.Response{OK: true, Overview: json.RawMessage("{}")}, nil
	})
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"result":{}`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestOpenAISettingsDesktopOnly(t *testing.T) {
	const host = "127.0.0.1:1234"
	for _, mode := range []string{"desktop", "preview", "web"} {
		d := Desktop{}
		if mode != "web" {
			d.setupRoot = t.TempDir()
		}
		t.Setenv("KOTEL_API_KEYS_PREVIEW", "1")
		t.Run(mode, func(t *testing.T) {
			old := buildinfo.LocalDesktopPreview
			defer func() { buildinfo.LocalDesktopPreview = old }()
			buildinfo.LocalDesktopPreview = "0"
			if mode == "preview" {
				buildinfo.LocalDesktopPreview = "1"
			}
			h := newDesktopHandler(host, "fixture", func(_ context.Context, req control.Request) (control.Response, error) {
				if mode == "web" || req.Cmd != "openai-settings" || (mode == "preview" && string(req.Payload) != `{"action":"read"}`) {
					t.Fatal("unexpected settings request")
				}
				return control.Response{OK: true, Overview: json.RawMessage(`{"configured":true}`)}, nil
			}, nil, nil, d)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/", nil))
			html := w.Body.String()
			if strings.Contains(html, "/api-keys.js") != (mode != "web") || strings.Contains(html, `/api-keys.js" data-preview`) != (mode == "preview") {
				t.Fatal("wrong script mode")
			}
			if mode == "preview" {
				w = httptest.NewRecorder()
				req := httptest.NewRequest("GET", "http://"+host+"/api/api-source-status", nil)
				req.Header.Set("Authorization", "Bearer fixture")
				h.ServeHTTP(w, req)
				if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"configured":true`) {
					t.Fatal("missing saved-key status")
				}
			}
			for _, token := range []string{"wrong", "fixture"} {
				w = httptest.NewRecorder()
				req := httptest.NewRequest("POST", "http://"+host+"/api/openai-settings", strings.NewReader(`{"action":"read"}`))
				req.Header.Set("Authorization", "Bearer "+token)
				h.ServeHTTP(w, req)
				want := 401
				if token == "fixture" {
					want = 404
					if mode == "desktop" {
						want = 200
					}
				}
				if w.Code != want {
					t.Fatalf("got %d, want %d", w.Code, want)
				}
			}
		})
	}
}

func TestCLIApprovalDesktopOnly(t *testing.T) {
	const host = "127.0.0.1:1234"
	const target = "https://accounts.google.com/o/oauth2/v2/auth?state=fixture"
	prev, preview := openURLFunc, buildinfo.LocalDesktopPreview
	t.Cleanup(func() { openURLFunc = prev; buildinfo.LocalDesktopPreview = preview })
	t.Setenv("KOTEL_API_KEYS_PREVIEW", "1")
	opened := 0
	openURLFunc = func(url string) error {
		if url != target {
			t.Fatal("wrong link")
		}
		opened++
		return nil
	}
	for _, mode := range []string{"desktop", "preview", "web"} {
		d := Desktop{}
		if mode != "web" {
			d.setupRoot = t.TempDir()
		}
		buildinfo.LocalDesktopPreview = "0"
		if mode == "preview" {
			buildinfo.LocalDesktopPreview = "1"
		}
		h := newDesktopHandler(host, "fixture", func(_ context.Context, req control.Request) (control.Response, error) {
			if mode != "desktop" || req.Cmd != "cli-sign-in-dialog" {
				t.Fatal("unexpected access")
			}
			data, _ := json.Marshal(target)
			return control.Response{OK: true, Overview: data}, nil
		}, nil, nil, d)
		for _, token := range []string{"wrong", "fixture"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "http://"+host+"/api/cli-sign-in", strings.NewReader(`{"action":"open"}`))
			req.Header.Set("Authorization", "Bearer "+token)
			h.ServeHTTP(w, req)
			want := 401
			if token == "fixture" {
				want = 404
				if mode == "desktop" {
					want = 200
				}
			}
			if w.Code != want || strings.Contains(w.Body.String(), "https://") || want == 200 && w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(mode, w.Code, want)
			}
		}
	}
	if opened != 1 {
		t.Fatal("unexpected browser launches", opened)
	}
}
