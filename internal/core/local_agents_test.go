package core

import (
	"path/filepath"
	"reflect"
	"strings"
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

func TestSyncLocalProviderNewlineModelsAndRepair(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "kotel.sqlite")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLocalEndpoint(localagent.EndpointConfig{
		ID:      "ep-1",
		Name:    "Qwen3",
		Mode:    localagent.EndpointModeRemote,
		BaseURL: "http://127.0.0.1:8080/v1",
		Model:   "Qwen3-4B",
		Engine:  localagent.EngineLlamaCpp,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLocalAgent(localagent.AgentConfig{
		ID:         "la-qwen3",
		Name:       "Qwen-3",
		EndpointID: "ep-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SyncLocalProvider("local-worker"); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := store.db.QueryRow(`SELECT models FROM computer_agents WHERE provider='local'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, ",") {
		t.Fatalf("expected newline-separated models, got commas: %q", raw)
	}
	got := splitModels(raw)
	want := []string{"la-qwen3[effort=low]", "la-qwen3[effort=medium]", "la-qwen3[effort=high]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %v, want %v", got, want)
	}

	// Simulate legacy comma-separated row written by v1.0.33/v1.0.34 and reopen store.
	if _, err := store.db.Exec(`UPDATE computer_agents SET models=? WHERE provider='local'`, strings.Join(want, ",")); err != nil {
		t.Fatal(err)
	}
	store.Close()

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := reopened.db.QueryRow(`SELECT models FROM computer_agents WHERE provider='local'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if got := splitModels(raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("repaired models = %v, want %v (raw=%q)", got, want, raw)
	}
}

func TestRemoteStartTaskLocalProviderSkipsSenderModelList(t *testing.T) {
	p := newNetPair(t)

	// Peer B has its own local endpoint and local agent la-pc1, and runs a release
	// version where usesCoordinatorModels(peer.Version) is true.
	if err := p.b.st.SaveLocalEndpoint(localagent.EndpointConfig{
		ID:      "ep-pc1",
		Name:    "Qwen-PC1",
		Mode:    localagent.EndpointModeRemote,
		BaseURL: "http://127.0.0.1:18080/v1",
		Model:   "Qwen4-35B",
		Engine:  localagent.EngineLlamaCpp,
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.b.st.SaveLocalAgent(localagent.AgentConfig{
		ID:         "la-pc1",
		Name:       "PC1 Coder",
		EndpointID: "ep-pc1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.b.st.SyncLocalProvider("local-worker"); err != nil {
		t.Fatal(err)
	}

	// Peer A (sender) has a different local agent (la-mac) and does NOT know la-pc1.
	if err := p.a.st.SaveLocalEndpoint(localagent.EndpointConfig{
		ID:      "ep-mac",
		Name:    "Qwen-Mac",
		Mode:    localagent.EndpointModeRemote,
		BaseURL: "http://127.0.0.1:18081/v1",
		Model:   "Qwen3-4B",
		Engine:  localagent.EngineLlamaCpp,
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.a.st.SaveLocalAgent(localagent.AgentConfig{
		ID:         "la-mac",
		Name:       "Mac Coder",
		EndpointID: "ep-mac",
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.a.st.SyncLocalProvider("local-worker"); err != nil {
		t.Fatal(err)
	}

	peerAgents := []NetAgent{{Agent: "claude"}, {Agent: "codex"}, {Agent: "local", Models: []string{"la-pc1[effort=low]", "la-pc1[effort=medium]", "la-pc1[effort=high]"}}}
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "PC-1", Version: "1.0.36", Age: 1, Agents: peerAgents}}); err != nil {
		t.Fatal(err)
	}
	if err := p.b.st.SetNetwork(testBroker, "dev-b", []NetPeer{{ID: HostPeerID, Name: "Mac", Version: "1.0.36", Host: true, Age: 1, Agents: []NetAgent{{Agent: "local"}}}}); err != nil {
		t.Fatal(err)
	}

	id, created, err := p.a.st.StartTask(StartTaskRequest{
		Project:  "Game",
		OpID:     "op-remote-local-1",
		Computer: "dev-b",
		Provider: "local",
		Model:    "la-pc1[effort=medium]",
		Text:     "Run on PC-1 local model",
	})
	if err != nil || !created {
		t.Fatalf("remote StartTask for provider=local failed: created=%v err=%v", created, err)
	}

	p.carry(t, true)
	mirror := p.mirror(t, id)
	if mirror.Provider != "local" {
		t.Fatalf("mirror provider = %q, want local", mirror.Provider)
	}
	snap, ok, err := p.b.st.TaskLocalSnapshot(mirror.ID)
	if err != nil || !ok {
		t.Fatalf("TaskLocalSnapshot on receiver missing: ok=%v err=%v", ok, err)
	}
	if snap.Agent.ID != "la-pc1" || snap.Endpoint.ID != "ep-pc1" {
		t.Fatalf("unexpected receiver snapshot: %+v", snap)
	}
}
