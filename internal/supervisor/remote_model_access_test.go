package supervisor

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func pairedModelComputers(t *testing.T, ctx context.Context) (*Supervisor, *Supervisor) {
	t.Helper()
	a, _ := netComputer(t, ctx, "sender")
	b, _ := netComputer(t, ctx, "target")
	if err := a.server.Enable(broker.ScopeLocal, freeLocalPort(t)); err != nil {
		t.Fatal(err)
	}
	invite, err := a.server.Invite(a.server.Status().Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := b.server.Connect(ctx, invite.Code, "Target"); err != nil {
		t.Fatal(err)
	}
	b.server.ReportPresence(ctx)
	a.server.ReportPresence(ctx)
	b.server.ReportPresence(ctx)
	a.networkRound(ctx)
	b.networkRound(ctx)
	return a, b
}

func pumpModelCommands(parent context.Context, a, b *Supervisor) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			a.networkRound(ctx)
			b.networkRound(ctx)
			time.Sleep(20 * time.Millisecond)
		}
	}()
	return func() { cancel(); <-done; b.bg.Wait() }
}

func TestModelAccessAcrossPairedComputers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	ep := localagent.EndpointConfig{ID: "ep", Model: "test", Name: "test", Mode: localagent.EndpointModeRemote, BaseURL: "http://localhost:1", APIKey: "fixture", ShareScope: "local", ContextWindow: 4096}
	for _, s := range []*Supervisor{a, b} {
		if err := s.store.SaveLocalEndpoint(ep); err != nil {
			t.Fatal(err)
		}
	}
	initial, _, err := b.store.LocalEndpoint(ep.ID)
	if err != nil {
		t.Fatal(err)
	}
	observe := func(want bool) {
		t.Helper()
		b.server.ReportPresence(ctx)
		a.server.ReportPresence(ctx)
		for _, p := range a.discoverBenchmarkParticipants() {
			if p.RemotePeer != "" && p.Model == ep.ID {
				if p.ContextCap != ep.ContextWindow {
					t.Fatalf("paired benchmark context %d, want %d", p.ContextCap, ep.ContextWindow)
				}
				if p.Available != want {
					t.Fatal(want, p.UnavailableReason)
				}
				return
			}
		}
		t.Fatal("peer missing from benchmark picker")
	}
	observe(false)
	stop := pumpModelCommands(ctx, a, b)
	defer stop()
	for _, scope := range []string{"my_network", "team", "all", "local"} {
		before := b.localModelsFingerprint()
		request, _ := json.Marshal(map[string]string{"computer": "Target", "model_id": "ep", "share_scope": scope})
		got, err := a.RemoteModelAccessControl(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		result := got.(LocalModelOpResult)
		if !result.OK || result.EndpointID != "ep" || result.ShareScope != scope || result.Computer == "self" || before == b.localModelsFingerprint() {
			t.Fatalf("unconfirmed change: %+v", result)
		}
		self, _, err := a.store.LocalEndpoint("ep")
		if err != nil || !reflect.DeepEqual(self, initial) {
			t.Fatal("sender changed")
		}
		changed, _, err := b.store.LocalEndpoint("ep")
		expect := initial
		expect.ShareScope, expect.SharedWithNetwork = scope, scope != localagent.ShareScopeLocal
		if err != nil || !reflect.DeepEqual(changed, expect) {
			t.Fatal("unexpected endpoint edit", err)
		}
		observe(localagent.AllowsMyNetwork(scope))
	}
}

