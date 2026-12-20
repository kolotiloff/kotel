package core

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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
		Harness:    "opencode",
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
	dev.Harness = "untrusted"
	if err := store.SaveLocalAgent(dev); err == nil {
		t.Fatal("accepted unknown harness")
	}
	dev.Harness = "kotel"
	dev.Name = "Renamed Agent"
	dev.Model = "OtherModel"
	if err := store.SaveLocalAgent(dev); err != nil {
		t.Fatal(err)
	}
	frozen, ok, err := store.TaskLocalSnapshot("task-1")
	if err != nil || !ok {
		t.Fatalf("expected frozen snapshot, ok=%v err=%v", ok, err)
	}
	if frozen.Agent.Harness != "opencode" || frozen.Agent.Name != "Qwen — разработчик" || frozen.EffectiveModel() != "Qwen4-35B-A3B" {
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
		ID:              "ep-1",
		ReasoningLevels: "low,medium,high",
		Name:            "Qwen3",
		Mode:            localagent.EndpointModeRemote,
		BaseURL:         "http://127.0.0.1:8080/v1",
		Model:           "Qwen3-4B",
		Engine:          localagent.EngineLlamaCpp,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLocalAgent(localagent.AgentConfig{
		ID:              "la-qwen3",
		ReasoningEffort: "low",
		Name:            "Qwen-3",
		EndpointID:      "ep-1",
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
	startRemoteLocalAgent(t, newNetPair(t))
}

func startRemoteLocalAgent(t *testing.T, p *netPair) (string, Task) {
	t.Helper()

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

	list, err := p.a.st.ProjectAgents("Game")
	if err != nil {
		t.Fatal(err)
	}
	computers := list["computers"].([]ComputerSummary)
	var local, remote AgentSummary
	for _, c := range computers {
		for _, a := range c.Agents {
			if a.Agent != "local" {
				continue
			}
			if c.This {
				local = a
			} else if c.Computer == "dev-b" {
				remote = a
			}
		}
	}
	if len(local.ModelOptions) == 0 || local.ModelOptions[0].Name != "Mac Coder" || local.ModelOptions[0].RuntimeModel != "Qwen3-4B" || local.ModelOptions[0].Harness != "kotel" || local.ModelOptions[0].Model != local.Models[0] {
		t.Fatalf("local options: %+v", local)
	}
	if !reflect.DeepEqual(remote.Models, peerAgents[2].Models) || len(remote.ModelOptions) != 0 {
		t.Fatalf("peer inherited sender bindings: %+v", remote)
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
	return id, mirror
}

func TestLocalTelemetryReachesOriginAndSharedChat(t *testing.T) {
	for _, layout := range []string{"legacy", "split"} {
		t.Run(layout, func(t *testing.T) {
			p := newNetPair(t)
			if layout == "split" {
				for _, side := range []*taskFixture{&p.a, &p.b} {
					root := filepath.Join(t.TempDir(), "layout")
					if err := StageProjectMigration(context.Background(), side.path, root); err != nil {
						t.Fatal(err)
					}
					st, err := openSplitStore(context.Background(), root)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { st.Close() })
					side.st = st
				}
			}
			checkLocalTelemetry(t, p)
		})
	}
}

func checkLocalTelemetry(t *testing.T, p *netPair) {
	id, mirror := startRemoteLocalAgent(t, p)
	p.carry(t, false)
	run := p.b.launch(t, mirror.ID, "local-test-session")
	worker := p.b
	if split := worker.st.split; split != nil {
		path := filepath.Join(split.root, projectMigrationFile("Game"))
		st, err := OpenTaskRunStore(context.Background(), path, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		worker.st = st
	}
	tel := localagent.TaskTelemetry{
		TokensPerSec: 80, AvgTokensPerSec: 75, TTFTMs: 90, CacheHitPercent: 50, Calls: 1, RunSteps: 1, StepLimit: 1000,
		PromptTokens: 100, CachedTokens: 50, OutputTokens: 20, ContextUsed: 120, ContextCapacity: 8192,
		Breakdown: &localagent.ContextBreakdown{Tools: 60, Assistant: 40, User: 20},
		Steps:     []localagent.StepTelemetry{{Step: 1, Action: "read_file", TokensPerSec: 80}},
	}
	check := func(st *Store, task string) {
		t.Helper()
		feed, err := st.TaskFeed(task)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(feed.Task.Telemetry, &tel) || !reflect.DeepEqual(feed.Task.ContextWindow, &ContextWindow{tel.ContextUsed, tel.ContextCapacity}) {
			t.Fatalf("inconsistent reading on %s: %+v %+v", task, feed.Task.ContextWindow, feed.Task.Telemetry)
		}
	}
	publish := func() {
		t.Helper()
		if err := worker.st.NoteTaskTelemetry(run.ID, &tel); err != nil {
			t.Fatal(err)
		}
		p.carry(t, false)
		check(p.b.st, mirror.ID)
		check(p.a.st, id)
	}
	publish()
	tasks, err := p.a.st.SharedTasks(time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.a.st.RecordSharedTaskEdits(testBroker, tasks); err != nil {
		t.Fatal(err)
	}
	read := func(known string) string {
		t.Helper()
		page, err := p.a.st.ReadSharedChat(testBroker, "dev-b", id, "", known, "")
		if err != nil {
			t.Fatal(err)
		}
		overview := tel
		overview.Steps = nil
		if page.State != "ready" || !reflect.DeepEqual(page.Telemetry, &overview) || page.ContextWindow == nil || page.ContextWindow.UsedTokens != tel.ContextUsed {
			t.Fatalf("shared overview: %s %+v %+v", page.State, page.Telemetry, page.ContextWindow)
		}
		return page.Known
	}
	known := read("")
	// Speed and cache can change without changing occupancy.
	tel.TokensPerSec = 95
	tel.CacheHitPercent = 60
	publish()
	read(known)
	// A delayed earlier reading must not overwrite either half of the snapshot.
	project, err := p.a.st.storeForTask(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := project.tx(func(tx *sql.Tx) error {
		return applyTaskContext(tx, id, contextSnapshot{Ordinal: 1, Sequence: 1, Window: &ContextWindow{1, 2}, Telemetry: &localagent.TaskTelemetry{TokensPerSec: 1}})
	}); err != nil {
		t.Fatal(err)
	}
	check(p.a.st, id)
	tel.ContextUsed = 30
	publish()
	worker.dispose(t, run, DispositionReport, "Complete")
	if _, err := p.b.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	p.carry(t, false)
	check(p.a.st, id)
	if err := p.a.st.ContinueTaskWithModel(id, "switch-local", "Next", "la-other", CheckWorkerGone); !errors.Is(err, ErrRejected) {
		t.Fatalf("changed the saved local model: %v", err)
	}
	if err := p.a.st.ContinueTask(id, "local-continue", "Next", AudienceCoordinator); err != nil {
		t.Fatal(err)
	}
	feed, err := p.a.st.TaskFeed(id)
	if err != nil || feed.Task.ContextWindow != nil || feed.Task.Telemetry != nil {
		t.Fatalf("stale reading on continue: %+v %v", feed.Task, err)
	}
}

func TestReadyModelPreservesEditsAndNeverRecreatesEndpoint(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "settings.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := localagent.EndpointConfig{ID: "model", Name: "Before", Mode: "managed", ModelPath: "file", Engine: "llama.cpp"}
	if err := s.SaveLocalEndpoint(start); err != nil {
		t.Fatal(err)
	}
	edit := start
	edit.Name = "After"
	edit.Model = "manual"
	edit.ShareScope = localagent.ShareScopeMyNetwork
	if err := s.SaveLocalEndpoint(edit); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordLocalModelReady(start, "http://localhost:4321", "file"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.LocalEndpoint(start.ID)
	if err != nil || !ok || got.Name != edit.Name || got.Model != "manual" || got.ShareScope != edit.ShareScope || got.BaseURL != "http://localhost:4321" {
		t.Fatal(got, err)
	}
	if err := s.SetLocalEndpointAutoLoadBlocked(start.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordLocalModelReady(start, "late", "file"); err == nil {
		t.Fatal("cleared newer unload request")
	}
	if err := s.DeleteLocalEndpoint(start.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordLocalModelReady(start, "late", "file"); err == nil {
		t.Fatal("published a deleted model")
	}
	if _, ok, err := s.LocalEndpoint(start.ID); err != nil || ok {
		t.Fatal("restored removed model", err)
	}
}

func TestLocalModelLevelsAndAgentSettingsAfterUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	save := func(a localagent.AgentConfig) {
		t.Helper()
		if e := s.SaveLocalAgent(a); e != nil {
			t.Fatal(e)
		}
		if e := s.SyncLocalProvider(""); e != nil {
			t.Fatal(e)
		}
	}
	choices := func(want string) {
		t.Helper()
		var got string
		if e := s.db.QueryRow(`SELECT models FROM computer_agents WHERE provider='local'`).Scan(&got); e != nil || got != want {
			t.Fatalf("want %q, got %q: %v", want, got, e)
		}
	}
	build := func(name string) (snap localagent.TaskSnapshot, err error) {
		err = s.tx(func(tx *sql.Tx) error { var e error; snap, e = buildLocalSnapshotTx(tx, name); return e })
		return
	}
	ep := localagent.EndpointConfig{ID: "ep", Name: "Base", Model: "Base", BaseURL: "http://localhost:9870/v1"}
	if err = s.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	a := localagent.AgentConfig{ID: "fast", Name: "Fast", EndpointID: ep.ID, MaxSteps: 12, StepTimeoutS: 43, Checks: "tests"}
	save(a)
	choices("fast")
	ep.ReasoningLevels = "low, high, xhigh"
	if err = s.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	a.ReasoningEffort = "high"
	save(a)
	choices("fast[effort=high]\nfast[effort=low]\nfast[effort=xhigh]")
	second := localagent.AgentConfig{ID: "refine", Name: "Refine", EndpointID: ep.ID, MaxSteps: 91, Checks: "both", ReasoningEffort: "low"}
	save(second)
	if _, err = build("fast[effort=max]"); err == nil {
		t.Fatal("unsupported override")
	}
	snap, e := build("fast[effort=xhigh]")
	if e != nil {
		t.Fatal(e)
	}
	if p := localagent.ResolveEffortProfile(snap); p.MaxSteps != 12 || p.Effort != "xhigh" || p.Checks() != "tests" {
		t.Fatal(p)
	}
	a.Disabled = true
	save(a)
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	choices("refine[effort=low]\nrefine[effort=high]\nrefine[effort=xhigh]")
	if _, err = build("fast"); err == nil {
		t.Fatal("disabled agent started")
	}
	if saved, ok, e := s.LocalAgent("fast"); e != nil || !ok || !saved.Disabled || saved.StepTimeoutS != 43 || saved.Checks != "tests" || saved.ReasoningEffort != "high" {
		t.Fatal(saved, e)
	}
	if picked, e := build(""); e != nil || picked.Agent.ID != "refine" || localagent.ResolveEffortProfile(picked).MaxSteps != 91 {
		t.Fatal(picked, e)
	}
	second.Harness = "opencode"
	save(second)
	choices("refine")
}

func TestLocalReportedLevelsProtectManualEdits(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "settings.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := localagent.EndpointConfig{ID: "served", Name: "File", Mode: "managed", ModelPath: "file.gguf", Engine: "llama.cpp", BaseURL: "http://localhost:4100"}
	if err := s.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLocalAgent(localagent.AgentConfig{ID: "a", Name: "Work", EndpointID: ep.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncLocalProvider("test-worker"); err != nil {
		t.Fatal(err)
	}
	apply := func(attempt localagent.EndpointConfig, url, want string) {
		t.Helper()
		if err := s.RecordReportedLevels(attempt, url, "low,deep_2"); err != nil {
			t.Fatal(err)
		}
		saved, ok, err := s.LocalEndpoint(ep.ID)
		if err != nil || !ok || saved.ReasoningLevels != want {
			t.Fatal(saved, err)
		}
	}
	apply(ep, "http://localhost:4200", "")
	wrong := ep
	wrong.ModelPath = "old.gguf"
	apply(wrong, ep.BaseURL, "")
	apply(ep, ep.BaseURL, "low,deep_2")
	var choices string
	if err := s.db.QueryRow("SELECT models FROM computer_agents WHERE provider='local'").Scan(&choices); err != nil || choices != "a\na[effort=low]\na[effort=deep_2]" {
		t.Fatal(choices, err)
	}
	ep.ReasoningLevels = "xhigh"
	if err := s.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	apply(ep, ep.BaseURL, "xhigh")
}

func TestModelPolicyUpgradeAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ep := localagent.EndpointConfig{ID: "ep", Name: "Managed", Mode: "managed", ModelPath: "test.gguf", AutoLoadBlocked: true}
	if err := s.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`ALTER TABLE local_endpoints DROP COLUMN load_policy; ALTER TABLE local_endpoints DROP COLUMN idle_minutes`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, ok, err := s.LocalEndpoint(ep.ID)
	if err != nil || !ok || got.LoadPolicy != localagent.LoadOnDemand || got.IdleMinutes != 5 || !got.AutoLoadBlocked {
		t.Fatal(got, err)
	}
	ep.LoadPolicy = "unexpected"
	if s.SaveLocalEndpoint(ep) == nil {
		t.Fatal("accepted unknown loading policy")
	}
	ep.LoadPolicy = localagent.LoadOnDemandIdle
	ep.AutoLoadBlocked = false
	ep.IdleMinutes = 7
	if s.SaveLocalEndpoint(ep) == nil {
		t.Fatal("accepted unsupported timeout")
	}
	for _, minutes := range []int{1, 5, 15, 30} {
		ep.IdleMinutes = minutes
		if err := s.SaveLocalEndpoint(ep); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListLocalEndpoints()
		if err != nil || len(list) != 1 || list[0].IdleTimeout() != time.Duration(minutes)*time.Minute || list[0].CanAutoLoad() {
			t.Fatal(list, err)
		}
	}
}

func TestWindowModelSourceUsesSavedNetworkBinding(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "kotel.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	snap := localagent.TaskSnapshot{
		Agent:    localagent.AgentConfig{ID: "la-1", Harness: "opencode", Name: "Custom alias"},
		Endpoint: localagent.EndpointConfig{ID: "net:pc1:ep", Mode: localagent.EndpointModeNetworkProxy, Computer: "pc1", Name: "Qwen4 (PC-1)", Model: "qwen4-v3", APIKey: "private"},
	}
	scoped := &Store{machine: store.db}
	for _, tc := range []struct {
		id, mode, computer string
		want               *WindowModelSource
	}{
		{"remote", localagent.EndpointModeNetworkProxy, "pc1", &WindowModelSource{Peer: "pc1", Name: "PC-1", Model: "Qwen4", Harness: "opencode"}},
		{"direct", localagent.EndpointModeManaged, "pc1", nil},
		{"mismatch", localagent.EndpointModeNetworkProxy, "other", nil},
	} {
		snap.Endpoint.Mode, snap.Endpoint.Computer = tc.mode, tc.computer
		if err := store.SaveTaskLocalSnapshot(tc.id, snap); err != nil {
			t.Fatal(err)
		}
		if got := scoped.windowModelSource(tc.id); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s source = %+v, want %+v", tc.id, got, tc.want)
		}
	}
	if scoped.windowModelSource("missing") != nil {
		t.Fatal("unknown source for old task")
	}
}

func TestPairedHarnessChoices(t *testing.T) {
	p := newNetPair(t)
	startRemoteLocalAgent(t, p)
	st := p.b.st
	agents, err := st.ListLocalAgents()
	if err != nil || len(agents) != 1 {
		t.Fatal(err)
	}
	base := agents[0]
	base.MaxSteps = 123
	base.StepLimitSet = true
	base.Instructions = "keep this"
	if err := st.SaveLocalAgent(base); err != nil {
		t.Fatal(err)
	}
	choices := PairedHarnessChoices([]localagent.AgentConfig{base}, []string{"pi", "pi", "unknown"})
	if len(choices) != 1 {
		t.Fatal(choices)
	}
	id := choices[0].ID
	denied := func() {
		t.Helper()
		tx, e := st.db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		if _, err := buildLocalSnapshotTx(tx, id); err == nil {
			t.Fatal("accepted unavailable choice")
		}
	}
	denied()
	ep, _, err := st.LocalEndpoint(base.EndpointID)
	if err != nil {
		t.Fatal(err)
	}
	ep.ShareScope = "my_network"
	if err := st.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	task, _, err := p.a.st.StartTask(StartTaskRequest{Project: "Game", OpID: "run-pi", Computer: "dev-b", Provider: "local", Model: id, Text: "inspect"})
	if err != nil {
		t.Fatal(err)
	}
	p.carry(t, true)
	mirror := p.mirror(t, task)
	snap, err := st.LocalTaskLaunchSettings(mirror.ID)
	if err != nil || snap.Agent.ID != id || snap.Agent.Harness != "pi" || snap.Agent.Instructions != base.Instructions || snap.Agent.MaxSteps != base.MaxSteps || !snap.Agent.StepLimitSet {
		t.Fatal(err, snap.Agent)
	}
	if agents, e := st.ListLocalAgents(); e != nil || len(agents) != 1 || agents[0].Harness != "" {
		t.Fatal("changed stored agents")
	}
	base.ReadOnly = true
	if err := st.SaveLocalAgent(base); err != nil {
		t.Fatal(err)
	}
	denied()
	base.ReadOnly = false
	if err := st.SaveLocalAgent(base); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveLocalAgent(localagent.AgentConfig{ID: "blocked", Name: "Blocked", EndpointID: ep.ID, Harness: "pi", Disabled: true}); err != nil {
		t.Fatal(err)
	}
	denied()
}
