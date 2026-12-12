package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestLocalAgentsLifecyclePresenceAndTaskSnapshot(t *testing.T) {
	t.Setenv("MESSENGER_TASK_FIXTURE", "report")
	root := t.TempDir()
	dbPath := filepath.Join(root, dbName)
	store, err := core.Open(dbPath)
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	defer store.Close()

	sup := &Supervisor{root: root, store: store}

	// 1. Save an endpoint with an API key and verify key masking + preservation.
	epPayload := json.RawMessage(`{
		"id": "ep-gpu",
		"name": "RTX 4090 Qwen4",
		"base_url": "http://127.0.0.1:8080",
		"api_key": "secret-token-123",
		"model": "qwen4-35b-a3b",
		"engine": "qwen4_fast",
		"context_window": 65536,
		"memory_mode": "vram"
	}`)
	stateAny, err := sup.SaveLocalEndpoint(epPayload)
	if err != nil {
		t.Fatalf("SaveLocalEndpoint: %v", err)
	}
	state := stateAny.(LocalAgentsStateView)
	if len(state.Endpoints) != 1 || !state.Endpoints[0].HasAPIKey {
		t.Fatalf("expected 1 endpoint with HasAPIKey=true, got %+v", state.Endpoints)
	}
	// Updating without api_key preserves the stored secret.
	updatePayload := json.RawMessage(`{
		"id": "ep-gpu",
		"name": "RTX 4090 Qwen4 Updated",
		"base_url": "http://127.0.0.1:8080",
		"model": "qwen4-35b-a3b",
		"engine": "qwen4_fast"
	}`)
	if _, err := sup.SaveLocalEndpoint(updatePayload); err != nil {
		t.Fatalf("SaveLocalEndpoint update: %v", err)
	}
	storedEP, ok, err := store.LocalEndpoint("ep-gpu")
	if err != nil || !ok || storedEP.APIKey != "secret-token-123" {
		t.Fatalf("expected preserved API key, got ok=%v err=%v key=%q", ok, err, storedEP.APIKey)
	}

	// 2. Save two named local agents sharing the same endpoint.
	if _, err := sup.SaveLocalAgent(json.RawMessage(`{
		"id": "la-dev",
		"name": "Qwen разработчик",
		"endpoint_id": "ep-gpu",
		"effort": "high",
		"read_only": false
	}`)); err != nil {
		t.Fatalf("SaveLocalAgent dev: %v", err)
	}
	if _, err := sup.SaveLocalAgent(json.RawMessage(`{
		"id": "la-rev",
		"name": "Qwen ревьюер",
		"endpoint_id": "ep-gpu",
		"effort": "medium",
		"read_only": true
	}`)); err != nil {
		t.Fatalf("SaveLocalAgent rev: %v", err)
	}

	// 3. Presence advertises both named local agents.
	pres, err := sup.presence()
	if err != nil {
		t.Fatalf("presence: %v", err)
	}
	if len(pres.LocalAgents) != 2 {
		t.Fatalf("expected 2 Presence.LocalAgents, got %+v", pres.LocalAgents)
	}

	// 4. Starting a local task automatically freezes TaskLocalSnapshot.
	projDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := store.CreateProject("Demo", projDir); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	comp, err := store.ComputerID()
	if err != nil {
		t.Fatalf("ComputerID: %v", err)
	}
	taskID, _, err := store.StartTask(core.StartTaskRequest{
		OpID:     "op-local-1",
		Project:  "Demo",
		Computer: comp,
		Provider: "local",
		Model:    "la-dev",
		Text:     "Check README",
		ByOwner:  true,
	})
	if err != nil {
		t.Fatalf("StartTask local: %v", err)
	}
	snap, ok, err := store.TaskLocalSnapshot(taskID)
	if err != nil || !ok {
		t.Fatalf("TaskLocalSnapshot missing: ok=%v err=%v", ok, err)
	}
	if snap.Agent.ID != "la-dev" || snap.Agent.Effort != "high" || snap.Endpoint.Model != "qwen4-35b-a3b" {
		t.Fatalf("unexpected frozen snapshot: %+v", snap)
	}

	// 5. Renaming the agent afterwards does not mutate the frozen task snapshot.
	if _, err := sup.SaveLocalAgent(json.RawMessage(`{
		"id": "la-dev",
		"name": "Renamed Agent",
		"endpoint_id": "ep-gpu",
		"effort": "low",
		"read_only": true
	}`)); err != nil {
		t.Fatalf("SaveLocalAgent rename: %v", err)
	}
	snapAfter, ok, err := store.TaskLocalSnapshot(taskID)
	if err != nil || !ok {
		t.Fatalf("TaskLocalSnapshot after rename: ok=%v err=%v", ok, err)
	}
	if snapAfter.Agent.Name != "Qwen разработчик" || snapAfter.Agent.Effort != "high" || snapAfter.Agent.ReadOnly {
		t.Fatalf("frozen snapshot was mutated: %+v", snapAfter)
	}
}

