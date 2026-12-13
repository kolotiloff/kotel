package supervisor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// The test binary only answers readiness checks. No inference or model
// installation is involved.
func runIdleEngineFixture(args []string) int {
	for i, arg := range args {
		if arg == "--port" && i+1 < len(args) {
			_ = http.ListenAndServe("127.0.0.1:"+args[i+1], http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			break
		}
	}
	return 1
}

func idleFixtureEndpoint(t *testing.T) localagent.EndpointConfig {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "fixture.gguf")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KOTEL_IDLE_FIXTURE", file)
	return localagent.EndpointConfig{ID: "idle", Name: "Idle test", ModelPath: file, EnginePath: exe, Mode: "managed", Engine: "llama.cpp", LoadPolicy: localagent.LoadManual}
}

func TestModelLoadPoliciesAndIdleRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := core.Open(filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Supervisor{root: dir, store: store}
	defer s.ShutdownLocalModels()
	ep := idleFixtureEndpoint(t)
	if err := store.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	current := func() localagent.EndpointConfig {
		t.Helper()
		saved, ok, err := store.LocalEndpoint(ep.ID)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		return saved
	}
	expect := func(state string, blocked bool) {
		t.Helper()
		saved := current()
		if rt := s.LocalModelRuntime(saved); rt.State != state || saved.AutoLoadBlocked != blocked {
			t.Fatalf("want %s, manual stop %t, got %+v", state, blocked, rt)
		}
	}
	use := func() func() {
		t.Helper()
		url, release, err := s.acquireManagedModel(ctx, current(), 10*time.Second)
		if err != nil || url == "" || release == nil {
			t.Fatal(url, err)
		}
		return release
	}
	unavailable := func() {
		t.Helper()
		if _, _, err := s.acquireManagedModel(ctx, current(), 10*time.Second); err == nil {
			t.Fatal("unexpected autoload")
		}
		if p := s.buildPresenceLocalModels(); len(p) != 1 || !p[0].AutoLoadBlocked {
			t.Fatal("advertised autoload", p)
		}
		if p := s.discoverBenchmarkParticipants(); len(p) == 0 || p[0].Available {
			t.Fatal("unloaded model available", p)
		}
	}
	save := func(policy string, minutes int) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"id": ep.ID, "load_policy": policy, "idle_minutes": minutes})
		value, err := s.SaveLocalEndpoint(body)
		if err != nil {
			t.Fatal(err)
		}
		v := value.(LocalAgentsStateView).Endpoints[0]
		if v.LoadPolicy != policy || v.IdleMinutes != minutes {
			t.Fatal(v)
		}
	}
	unavailable()
	if _, err := s.LoadLocalModel(ctx, ep.ID); err != nil {
		t.Fatal(err)
	}
	use()()
	s.unloadIdleModels(time.Now().Add(time.Hour))
	expect("loaded", false)
	save(localagent.LoadOnDemandIdle, 1)
	releaseA, releaseB := use(), use()
	releaseA()
	s.unloadIdleModels(time.Now().Add(time.Hour))
	expect("loaded", false)
	releaseB()
	s.unloadIdleModels(time.Now().Add(50 * time.Second))
	expect("loaded", false)
	s.unloadIdleModels(time.Now().Add(time.Minute))
	expect("unloaded", false)
	if p := s.buildPresenceLocalModels(); len(p) != 1 || p[0].AutoLoadBlocked {
		t.Fatal(p)
	}
	if p := s.discoverBenchmarkParticipants(); len(p) == 0 || !p[0].Available {
		t.Fatal("idle model hidden", p)
	}
	use()()
	expect("loaded", false)
	save(localagent.LoadOnDemand, 1)
	s.unloadIdleModels(time.Now().Add(time.Hour))
	expect("loaded", false)
	if _, err := s.UnloadLocalModel(ctx, ep.ID, false); err != nil {
		t.Fatal(err)
	}
	save(localagent.LoadOnDemandIdle, 15)
	unavailable()
	expect("unloaded", true)
	if _, err := s.LoadLocalModel(ctx, ep.ID); err != nil {
		t.Fatal(err)
	}
	expect("loaded", false)
	s.unloadIdleModels(time.Now().Add(14 * time.Minute))
	expect("loaded", false)
	s.unloadIdleModels(time.Now().Add(15 * time.Minute))
	expect("unloaded", false)
}

func TestModelIdleAcrossPairedComputers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	defer b.ShutdownLocalModels()
	ep := idleFixtureEndpoint(t)
	ep.LoadPolicy, ep.IdleMinutes, ep.ShareScope = localagent.LoadOnDemandIdle, 1, localagent.ShareScopeMyNetwork
	if err := b.store.SaveLocalEndpoint(ep); err != nil {
		t.Fatal(err)
	}
	sender, _ := a.server.Network()
	target, _ := b.server.Network()
	request := func(want int) {
		t.Helper()
		done := make(chan struct{})
		go func() {
			defer close(done)
			job, found, err := b.server.PollModelProxyJob(ctx, target)
			if err == nil && found {
				b.handleModelProxyJob(ctx, target, *job)
			}
		}()
		resp, err := a.server.DoModelProxy(ctx, sender, target.Self, ep.ID, http.MethodPost, "/v1/chat/completions", []byte(`{}`))
		if err != nil {
			cancel()
			<-done
			t.Fatal(err)
		}
		_, err = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		<-done
		if err != nil || resp.StatusCode != want {
			t.Fatalf("proxy status = %d, want %d, err = %v", resp.StatusCode, want, err)
		}
	}
	for i := 0; i < 2; i++ {
		request(http.StatusOK)
		if b.LocalModelRuntime(ep).State != "loaded" {
			t.Fatal("remote request did not load the model")
		}
		b.unloadIdleModels(time.Now().Add(2 * time.Minute))
		if b.LocalModelRuntime(ep).State != "unloaded" {
			t.Fatal("model stayed loaded after proxy finished")
		}
	}
	if _, err := b.UnloadLocalModel(ctx, ep.ID, false); err != nil {
		t.Fatal(err)
	}
	request(http.StatusServiceUnavailable)
}
