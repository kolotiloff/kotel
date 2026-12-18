package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/broker"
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
	beforeAgent := sup.localModelsFingerprint()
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

	if sup.localModelsFingerprint() == beforeAgent {
		t.Fatal("agent change did not invalidate the model picker")
	}

	// 3. Presence advertises both named local agents.
	pres, err := sup.presence()
	if err != nil {
		t.Fatalf("presence: %v", err)
	}
	if len(pres.LocalAgents) != 2 {
		t.Fatalf("expected 2 Presence.LocalAgents, got %+v", pres.LocalAgents)
	}

	if len(pres.LocalModels) != 1 || pres.LocalAgents[0].Harness != "kotel" || pres.LocalModels[0].MemoryMode != "" || pres.LocalModels[0].ContextWindow != 65536 {
		t.Fatal("expected built-in harness, saved API context and no guessed placement")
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
	_, _, err = sup.prepareManagedLocalTask(context.Background(), taskID)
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
	_, _, err = sup.prepareManagedLocalTask(context.Background(), taskID)
	if err == nil || !strings.Contains(err.Error(), unloadedManagedModelMsg) {
		t.Fatalf("expected friendly error when auto-load fails, got %v", err)
	}

	// 3. Loaded runtime => returns live BaseURL and updates TaskLocalSnapshot instead of stale port.
	sup.localRT.mu.Lock()
	sup.localRT.procs = map[string]*managedEngineProc{
		"ep-managed-blocked": {
			endpointID:  "ep-managed-blocked",
			state:       "loaded",
			baseURL:     "http://127.0.0.1:54321",
			idleTimeout: time.Minute,
			idleSince:   time.Now().Add(-time.Hour),
		},
	}
	sup.localRT.mu.Unlock()

	// A queued task already needs the model, even before its worker can pin it.
	sup.unloadIdleModels(time.Now())
	if _, ok := sup.localRT.procs["ep-managed-blocked"]; !ok {
		t.Fatal("idle check evicted a queued task's model")
	}

	// The runtime can publish its new port before the task resumes.
	live, ok, err := store.LocalEndpoint("ep-managed-blocked")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := store.RecordLocalModelReady(live, "http://127.0.0.1:54321", "demo"); err != nil {
		t.Fatal(err)
	}
	liveURL, release, err := sup.prepareManagedLocalTask(context.Background(), taskID)
	if err != nil {
		t.Fatalf("prepareManagedLocalTask loaded: %v", err)
	}
	defer release()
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

func TestLocalSettingsFormKeepsUneditedValues(t *testing.T) {
	root := t.TempDir()
	st, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{root: root, store: st}
	ep := localagent.EndpointConfig{ID: "local", Name: "Before", Mode: "managed", Engine: "llama.cpp", EnginePath: "/custom", ModelPath: "/model", AutoLoadBlocked: true, ContextWindow: 4096}
	if err := st.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLocalEndpoint(json.RawMessage(`{"id":"local","name":"After","mode":"managed","engine":"llama.cpp","model_path":"/model"}`)); err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.LocalEndpoint(ep.ID)
	if err != nil || !ok || got.Name != "After" || got.EnginePath != ep.EnginePath || !got.AutoLoadBlocked || got.ContextWindow != ep.ContextWindow {
		t.Errorf("lost endpoint settings %+v, %v", got, err)
	}
	ag := localagent.AgentConfig{ID: "agent", EndpointID: ep.ID, Name: "Before", Model: "override", Effort: "high", ReadOnly: true, Instructions: "testing", MaxSteps: 68, StepTimeoutS: 87}
	if err := st.SaveLocalAgent(ag); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLocalAgent(json.RawMessage(`{"id":"agent","name":"After","endpoint_id":"local","harness":"kotel","instructions":""}`)); err != nil {
		t.Fatal(err)
	}
	ag.Name, ag.Instructions = "After", ""
	if updated, ok, err := st.LocalAgent(ag.ID); err != nil || !ok || updated != ag {
		t.Errorf("lost agent settings %+v, %v", updated, err)
	}
}
func TestNetworkBenchmarkResolvesServedModel(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("incorrect loopback auth")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/proxy/peer/ep/v1/models":
			fmt.Fprint(w, `{"data":[{"id":"served"}]}`)
		case "/proxy/peer/ep/v1/chat/completions":
			var req localagent.ChatRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model != "served" || req.ReasoningEffort != "high" {
				t.Error(req.Model, req.ReasoningEffort, err)
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer proxy.Close()
	s := &Supervisor{modelProxy: modelProxyState{srv: proxy.Config, baseURL: proxy.URL, token: "fixture"}}
	trial := benchmarks.TrialInput{Participant: benchmarks.Participant{RemotePeer: "peer", RemoteModel: "saved", ContextCap: 8192, Model: "ep[effort=high]", Engine: localagent.EngineQwen4Fast}, Prompt: "check", Workspace: t.TempDir()}
	for _, judge := range []bool{false, true} {
		trial.Judge = judge
		out := s.executeLocalBenchmarkTrial(context.Background(), trial)
		if !judge && out.ContextWindow != trial.Participant.ContextCap {
			t.Errorf("context = %d", out.ContextWindow)
		}
		if out.Err != nil || out.Reply != "ok" {
			t.Fatal(judge, out.Err, out.Reply)
		}
	}
}

func TestLocalEndpointKeepsKeyOnlyAtSameAddress(t *testing.T) {
	root := t.TempDir()
	st, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{root: root, store: st}
	ep := localagent.EndpointConfig{ID: "x", Name: "x", Mode: "remote", BaseURL: "http://localhost:4040/v1", APIKey: "fixture"}
	if err := st.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"http://localhost:4040/v1/", "http://localhost:4041/v1"} {
		checked, _, _ := s.resolveEndpointForCheck(localagent.EndpointConfig{ID: "x", BaseURL: url})
		keep := strings.HasSuffix(url, "/")
		if (checked.APIKey != "") != keep {
			t.Fatal("unexpected probe key transfer")
		}
		raw, _ := json.Marshal(localagent.EndpointConfig{ID: "x", Name: "x", BaseURL: url})
		if _, err := s.SaveLocalEndpoint(raw); err != nil {
			t.Fatal(err)
		}
		got, ok, err := st.LocalEndpoint("x")
		if err != nil || !ok || (got.APIKey != "") != keep {
			t.Fatal("unexpected key retention", err)
		}
	}
}
func TestInterruptedRunDetailedReport(t *testing.T) {
	s := &Supervisor{root: t.TempDir()}
	store, _, err := s.ensureBenchmarks()
	if err != nil {
		t.Fatal(err)
	}
	defer s.closeBenchmarks()
	run, err := store.CreateRun(benchmarks.Run{Status: "running", Participants: []benchmarks.Participant{{ID: "a"}}, Benchmarks: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.BenchmarksRunReport(run.ID)
	if err != nil || v.(benchmarks.Run).Status != "interrupted" {
		t.Fatal(v, err)
	}
	if saved, ok, err := store.GetRun(run.ID); err != nil || !ok || saved.Status != "running" {
		t.Fatal("history mutated", err)
	}
}

func TestLocalOfflineToggleKeepsSharedConfiguration(t *testing.T) {
	root := t.TempDir()
	st, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{root: root, store: st}
	ep := localagent.EndpointConfig{ID: "net:peer:ep", Name: "Network model", Mode: localagent.EndpointModeNetworkProxy, Computer: "peer", Model: "served", Engine: "llama.cpp", ReasoningLevels: "deep_2,high"}
	if err := st.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	ag := localagent.AgentConfig{ID: "agent", Name: "Shared", EndpointID: ep.ID, ReasoningEffort: "deep_2", MaxSteps: 15, Checks: "diff", ReadOnly: true}
	if err := st.SaveLocalAgent(ag); err != nil {
		t.Fatal(err)
	}
	for _, disabled := range []bool{true, false} {
		raw, _ := json.Marshal(map[string]any{"id": ag.ID, "disabled": disabled})
		state, err := s.SaveLocalAgent(raw)
		if err != nil {
			t.Fatal(err)
		}
		view := state.(LocalAgentsStateView)
		if len(view.Endpoints) != 0 || len(view.NetworkModels) != 0 || len(view.SavedBindings) != 1 || view.SavedBindings[0].Name != ep.Name || view.SavedBindings[0].ReasoningLevels != ep.ReasoningLevels {
			t.Fatal(view.SavedBindings)
		}
		got, ok, err := st.LocalAgent(ag.ID)
		if err != nil || !ok || got.Disabled != disabled || got.ReasoningEffort != "deep_2" || !got.ReadOnly || got.MaxSteps != 15 {
			t.Fatal(got, err)
		}
		saved, ok, err := st.LocalEndpoint(ep.ID)
		if err != nil || !ok || saved.Model != ep.Model || saved.Engine != ep.Engine || saved.ReasoningLevels != ep.ReasoningLevels {
			t.Fatal(saved, err)
		}
	}
}
func TestLocalBenchmarkNativeOptionsAndReplay(t *testing.T) {
	root := t.TempDir()
	st, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{root: root, store: st}
	requests := make(chan string, 4)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/models":
			fmt.Fprint(w, `{"data":[{"id":"served"}]}`)
		case "/chat/completions":
			var req localagent.ChatRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				return
			}
			for _, m := range req.Messages {
				if strings.Contains(m.Content, "private-role") {
					t.Error("instructions entered comparison")
				}
			}
			select {
			case requests <- req.ReasoningEffort:
			default:
				t.Error("unexpected extra turns")
			}
			if len(req.Messages) == 2 {
				fmt.Fprint(w, `{"choices":[{"message":{"tool_calls":[{"id":"w","type":"function","function":{"name":"write_file","arguments":"{\"path\":\"answer.json\",\"content\":\"{}\"}"}}]},"finish_reason":"tool_calls"}]}`)
				return
			}
			t.Error("requested another turn after a completed submission")
			http.Error(w, "unexpected model turn", http.StatusBadRequest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer proxy.Close()
	ep := localagent.EndpointConfig{ID: "model", Name: "Base", BaseURL: proxy.URL, Model: "served"}
	if err := st.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	a := localagent.AgentConfig{ID: "short", EndpointID: ep.ID, Name: "One", MaxSteps: 7, StepTimeoutS: 16, Checks: "diff", Instructions: "private-role"}
	if err := st.SaveLocalAgent(a); err != nil {
		t.Fatal(err)
	}
	trial := func(p benchmarks.Participant, want string) {
		t.Helper()
		dir := t.TempDir()
		out := s.executeLocalBenchmarkTrial(context.Background(), benchmarks.TrialInput{Participant: p, Prompt: "test", Workspace: dir})
		data, err := os.ReadFile(filepath.Join(dir, "answer.json"))
		if out.Err != nil || out.Reply != "" || out.Steps != 1 || err != nil || string(data) != "{}" {
			t.Fatal(out.Err, out.Reply, out.Steps, err)
		}
		if len(requests) != 1 || <-requests != want {
			t.Errorf("incorrect effort for %s, wanted %s", p.ID, want)
		}
	}
	computer, _ := st.LocalComputer()
	basis := "builtin:" + computer + ":model:"
	old := "local:" + computer + ":model:high"
	index := indexBenchmarkParticipants(s.benchmarkParticipants(false))
	if _, ok := index[old]; ok {
		t.Fatal("legacy effort shown in picker")
	}
	one := index[basis+"short:"]
	if one.Work == nil || one.Work.MaxSteps != 7 || one.Choice.Level != "" {
		t.Fatal(one)
	}
	trial(one, "")
	ep.ReasoningLevels = "low,deep_2"
	if err := st.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	manual := indexBenchmarkParticipants(s.benchmarkParticipants(false))
	for _, level := range []string{"low", "deep_2"} {
		if c := manual[basis+"short:"+level].Choice; c == nil || !c.Additional {
			t.Fatal("automatically selected a level without an explicit preference", level)
		}
	}
	a.ReasoningEffort = "deep_2"
	if err := st.SaveLocalAgent(a); err != nil {
		t.Fatal(err)
	}
	a.ID = "other"
	a.Name = "Two"
	a.MaxSteps = 33
	if err := st.SaveLocalAgent(a); err != nil {
		t.Fatal(err)
	}
	a.ID = "disabled"
	a.Disabled = true
	if err := st.SaveLocalAgent(a); err != nil {
		t.Fatal(err)
	}
	index = indexBenchmarkParticipants(s.benchmarkParticipants(true))
	if _, ok := index[basis+"disabled:low"]; ok {
		t.Fatal("disabled agent shown")
	}
	p := index[basis+"short:deep_2"]
	if p.Work == nil || p.Work.MaxSteps != 7 || p.Work.Checks != "diff" || p.Work.StepTimeoutS != 16 || p.Choice.Additional || !index[basis+"short:low"].Choice.Additional || index[basis+"other:low"].Work.MaxSteps != 33 {
		t.Fatal(p)
	}
	trial(p, "deep_2")
	trial(index[old], "high")
}

func putEngineFixture(t *testing.T, root, engine, bin string) {
	t.Helper()
	dir := filepath.Join(root, "engines", engine)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, exeNames(bin)[0]), []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestLocalModelDetailsAcrossPairedComputers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	putEngineFixture(t, b.root, "llama-cpp", "llama-server")
	ep := localagent.EndpointConfig{ID: "m", Name: "Test", Mode: "managed", Engine: "llama.cpp", ModelPath: "/fixture/private.gguf", MemoryMode: "vram+kv-ram", ShareScope: "my_network"}
	if err := b.store.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	if err := b.store.SaveLocalAgent(localagent.AgentConfig{ID: "a", Name: "Review", EndpointID: "m", Harness: "opencode"}); err != nil {
		t.Fatal(err)
	}
	b.server.ReportPresence(ctx)
	peers := a.server.Status().Peers
	if len(peers) != 1 || len(peers[0].LocalAgents) != 1 || peers[0].LocalAgents[0].Harness != "opencode" {
		t.Fatal("missing agent details on the host")
	}
	models, err := a.ListNetworkLocalModels("Target")
	if err != nil || len(models) != 1 || models[0].MemoryMode != ep.MemoryMode || models[0].ContextWindow != localagent.DefaultContextWindow || !reflect.DeepEqual(models[0].AgentIDs, []string{"a"}) {
		t.Fatal(models, err)
	}
	want := []NetworkLocalModelAgent{{ID: "a", Name: "Review", Harness: "opencode", HarnessName: "OpenCode"}}
	if !reflect.DeepEqual(models[0].Agents, want) {
		t.Fatal(models[0].Agents)
	}
	if local, err := b.ListNetworkLocalModels("self"); err != nil || len(local) != 1 || local[0].MemoryMode != ep.MemoryMode || !reflect.DeepEqual(local[0].Agents, want) {
		t.Fatal(local, err)
	}
	before := a.localModelsFingerprint()
	ep.MemoryMode = "ram"
	if err := b.store.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	b.server.ReportPresence(ctx)
	if a.localModelsFingerprint() == before {
		t.Fatal("placement change did not refresh the roster")
	}

	if view := b.endpointToView(ep); view.ContextWindow != 0 || view.EffectiveContext != localagent.DefaultContextWindow {
		t.Fatal("auto context must stay editable as auto")
	}
	before = a.localModelsFingerprint()
	ep.ContextWindow = 65536
	if err := b.store.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	b.server.ReportPresence(ctx)
	models, err = a.ListNetworkLocalModels("Target")
	if err != nil || len(models) != 1 || models[0].ContextWindow != 65536 || a.localModelsFingerprint() == before {
		t.Fatal("configured context did not refresh", err)
	}

	binding := "net:" + peers[0].ID + ":m"
	if err := a.store.SaveLocalEndpoint(localagent.EndpointConfig{ID: binding, Name: "Test", Mode: "network_proxy"}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveLocalAgent(localagent.AgentConfig{ID: "proxy", Name: "Proxy", EndpointID: binding}); err != nil {
		t.Fatal(err)
	}
	a.server.ReportPresence(ctx)
	b.server.ReportPresence(ctx)
	host := b.server.Status().Peers
	if len(host) != 1 || len(host[0].LocalModels) != 0 || len(host[0].LocalAgents) != 1 || host[0].LocalAgents[0].NetworkEndpoint != binding {
		t.Fatal("network binding must refer to the host without duplicating its model")
	}
	if modelContextWindow(localagent.EndpointConfig{Mode: "remote"}) != 0 {
		t.Fatal("API context without a configured size must remain unknown")
	}
	for _, engine := range []string{"ollama", "strata"} {
		ep.Engine = engine
		if modelPlacement(ep) != "" {
			t.Fatal("unexpected placement", engine)
		}
	}
}

func TestLoopbackModelGatewaySource(t *testing.T) {
	transport := httptest.NewRecorder()
	writeModelProxyResponse(transport, nil, &url.Error{Op: "Post", URL: "https://private.invalid/path", Err: io.EOF})
	if transport.Code != 502 || transport.Header().Get(localagent.ModelGatewayHeader) != "transport" || transport.Header().Get(localagent.ModelGatewayReasonHeader) != "interrupted" || strings.Contains(transport.Body.String(), "private") {
		t.Fatal(transport)
	}
	for code, source := range map[int]string{200: "", 502: "upstream", 503: ""} {
		origin := httptest.NewRecorder()
		origin.Header().Set(localagent.ModelGatewayHeader, "transport")
		origin.Header().Set(localagent.ModelGatewayReasonHeader, "untrusted")
		origin.WriteHeader(code)
		origin.WriteString("payload")
		got := httptest.NewRecorder()
		writeModelProxyResponse(got, origin.Result(), nil)
		if got.Code != code || got.Header().Get(localagent.ModelGatewayHeader) != source || got.Header().Get(localagent.ModelGatewayReasonHeader) != "" || got.Body.String() != "payload" {
			t.Fatal(got)
		}
	}
}

func TestModelProxyFailureOmitsAddress(t *testing.T) {
	for cause, want := range map[error][2]string{
		io.EOF:                           {"interrupted", "Соединение с удалённой моделью прервано"},
		syscall.ECONNRESET:               {"interrupted", "Соединение с удалённой моделью прервано"},
		context.DeadlineExceeded:         {"timeout", "context deadline exceeded"},
		context.Canceled:                 {"canceled", "context canceled"},
		broker.ErrNetworkChanged:         {"network-changed", "Сеть Котла изменилась"},
		broker.ErrUntrusted:              {"untrusted", "Не удалось подтвердить подлинность сервера"},
		fmt.Errorf("private diagnostic"): {"", "Модель недоступна по сети"},
	} {
		err := &url.Error{Op: "Post", URL: "https://private.invalid/v1/models/proxy/private", Err: cause}
		if reason, message := modelProxyFailure(err); reason != want[0] || message != want[1] {
			t.Errorf("got %q %q want %q", reason, message, want)
		}
	}
}

func TestLocalModelInventoryOrder(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, dbName)
	st, err := core.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	sup := &Supervisor{root: root, store: st}
	save := func(id, name string) {
		t.Helper()
		if err := st.SaveLocalEndpoint(localagent.EndpointConfig{ID: id, Name: name, Model: id, BaseURL: "http://localhost:8080"}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...string) {
		t.Helper()
		var got []string
		for _, ep := range sup.buildPresenceLocalModels() {
			got = append(got, ep.ID)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("presence %v, want %v", got, want)
		}
	}
	save("z", "Z")
	save("a", "A")
	save("b", "B")
	check("z", "a", "b")
	for _, invalid := range []string{`{"ids":["a","a","b"]}`, `{"ids":["z","a"]}`, `{"ids":["a","b","z"],"computer":"missing"}`} {
		if _, err := sup.OrderLocalModels(json.RawMessage(invalid)); err == nil {
			t.Fatal(invalid)
		}
	}
	check("z", "a", "b")
	if _, err := sup.OrderLocalModels(json.RawMessage(`{"ids":["b","z","a"]}`)); err != nil {
		t.Fatal(err)
	}
	save("b", "Updated")
	save("c", "First by name")
	if err := st.SaveModelOrder("peer", []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = core.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sup.store = st
	check("b", "z", "a", "c")
	ranks, err := st.PeerModelRanks()
	if err != nil {
		t.Fatal(err)
	}
	models := []NetworkLocalModel{{ID: "z"}, {ID: "b"}, {ID: "c"}, {ID: "a"}}
	orderNetworkModels(models, ranks["peer"])
	for i, want := range []string{"a", "b", "z", "c"} {
		if models[i].ID != want {
			t.Fatal(models)
		}
	}
	if err := st.DeleteLocalEndpoint("z"); err != nil {
		t.Fatal(err)
	}
	check("b", "a", "c")
}

func TestLocalModelOrderAcrossPairedComputers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	viewer, owner := pairedModelComputers(t, ctx)
	putEngineFixture(t, owner.root, "llama-cpp", "llama-server")
	for _, id := range []string{"z", "a", "b"} {
		if err := owner.store.SaveLocalEndpoint(localagent.EndpointConfig{ID: id, Name: id, Mode: "managed", Engine: "llama.cpp", ModelPath: "/fixture/" + id + ".gguf", ShareScope: "my_network"}); err != nil {
			t.Fatal(err)
		}
	}
	owner.server.ReportPresence(ctx)
	check := func(want string) string {
		t.Helper()
		models, err := viewer.ListNetworkLocalModels("Target")
		if err != nil || len(models) != 3 || models[0].ID+models[1].ID+models[2].ID != want {
			t.Fatal(models, err)
		}
		return models[0].Computer
	}
	id := check("zab")
	if _, err := owner.OrderLocalModels(json.RawMessage(`{"ids":["b","z","a"]}`)); err != nil {
		t.Fatal(err)
	}
	owner.server.ReportPresence(ctx)
	check("bza")
	if _, err := viewer.OrderLocalModels(json.RawMessage(fmt.Sprintf(`{"computer":%q,"ids":["a","b","z"]}`, id))); err != nil {
		t.Fatal(err)
	}
	owner.server.ReportPresence(ctx)
	check("abz")
	if got := owner.buildPresenceLocalModels(); len(got) != 3 || got[0].ID != "b" || got[1].ID != "z" || got[2].ID != "a" {
		t.Fatal(got)
	}
}

func TestModelAgentNamesPreserveOrderAndMissingDetails(t *testing.T) {
	got := modelAgentDetails([]string{"legacy", "z", "a", "p"}, map[string]NetworkLocalModelAgent{
		"z": {Name: "Default", Harness: "kotel"}, "a": {Name: "Alternate", Harness: "other"}, "p": {Name: "Pi", Harness: "pi"},
	})
	want := []NetworkLocalModelAgent{{ID: "legacy"}, {ID: "z", Name: "Default", Harness: "kotel", HarnessName: "Kotel Harness"}, {ID: "a", Name: "Alternate", Harness: "other"}, {ID: "p", Name: "Pi", Harness: "pi", HarnessName: "Pi"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestFirstModelEngineInventory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("PATH", root)
	db, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Supervisor{root: root, store: db}
	if _, err := s.SaveLocalEndpoint(json.RawMessage(`{"id":"model","name":"First","mode":"managed","engine":"llama.cpp","model_path":"first.gguf","model":"first","share_scope":"all"}`)); err != nil {
		t.Fatal(err)
	}
	check := func(available, bound bool) {
		t.Helper()
		state, err := s.LocalAgentsState()
		if err != nil {
			t.Fatal(err)
		}
		view := state.(LocalAgentsStateView)
		if len(view.Endpoints) != 1 || view.Endpoints[0].EngineMissing == available || (len(view.Agents) > 0) != bound {
			t.Fatal(view.Endpoints, view.Agents)
		}
		p, err := s.presence()
		if err != nil {
			t.Fatal(err)
		}
		if (len(p.LocalModels) > 0) != available || (len(p.LocalAgents) > 0) != (available && bound) {
			t.Fatal(p.LocalModels, p.LocalAgents)
		}
		for _, a := range p.Agents {
			if a.Agent == "local" && (len(a.Models) > 0) != (available && bound) {
				t.Fatal(a.Models)
			}
		}
		models, err := s.ListNetworkLocalModels("self")
		if err != nil || (len(models) > 0) != available {
			t.Fatal(models, err)
		}
		found := false
		for _, item := range s.benchmarkParticipants(false) {
			if item.Local && item.Model == "model" {
				found = true
			}
		}
		if found != available {
			t.Fatal("benchmark visibility", found)
		}
	}
	check(false, false)
	putEngineFixture(t, root, "qwen4-fast", "ninfer-serve")
	check(false, false)
	putEngineFixture(t, root, "llama-cpp", "llama-server")
	check(true, false)
	if _, err := s.SaveLocalAgent(json.RawMessage(`{"id":"la-first","name":"First","endpoint_id":"model","harness":"kotel"}`)); err != nil {
		t.Fatal(err)
	}
	check(true, true)
	before := s.localModelsFingerprint()
	if _, err := s.UninstallLocalEngine("llama.cpp"); err != nil {
		t.Fatal(err)
	}
	if before == s.localModelsFingerprint() {
		t.Fatal("removal did not invalidate picker")
	}
	check(false, true)
	putEngineFixture(t, root, "llama-cpp", "llama-server")
	check(true, true)
}