func TestLocalManagedEndpointAndEngines(t *testing.T) {
	dir := t.TempDir()
	store, err := core.Open(filepath.Join(dir, "queue.sqlite"))
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	defer store.Close()

	sup := &Supervisor{root: dir, store: store}
	defer sup.ShutdownLocalModels()

	engines := sup.DiscoverLocalEngines()
	if len(engines) < 3 {
		t.Fatalf("expected at least 3 known engines, got %d", len(engines))
	}

	modelFile := filepath.Join(dir, "demo.gguf")
	if err := os.WriteFile(modelFile, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	rawPayload, _ := json.Marshal(map[string]any{
		"id":         "ep-managed-1",
		"name":       "Demo Local",
		"mode":       "managed",
		"model_path": modelFile,
		"engine":     "llama.cpp",
	})
	stateAny, err := sup.SaveLocalEndpoint(rawPayload)
	if err != nil {
		t.Fatalf("SaveLocalEndpoint managed: %v", err)
	}
	st := stateAny.(LocalAgentsStateView)
	if len(st.Endpoints) != 1 || st.Endpoints[0].Mode != "managed" || st.Endpoints[0].RuntimeState != "unloaded" {
		t.Fatalf("unexpected managed endpoint view: %+v", st.Endpoints)
	}

	if _, err := sup.UnloadLocalModel(context.Background(), "ep-managed-1", false); err != nil {
		t.Fatalf("UnloadLocalModel: %v", err)
	}
	ep, ok, err := store.LocalEndpoint("ep-managed-1")
	if err != nil || !ok || !ep.AutoLoadBlocked {
		t.Fatalf("expected AutoLoadBlocked=true after unload, got ok=%v blocked=%v err=%v", ok, ep.AutoLoadBlocked, err)
	}

	if liveModel := os.Getenv("KOTEL_LIVE_MODEL_PATH"); liveModel != "" {
		livePayload, _ := json.Marshal(map[string]any{
			"id":             "ep-live-qwen3",
			"name":           "Qwen3 4B Live",
			"mode":           "managed",
			"model_path":     liveModel,
			"engine":         "llama.cpp",
			"engine_path":    os.Getenv("KOTEL_LIVE_ENGINE_PATH"),
			"context_window": 16384,
			"memory_mode":    "vram",
		})
		if _, err := sup.SaveLocalEndpoint(livePayload); err != nil {
			t.Fatalf("SaveLocalEndpoint live: %v", err)
		}
		loadedAny, err := sup.LoadLocalModel(context.Background(), "ep-live-qwen3")
		if err != nil {
			t.Fatalf("LoadLocalModel live: %v", err)
		}
		loaded := loadedAny.(LocalAgentsStateView)
		var found LocalEndpointView
		for _, e := range loaded.Endpoints {
			if e.ID == "ep-live-qwen3" {
				found = e
			}
		}
		if found.RuntimeState != "loaded" || found.BaseURL == "" {
			t.Fatalf("expected loaded live endpoint with BaseURL, got %+v", found)
		}
		if _, err := sup.UnloadLocalModel(context.Background(), "ep-live-qwen3", false); err != nil {
			t.Fatalf("UnloadLocalModel live: %v", err)
		}
	}
}

func TestPrepareManagedLocalTaskFriendlyErrorAndLiveURL(t *testing.T) {
	dir := t.TempDir()
	store, err := core.Open(filepath.Join(dir, "queue.sqlite"))
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	defer store.Close()

	sup := &Supervisor{root: dir, store: store}
	defer sup.ShutdownLocalModels()

	modelFile := filepath.Join(dir, "demo.gguf")
	if err := os.WriteFile(modelFile, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLocalEndpoint(localagent.EndpointConfig{
		ID:              "ep-managed-blocked",
		Name:            "Demo Managed",
		Mode:            localagent.EndpointModeManaged,
		ModelPath:       modelFile,
		BaseURL:         "http://127.0.0.1:19999", // stale port
		Engine:          localagent.EngineLlamaCpp,
		AutoLoadBlocked: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLocalAgent(localagent.AgentConfig{
		ID:         "la-managed",
		Name:       "Managed Coder",
		EndpointID: "ep-managed-blocked",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SyncLocalProvider("local-worker"); err != nil {
		t.Fatal(err)
	}
	projDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := store.CreateProject("Demo", projDir); err != nil {
		t.Fatal(err)
	}
	comp, err := store.ComputerID()
	if err != nil {
		t.Fatal(err)
	}
	taskID, _, err := store.StartTask(core.StartTaskRequest{
		OpID:     "op-managed-1",
		Project:  "Demo",
		Computer: comp,
		Provider: "local",
		Model:    "la-managed",
		Text:     "Test task",
		ByOwner:  true,
	})
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}

	// 1. Unloaded + AutoLoadBlocked => friendly Russian error, not raw TCP dial error.
	_, err = sup.prepareManagedLocalTask(context.Background(), taskID)
	if err == nil || !strings.Contains(err.Error(), unloadedManagedModelMsg) {
		t.Fatalf("expected friendly unloaded model error, got %v", err)
	}

	// 2. Unloaded + AutoLoadBlocked=false + missing engine binary => friendly Russian error.
	if err := store.SetLocalEndpointAutoLoadBlocked("ep-managed-blocked", false); err != nil {
		t.Fatal(err)
	}
	// Point to nonexistent model file so LoadLocalModel fails deterministically without launching anything.
	if err := store.SaveLocalEndpoint(localagent.EndpointConfig{
		ID:              "ep-managed-blocked",
		Name:            "Demo Managed",
		Mode:            localagent.EndpointModeManaged,
		ModelPath:       filepath.Join(dir, "missing.gguf"),
		BaseURL:         "http://127.0.0.1:19999",
		Engine:          localagent.EngineLlamaCpp,
		AutoLoadBlocked: false,
	}); err != nil {
		t.Fatal(err)
	}
	_, err = sup.prepareManagedLocalTask(context.Background(), taskID)
	if err == nil || !strings.Contains(err.Error(), unloadedManagedModelMsg) {
		t.Fatalf("expected friendly error when auto-load fails, got %v", err)
	}

	// 3. Loaded runtime => returns live BaseURL and updates TaskLocalSnapshot instead of stale port.
	sup.localRT.mu.Lock()
	sup.localRT.procs = map[string]*managedEngineProc{
		"ep-managed-blocked": {
			endpointID: "ep-managed-blocked",
			state:      "loaded",
			baseURL:    "http://127.0.0.1:54321",
		},
	}
	sup.localRT.mu.Unlock()

	liveURL, err := sup.prepareManagedLocalTask(context.Background(), taskID)
	if err != nil {
		t.Fatalf("prepareManagedLocalTask loaded: %v", err)
	}
	if liveURL != "http://127.0.0.1:54321" {
		t.Fatalf("liveURL = %q, want http://127.0.0.1:54321", liveURL)
	}
	snap, ok, err := store.TaskLocalSnapshot(taskID)
	if err != nil || !ok {
		t.Fatalf("TaskLocalSnapshot: ok=%v err=%v", ok, err)
	}
	if snap.Endpoint.BaseURL != "http://127.0.0.1:54321" {
		t.Fatalf("snapshot BaseURL = %q, want http://127.0.0.1:54321", snap.Endpoint.BaseURL)
	}
}

func TestBenchmarkComputerNameAndStableID(t *testing.T) {
	st, err := core.Open(filepath.Join(t.TempDir(), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveLocalEndpoint(localagent.EndpointConfig{ID: "ep", Name: "Model", BaseURL: "http://localhost:8080", Model: "fixture"}); err != nil {
		t.Fatal(err)
	}
	sup := &Supervisor{store: st}
	var first string
	for _, name := range []string{"Home PC", "Office PC"} {
		if err := st.SetComputerName(name); err != nil {
			t.Fatal(err)
		}
		parts := sup.discoverBenchmarkParticipants()
		if len(parts) == 0 {
			t.Fatal("missing local participant")
		}
		for _, p := range parts {
			if p.Computer != name || !strings.Contains(p.Sub, name) {
				t.Fatalf("wrong display name: %+v", p)
			}
		}
		if first != "" && parts[0].ID != first {
			t.Fatal("rename invalidated saved participant ID")
		}
		first = parts[0].ID
	}
}
