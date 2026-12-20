package core

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
)

func simulatePersonalProviders(t *testing.T) {
	native := cloudaccess.NativeProviders
	cloudaccess.NativeProviders = nil
	t.Cleanup(func() { cloudaccess.NativeProviders = native })
	previous := cloudaccess.PersonalSplitProviders
	cloudaccess.PersonalSplitProviders = []string{"codex", "cursor", "claude"}
	t.Cleanup(func() { cloudaccess.PersonalSplitProviders = previous })
}

func TestAgentHostSplitWorkspace(t *testing.T) {
	simulatePersonalProviders(t)
	f := newTaskFixture(t)
	if err := f.st.RemoveComputerAgent("codex"); err != nil {
		t.Fatal(err)
	}
	if shared, err := f.st.ShareCodex(); shared || err != nil {
		t.Fatal("sharing must start off", err)
	}
	const model = "gpt-6.2-sol[effort=medium]"
	p := NetPeer{ID: "pc-1", Name: "Agent PC", Age: 1, Ready: &NetReady{Accept: true}, Agents: []NetAgent{{Agent: "codex", Models: []string{model}, Authenticated: true}}}
	syncPeer := func() {
		t.Helper()
		if err := f.st.SetNetwork("broker", "mac", []NetPeer{p}); err != nil {
			t.Fatal(err)
		}
	}
	req := StartTaskRequest{OpID: "split", Project: "Game", Text: "Read the file", Provider: "codex", AgentComputer: p.ID, Model: model, ByOwner: true, Access: "full"}
	refuse := func(q StartTaskRequest) {
		t.Helper()
		if _, new, err := f.st.StartTask(q); new || !errors.Is(err, ErrRejected) {
			t.Fatalf("expected rejection, got %v", err)
		}
	}
	syncPeer()
	refuse(req)
	p.Agents[0].SplitWorkspace = true
	p.Agents[0].Authenticated = false
	syncPeer()
	refuse(req)
	p.Agents[0].Authenticated = true
	p.Age = PeerFresh + 1
	syncPeer()
	refuse(req)
	p.Age = 1
	syncPeer()
	// The roster derives reconnecting from a missing, previously live peer.
	if err := f.st.SetNetwork("broker", "mac", nil); err != nil {
		t.Fatal(err)
	}
	gone, err := f.st.NetPeers()
	if err != nil || len(gone) != 1 || !gone[0].Reconnecting {
		t.Fatal("missing peer not retained", err)
	}
	refuse(req)
	syncPeer()
	p.Agents[0].Limit = &AgentLimit{State: "exhausted", ResetsAt: "2099-01-01T00:00:00Z"}
	syncPeer()
	refuse(req)
	p.Agents[0].Limit = nil
	syncPeer()
	wrong := req
	wrong.Computer = p.ID
	refuse(wrong)
	wrong = req
	wrong.Model = "other"
	refuse(wrong)
	id, created, err := f.st.StartTask(req)
	if err != nil || !created {
		t.Fatal(id, err)
	}
	if repeat, created, err := f.st.StartTask(req); err != nil || created || repeat != id {
		t.Fatal("duplicate", err)
	}
	wrong = req
	wrong.AgentComputer = ""
	refuse(wrong)
	task, err := f.st.TaskByID(id)
	if err != nil || task.Folder != f.folder || task.AgentHost() != p.ID || task.Provider != "codex" || task.FullAccess {
		t.Fatalf("unexpected project or permissions %v %v", task, err)
	}
	feed, err := f.st.TaskFeed(id)
	if err != nil || feed.Task.AgentComputer != p.ID || feed.Task.Remote != nil {
		t.Fatal("missing host or wrong workspace", err)
	}
	snap, err := f.st.LocalTaskLaunchSettings(id)
	if err != nil || snap.Endpoint.Computer != p.ID || snap.Endpoint.BaseURL != "" || snap.EffectiveModel() != model || snap.Endpoint.APIKey != "" {
		t.Fatal("invalid frozen binding", err)
	}
	run := f.launch(t, id, "local-test-split")
	f.dispose(t, run, DispositionReport, "Read complete")
	if _, err := f.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.st.ContinueFromWindow(id, "next", "Verify again", TaskContinuation{Access: "standard"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	resumed, err := f.st.TaskByID(id)
	if err != nil || resumed.AgentHost() != p.ID || resumed.Model != model || resumed.SessionID != "local-test-split" {
		t.Fatal("lost account on continuation", err)
	}
	if runs, err := f.st.NextTaskRunIntents(10); err != nil || len(runs) != 1 {
		t.Fatal("duplicate continuation", err)
	}
	if state, err := f.st.CancelTask(id); err != nil || state != "cancelled" {
		t.Fatal("unable to cancel", err)
	}
	if runs, err := f.st.NextTaskRunIntents(10); err != nil || len(runs) != 0 {
		t.Fatal("cancelled task still queued", err)
	}
}

func TestAgentHostRemoteProject(t *testing.T) {
	simulatePersonalProviders(t)
	p := newNetPair(t)
	const model = "gpt-6.2-sol[effort=medium]"
	w := NetPeer{ID: "dev-b", Name: "Project PC", Age: 1, Version: "1.0.43-preview.305", Ready: &NetReady{Accept: true, Projects: []string{"Game"}}}
	a := NetPeer{ID: "host", Name: "Agent Mac", Host: true, Age: 1, Version: w.Version, Ready: &NetReady{Accept: true}, Agents: []NetAgent{{Agent: "codex", Models: []string{model}, Authenticated: true, SplitWorkspace: true}}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.a.st.SetNetwork(testBroker, "host", []NetPeer{w}))
	must(p.b.st.SetNetwork(testBroker, "dev-b", []NetPeer{a}))
	must(p.a.st.SetShareCodex(true))
	must(p.b.st.SetNetFullAccess(false))
	req := StartTaskRequest{Attachments: []TaskAttachment{{Path: "fixture.txt", Data: []byte("split task")}}, Project: "Game", OpID: "split", Provider: "codex", Model: model, Computer: w.ID, AgentComputer: a.ID, Text: "Inspect the project", Access: "full", Lock: "fixture"}
	if _, _, err := p.a.st.StartTask(req); !errors.Is(err, ErrRejected) {
		t.Fatal("old workspace must reject the start", err)
	}
	w.Ready.WorkspaceTools = true
	must(p.a.st.SetNetwork(testBroker, "host", []NetPeer{w}))
	id, _, err := p.a.st.StartTask(req)
	must(err)
	deliveries := p.carry(t, true)
	if len(deliveries) != 1 {
		t.Fatal("missing start")
	}
	must(p.b.st.ApplyNet(testBroker, deliveries[0]))
	p.carry(t, false)
	mirror := p.mirror(t, id)
	if mirror.Folder != p.b.folder || mirror.FullAccess || mirror.AgentHost() != a.ID || mirror.Computer == a.ID {
		t.Fatal("wrong route", mirror)
	}
	origin, err := p.a.st.TaskByID(id)
	must(err)
	if origin.AgentHost() != a.ID || origin.Computer != w.ID {
		t.Fatal("origin lost explicit agent")
	}
	if _, fresh, err := p.a.st.StartTask(req); fresh || err != nil {
		t.Fatal("replay", err)
	}
	run := p.b.launch(t, mirror.ID, "local-split")
	brief, err := p.b.st.ReadTask(run.ID, run.Receipt, true)
	must(err)
	if len(brief.Attachments) != 1 || string(brief.Attachments[0].Data) != "split task" {
		t.Fatal("missing project attachment")
	}
	if _, err := p.b.st.ReadTask(run.ID, "wrong", true); err == nil {
		t.Fatal("attachment accessible outside run")
	}
	p.b.dispose(t, run, DispositionReport, "Done")
	_, err = p.b.st.FinishTaskRun(run.ID, cleanExit)
	must(err)
	p.carry(t, false)
	if err := p.a.st.ContinueTaskWithModel(id, "switch", "Next", "gpt-6-luna[effort=high]", CheckWorkerGone); !errors.Is(err, ErrRejected) {
		t.Fatalf("changed a remote agent binding: %v", err)
	}
	for range 2 {
		must(p.a.st.ContinueTaskWithModel(id, "keep", "Next", "", CheckWorkerGone))
	}
	p.carry(t, true)
	resumed, err := p.b.st.TaskByID(mirror.ID)
	must(err)
	if resumed.AgentHost() != a.ID || resumed.Model != model || resumed.SessionID != "local-split" || resumed.State != "running" {
		t.Fatal("lost remote agent on continuation", resumed)
	}
}

func TestAgentHostWorkspacePolicyAtLaunch(t *testing.T) {
	simulatePersonalProviders(t)
	for _, revoke := range []bool{false, true} {
		f := newTaskFixture(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(f.st.RemoveComputerAgent("codex"))
		must(f.st.SetComputerAgent("local", filepath.Join(filepath.Dir(f.path), exeName("agent")), "", "worker"))
		const model = "gpt-6.2-sol[effort=medium]"
		peer := NetPeer{ID: "pc", Name: "Agent", Age: 1, Ready: &NetReady{Accept: true}, Agents: []NetAgent{{Agent: "codex", Authenticated: true, Models: []string{model}, SplitWorkspace: true}}}
		must(f.st.SetNetwork("broker", "mac", []NetPeer{peer}))
		id, _, err := f.st.StartTask(StartTaskRequest{OpID: "split", Project: "Game", Text: "check", AgentComputer: peer.ID, Provider: "codex", Model: model, Access: "full", ByOwner: true})
		must(err)
		if revoke {
			must(f.st.SetAgentFullAccess("local", false))
		}
		f.launch(t, id, "local-policy")
		task, err := f.st.TaskByID(id)
		must(err)
		if task.FullAccess == revoke {
			t.Fatal("worker ignored current project permission", revoke)
		}
		must(f.st.SetShareCodex(true))
		must(f.st.SetNetwork("next", "other", nil))
		shared, err := f.st.ShareCodex()
		must(err)
		if shared {
			t.Fatal("sharing followed a network change")
		}
	}
}

func TestAgentHostGrantsIndependent(t *testing.T) {
	simulatePersonalProviders(t)
	f := newTaskFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.st.SetNetwork("alpha", "mac", nil))
	providers := []string{"cursor", "codex", "claude"}
	if !errors.Is(f.st.SetShareWorkspaceAgents([]string{"codex", "antigravity"}, true), ErrRejected) {
		t.Fatal("unsupported split provider")
	}
	if !errors.Is(f.st.SetShareWorkspaceAgents([]string{"codex", "local"}, true), ErrRejected) {
		t.Fatal("accepted non-cloud provider")
	}
	if shared, err := f.st.ShareWorkspaceAgent("codex"); err != nil || shared {
		t.Fatal("failed batch left a partial grant", err)
	}
	for i, p := range providers {
		must(f.st.SetShareWorkspaceAgent(p, true))
		for j, other := range providers {
			shared, err := f.st.ShareWorkspaceAgent(other)
			if err != nil || shared != (j <= i) {
				t.Fatal(p, other, err)
			}
		}
	}
	if !errors.Is(f.st.SetShareWorkspaceAgent("local", true), ErrRejected) {
		t.Fatal("non-cloud grant")
	}
	must(f.st.SetNetwork("beta", "mac", nil))
	for _, p := range providers {
		shared, err := f.st.ShareWorkspaceAgent(p)
		if err != nil || shared {
			t.Fatal(p, err)
		}
	}
}

func TestAgentHostThreeComputers(t *testing.T) {
	p := newNetPair(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const model = "gpt-6.2-sol[effort=medium]"
	w := NetPeer{ID: "dev-b", Name: "Project", Age: 1, Version: "1.0.44", Ready: &NetReady{Accept: true, Projects: []string{"Game"}, WorkspaceTools: true, NativeTools: true}}
	agent := NetPeer{ID: "dev-c", Name: "Agent", Age: 1, Version: w.Version, Ready: &NetReady{Accept: true, WorkspaceTools: true, NativeTools: true}, Agents: []NetAgent{{Agent: "codex", Models: []string{model}, Authenticated: true, SplitWorkspace: true}}}
	must(p.b.st.RemoveComputerAgent("codex"))
	must(p.b.st.SetNetwork(testBroker, w.ID, []NetPeer{{ID: HostPeerID, Name: "Owner", Host: true, Age: 1}, agent}))
	req := StartTaskRequest{Project: "Game", OpID: "third", Provider: "codex", Computer: w.ID, AgentComputer: agent.ID, Model: model, Text: "Inspect the project"}
	w.Ready.NativeTools = false
	must(p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{w, agent}))
	if _, _, err := p.a.st.StartTask(req); err == nil {
		t.Fatal("legacy project accepted a native agent")
	}
	w.Ready.NativeTools = true
	must(p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{w, agent}))
	id, _, err := p.a.st.StartTask(req)
	must(err)
	p.carry(t, true)
	p.carry(t, false)
	mirror := p.mirror(t, id)
	if mirror.AgentHost() != agent.ID || mirror.Folder != p.b.folder || mirror.OpenAIHost() != "" {
		t.Fatal("wrong execution route")
	}
}
