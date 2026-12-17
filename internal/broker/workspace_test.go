package broker

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkspaceHintsBoundToNetwork(t *testing.T) {
	n := Network{BrokerID: "broker", Self: "self"}
	p := Peer{ID: "work", Version: "1.0.43-preview.307", Computer: "pc", Ready: &PresenceReady{Accept: true}, Agents: []PresenceAgent{{Agent: "codex", Authenticated: true}, {Agent: "cursor"}, {Agent: "claude", Authenticated: true}}}
	s := Service{member: &Connection{BrokerID: n.BrokerID, DeviceID: n.Self}, workspaceSkip: time.Now().Add(time.Minute)}
	h := workspaceHint{WorkspaceSupport{Version: p.Version, Providers: []string{"codex", "cursor"}}, n, p.Computer, time.Now().Add(time.Minute)}
	s.workspaceHints = map[string]workspaceHint{p.ID: h}
	got := p
	s.applyWorkspaceHint(&got)
	if !got.Ready.WorkspaceTools || !got.Agents[0].SplitWorkspace || got.Agents[1].SplitWorkspace || got.Agents[2].SplitWorkspace || p.Agents[0].SplitWorkspace || p.Ready.WorkspaceTools {
		t.Fatal("wrong grants or mutated original")
	}
	for _, mutate := range []func(*workspaceHint){func(h *workspaceHint) { h.expires = time.Now() }, func(h *workspaceHint) { h.network.Self = "other" }, func(h *workspaceHint) { h.computer = "another" }, func(h *workspaceHint) { h.Version = "old" }} {
		bad := h
		mutate(&bad)
		s.workspaceHints[p.ID] = bad
		got = p
		s.applyWorkspaceHint(&got)
		if got.Ready.WorkspaceTools {
			t.Fatal("stale grant accepted")
		}
	}
}

func TestWorkspaceHarnessCompatibility(t *testing.T) {
	host := newService(t, t.TempDir())
	if err := host.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	code, err := host.Invite(host.Status().Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	member := newService(t, t.TempDir())
	if err := member.Connect(ctx(t), code.Code, "Laptop"); err != nil {
		t.Fatal(err)
	}
	original := Presence{
		Version: "1.0.43-preview.312", Ready: &PresenceReady{Accept: true, WorkspaceTools: true},
		LocalModels: []PresenceLocalModel{{ID: "model", Name: "Model", ContextWindow: 262144, MemoryMode: "vram"}},
		LocalAgents: []PresenceLocalAgent{
			{ID: "one", Name: "A", Harness: "kotel"}, {ID: "two", Name: "B", Harness: "pi"}, {ID: "three", Name: "C", Harness: "codex-cli"},
		},
		Agents: []PresenceAgent{{Agent: "codex", Authenticated: true, SplitWorkspace: true}},
	}
	member.SetPresence(func() (Presence, error) { return original, nil })
	var attempts atomic.Int32
	t.Cleanup(func() { olderHost = nil })
	olderHost = func(p Presence) bool {
		attempts.Add(1)
		return p.Ready.WorkspaceTools || p.LocalAgents[1].Harness != "" || p.LocalAgents[2].Harness != ""
	}
	for i := 0; i < 2; i++ {
		attempts.Store(0)
		member.ReportPresence(ctx(t))
		peers := host.Status().Peers
		if len(peers) != 1 || !member.Status().Member.Reachable || i == 1 && attempts.Load() != 1 {
			t.Fatal("failed to cache downgrade", attempts.Load())
		}
		p := peers[0]
		if !reflect.DeepEqual(original.LocalModels, p.LocalModels) || p.LocalAgents[0].Harness != "kotel" || p.LocalAgents[1].Harness != "" || p.LocalAgents[2].Harness != "" || original.LocalAgents[1].Harness != "pi" {
			t.Fatal("incorrect downgrade")
		}
		n := Network{BrokerID: "broker", Self: "second"}
		s := Service{member: &Connection{BrokerID: n.BrokerID, DeviceID: n.Self}, workspaceSkip: time.Now().Add(time.Minute)}
		support := original.WorkspaceSupport()
		support.Harnesses["absent"] = "codex-cli"
		support.Harnesses["one"] = "pi"
		s.workspaceHints = map[string]workspaceHint{p.ID: {support, n, p.Computer, time.Now().Add(time.Minute)}}
		got := p
		s.applyWorkspaceHint(&got)
		if !reflect.DeepEqual(got.LocalAgents, original.LocalAgents) || !got.Agents[0].SplitWorkspace || p.LocalAgents[1].Harness != "" {
			t.Fatal("paired metadata changed the advertised inventory")
		}
	}
}

func TestWorkspaceHarnessMetadataWithoutCloud(t *testing.T) {
	n := Network{BrokerID: "broker", Self: "self"}
	s := Service{member: &Connection{BrokerID: n.BrokerID, DeviceID: n.Self}, extendedHarnessSkip: time.Now().Add(time.Minute)}
	p := Peer{ID: "work", Version: "1.0.43-preview.328", Computer: "pc", Ready: &PresenceReady{Accept: true}, Agents: []PresenceAgent{{Agent: "codex", Authenticated: true}}, LocalAgents: []PresenceLocalAgent{{ID: "one"}, {ID: "two"}}}
	support := WorkspaceSupport{Version: p.Version, Providers: []string{"codex"}, Harnesses: map[string]string{"one": "pi", "two": "codex-cli"}}
	s.workspaceHints = map[string]workspaceHint{p.ID: {support, n, p.Computer, time.Now().Add(time.Minute)}}
	if !s.LegacyWorkspaceRoster() {
		t.Fatal("missing legacy harness discovery")
	}
	s.applyWorkspaceHint(&p)
	if p.Ready.WorkspaceTools || p.Agents[0].SplitWorkspace || p.LocalAgents[0].Harness != "pi" || p.LocalAgents[1].Harness != "codex-cli" {
		t.Fatal("local inventory and cloud grants must be independent")
	}
}
