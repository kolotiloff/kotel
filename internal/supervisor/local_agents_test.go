package supervisor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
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