func TestModelAccessRejectsInvalidCommands(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, _ := netComputer(t, ctx, "sender")
	for _, ep := range []localagent.EndpointConfig{
		{ID: "ep", Name: "Managed", ModelPath: "fixture.gguf", Mode: localagent.EndpointModeManaged, AutoLoadBlocked: true},
		{ID: "proxy", Name: "Proxy", Mode: localagent.EndpointModeNetworkProxy},
	} {
		if err := s.store.SaveLocalEndpoint(ep); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{
		`{"model_id":"ep","share_scope":"my_network"}`,
		`{"computer":"self","model_id":"ep","share_scope":"unknown"}`,
		`{"computer":"self","model_id":"missing","share_scope":"all"}`,
		`{"computer":"self","model_id":"proxy","share_scope":"my_network"}`,
		`{"computer":"missing","model_id":"ep","share_scope":"my_network"}`,
	} {
		if _, err := s.RemoteModelAccessControl(ctx, json.RawMessage(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	if _, err := s.RemoteModelAccessControl(ctx, json.RawMessage(`{"computer":"self","model_id":"ep","share_scope":"my_network"}`)); err != nil {
		t.Fatal(err)
	}
	if ep, _, err := s.store.LocalEndpoint("ep"); err != nil || ep.ShareScope != "my_network" || !ep.AutoLoadBlocked {
		t.Fatal("incorrect load state", err)
	}
	id, err := core.NewSessionUUID()
	if err != nil {
		t.Fatal(err)
	}
	req := remoteLocalModelMsg{Action: modelAccessAction, ID: id, EndpointID: "ep", ShareScope: "all"}
	m := broker.Message{OpID: "lmodel-req:" + id, At: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)}
	if validModelAccessRequest(m, req) {
		t.Fatal("expired command")
	}
	m.At = time.Now().UTC().Format(time.RFC3339Nano)
	req.ShareScope = "bad"
	if validModelAccessRequest(m, req) {
		t.Fatal("unknown scope")
	}
}

func TestPairedHarnessInventory(t *testing.T) {
	agents := []localagent.AgentConfig{{ID: "a", EndpointID: "q"}, {ID: "b", EndpointID: "q", Harness: "opencode"}, {ID: "c", EndpointID: "hidden"}}
	p := broker.Presence{Agents: []broker.PresenceAgent{{Agent: "local", Models: make([]string, 11)}}, LocalModels: []broker.PresenceLocalModel{{ID: "q", Model: "Qwen", ShareScope: "my_network", AgentIDs: []string{"a", "b"}}, {ID: "hidden", ShareScope: "team"}}}
	addPairedHarnesses(&p, agents, []string{"opencode", "pi", "codex-cli"})
	if len(p.Agents[0].Models) != 12 || len(p.LocalAgents) != 2 || len(p.LocalModels[0].AgentIDs) != 4 || len(p.LocalModels[1].AgentIDs) != 0 || p.LocalAgents[1].Harness != "codex-cli" || p.LocalAgents[1].ID != p.LocalModels[0].AgentIDs[3] {
		t.Fatal(p)
	}
}

func TestNetworkHarnessRoster(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ep := localagent.EndpointConfig{ID: "ep", Model: "Qwen3", Name: "Shared", Mode: localagent.EndpointModeRemote, BaseURL: "http://localhost:1", APIKey: "fixture", ShareScope: "my_network"}
	must(b.store.SaveLocalEndpoint(ep))
	must(b.store.SaveLocalAgent(localagent.AgentConfig{ID: "la-local", Name: "Own", EndpointID: ep.ID}))
	must(b.store.SyncLocalProvider("local-worker"))
	for _, scope := range []string{"my_network", "local"} {
		ep.ShareScope = scope
		must(a.store.SaveLocalEndpoint(ep))
		a.server.ReportPresence(ctx)
		b.server.ReportPresence(ctx)
		n, _ := b.server.Network()
		must(b.refreshRoster(n))
		b.server.ReportPresence(ctx)
		a.server.ReportPresence(ctx)
		targets := a.server.Status().Peers
		if len(targets) != 1 {
			t.Fatal("roster")
		}
		found := false
		for _, choice := range targets[0].LocalAgents {
			if choice.NetworkEndpoint == "net:host:ep" && choice.Model == ep.Model && choice.Harness == "kotel" {
				found = true
			}
		}
		if found != (scope == "my_network") {
			t.Fatal(scope, targets[0].LocalAgents)
		}
	}
}
