package core

import (
	"path/filepath"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestLocalEndpointsAgentsAndImmutableTaskSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "kotel.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ep := localagent.EndpointConfig{
		ID:                "ep-gpu-4090",
		Name:              "GPU-PC NInfer",
		BaseURL:           "https://gpu.example.com/v1/",
		APIKey:            "secret",
		Model:             "Qwen4-35B-A3B",
		Engine:            localagent.EngineQwen4Fast,
		ContextWindow:     131072,
		MemoryMode:        localagent.MemoryVRAMRAM,
		SharedWithNetwork: true,
		Computer:          "gpu-pc",
	}
	if err := store.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}

	dev := localagent.AgentConfig{
		ID:         "qwen-dev",
		Name:       "Qwen — разработчик",
		EndpointID: ep.ID,
		Effort:     localagent.EffortHigh,
	}
	rev := localagent.AgentConfig{
		ID:         "qwen-reviewer",
		Name:       "Qwen — ревьюер",
		EndpointID: ep.ID,
		ReadOnly:   true,
		Effort:     localagent.EffortMedium,
	}
	if err := store.SaveLocalAgent(dev); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLocalAgent(rev); err != nil {
		t.Fatal(err)
	}

	agents, err := store.ListLocalAgents()
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 2 {
		t.Fatalf("expected 2 named local agents on one endpoint, got %d", len(agents))
	}

	snap, err := store.BuildLocalSnapshot(dev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.EffectiveModel() != "Qwen4-35B-A3B" || snap.Endpoint.BaseURL != "https://gpu.example.com/v1" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// Create a dummy project + task row to verify frozen snapshot immutability.
	if _, err := store.db.Exec(`INSERT INTO projects (name, created_at) VALUES ('demo', '2026-12-10T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO tasks (id, project, op_id, computer, provider, cli_path, environment, profile, folder, title, text, state, created_at, updated_at) VALUES ('task-1', 'demo', 'op-1', 'win-pc', 'local', 'kotel', '', 'worker', '/proj', 'T', 'Fix bug', 'queued', '2026-12-10T00:00:00Z', '2026-12-10T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveTaskLocalSnapshot("task-1", snap); err != nil {
		t.Fatal(err)
	}

	// Mutate agent name & model after task creation; frozen snapshot must stay unchanged.
	dev.Name = "Renamed Agent"
	dev.Model = "OtherModel"
	if err := store.SaveLocalAgent(dev); err != nil {
		t.Fatal(err)
	}
	frozen, ok, err := store.TaskLocalSnapshot("task-1")
	if err != nil || !ok {
		t.Fatalf("expected frozen snapshot, ok=%v err=%v", ok, err)
	}
	if frozen.Agent.Name != "Qwen — разработчик" || frozen.EffectiveModel() != "Qwen4-35B-A3B" {
		t.Fatalf("snapshot mutated unexpectedly: %+v", frozen)
	}
}
