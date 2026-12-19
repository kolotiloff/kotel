package core

import (
	"database/sql"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"strings"
	"testing"
)

func TestNetworkHarnessChoices(t *testing.T) {
	p := newNetPair(t)
	startRemoteLocalAgent(t, p)
	s := p.b.st
	m := broker.PresenceLocalModel{ID: "ep-mac", Model: "Qwen3", Name: "Shared", Mode: "managed", State: "loaded", ShareScope: "my_network"}
	peer := NetPeer{ID: HostPeerID, Name: "MacBook", Host: true, Age: 1, Ready: &NetReady{SharedModels: []broker.PresenceLocalModel{m}}}
	sync := func() {
		t.Helper()
		if err := s.SetNetwork(testBroker, "dev-b", []NetPeer{peer}); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	choices := NetworkHarnessChoices([]NetPeer{peer}, TeamCatalog{}, nil, []string{"pi", "pi", "unknown"})
	if len(choices) != 2 || choices[0].Agent.Harness != "kotel" || choices[1].Agent.Harness != "pi" {
		t.Fatal(choices)
	}
	id := choices[0].Agent.ID
	task, _, err := p.a.st.StartTask(StartTaskRequest{Project: "Game", OpID: "network-inference", Computer: "dev-b", Provider: "local", Model: id, Text: "inspect"})
	if err != nil {
		t.Fatal(err)
	}
	p.carry(t, true)
	mirror := p.mirror(t, task)
	snap, err := s.LocalTaskLaunchSettings(mirror.ID)
	if err != nil || snap.Endpoint.Computer != HostPeerID || snap.Endpoint.BaseURL != "" || snap.Endpoint.APIKey != "" || snap.Endpoint.Mode != localagent.EndpointModeNetworkProxy || snap.EffectiveModel() != m.Model || snap.Agent.ID != id {
		t.Fatal(snap, err)
	}
	if agents, err := s.ListLocalAgents(); err != nil || len(agents) != 1 {
		t.Fatal("binding persisted", err)
	}
	if source := s.windowModelSource(mirror.ID); source == nil || source.Name != "MacBook" || source.Model != "Shared" {
		t.Fatal(source)
	}
	rejected := func() {
		t.Helper()
		sync()
		if e := s.tx(func(tx *sql.Tx) error { _, e := buildLocalSnapshotTx(tx, id); return e }); e == nil {
			t.Fatal("stale model accepted")
		}
	}
	peer.Age = PeerFresh + 1
	rejected()
	peer.Age = 1
	for _, change := range []func(*broker.PresenceLocalModel){
		func(m *broker.PresenceLocalModel) { m.ShareScope = "team" },
		func(m *broker.PresenceLocalModel) { m.State = "unloaded"; m.AutoLoadBlocked = true },
		func(m *broker.PresenceLocalModel) { m.Model = "other" },
	} {
		other := m
		change(&other)
		peer.Ready.SharedModels[0] = other
		rejected()
	}
	m.State = "unloaded"
	peer.Ready.SharedModels[0] = m
	sync()
	if e := s.tx(func(tx *sql.Tx) error { _, e := buildLocalSnapshotTx(tx, id); return e }); e != nil {
		t.Fatal("on-demand", e)
	}
	if err := s.SaveLocalEndpoint(snap.Endpoint); err != nil {
		t.Fatal(err)
	}
	disabled := snap.Agent
	disabled.ID = "la-disabled"
	disabled.Disabled = true
	if err := s.SaveLocalAgent(disabled); err != nil {
		t.Fatal(err)
	}
	rejected()
	m.ShareScope = "team"
	team := TeamCatalog{Sources: []broker.TeamSource{{ID: "ta-" + strings.Repeat("a", 32), Name: "Studio", Models: []broker.PresenceLocalModel{m}}}}
	if c := NetworkHarnessChoices(nil, team, nil, nil); len(c) != 1 || c[0].Endpoint.Computer != team.Sources[0].ID {
		t.Fatal(c)
	}
}

func TestNetworkOnlyProjectWorker(t *testing.T) {
	p := newNetPair(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m := broker.PresenceLocalModel{ID: "ep-pc1", Model: "Qwen4", Name: "Qwen 4", Mode: "managed", State: "unloaded", ShareScope: "my_network"}
	agent := NetPeer{ID: "dev-c", Name: "PC-1", Age: 1, Ready: &NetReady{SharedModels: []broker.PresenceLocalModel{m}}}
	owner := NetPeer{ID: HostPeerID, Name: "MacBook", Host: true, Age: 1}
	worker := NetPeer{ID: "dev-b", Name: "PC-2", Age: 1, Version: "1.0.44", Ready: &NetReady{Projects: []string{"Game"}, Accept: true}, Agents: []NetAgent{{Agent: "local"}}}
	must(p.b.st.SetNetwork(testBroker, worker.ID, []NetPeer{owner, agent}))
	must(p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{worker, agent}))
	if !p.b.st.LocalWorkerMissing() {
		t.Fatal("expected a clean project computer")
	}
	opts := NetworkHarnessChoices([]NetPeer{agent}, TeamCatalog{}, nil, []string{"pi"})
	if len(opts) != 2 {
		t.Fatal("on-demand choices", len(opts))
	}
	id, _, err := p.a.st.StartTask(StartTaskRequest{Project: "Game", OpID: "third-local", Computer: worker.ID, Provider: "local", Model: opts[0].Agent.ID, Text: "inspect", Access: "full"})
	must(err)
	p.carry(t, true)
	mirror := p.mirror(t, id)
	snap, err := p.b.st.LocalTaskLaunchSettings(mirror.ID)
	must(err)
	if snap.Endpoint.Computer != agent.ID || snap.Agent.Harness != "kotel" || snap.EffectiveModel() != "Qwen4" || !mirror.FullAccess || !p.b.st.LocalWorkerMissing() {
		t.Fatal("unexpected network binding or permissions")
	}
	run := p.b.launch(t, mirror.ID, "local-worker-on-demand")
	p.b.dispose(t, run, DispositionReport, "done")
	_, err = p.b.st.FinishTaskRun(run.ID, cleanExit)
	must(err)
	reject := func(selector string) {
		t.Helper()
		if _, _, e := p.b.st.StartTask(StartTaskRequest{Project: "Game", OpID: "refused", Provider: "local", Model: selector, Text: "inspect"}); e == nil {
			t.Fatal("unavailable selector accepted")
		}
	}
	reject(opts[1].Agent.ID)
	reject("la-run-net-unknown")
	agent.Ready.SharedModels[0].AutoLoadBlocked = true
	must(p.b.st.SetNetwork(testBroker, worker.ID, []NetPeer{owner, agent}))
	reject(opts[0].Agent.ID)
}
