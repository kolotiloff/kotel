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
			"name":        "qwen4_fast (NInfer)",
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

	call := func(_ context.Context, req control.Request) (control.Response, error) {
		switch req.Cmd {
		case "status":
			return control.Response{OK: true, Status: &control.Status{TasksEnabled: true, CLILaunch: "enabled", Version: "1.0.32-dev"}}, nil
		case "overview":
			raw, _ := json.Marshal(map[string]any{
				"computer": "MacBook-Pro",
				"projects": []map[string]any{{"name": "Kotel", "folder": "/Users/demo/Kotel"}},
				"agents": []map[string]any{
					{"provider": "claude", "cli": "/usr/local/bin/claude", "profile": "worker", "models": []string{"claude-sonnet-5-5[effort=medium]"}},
					{"provider": "codex", "cli": "/usr/local/bin/codex", "profile": "worker", "models": []string{"gpt-6.2-sol[effort=medium]"}},
					{"provider": "local", "cli": "local-worker", "profile": "worker", "models": []string{"la-dev", "la-rev", "la-mac"}},
				},
				"tasks": []any{},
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
