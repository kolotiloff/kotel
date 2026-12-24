package core

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestOpenAIRouteForNewTasks(t *testing.T) {
	f := newTaskFixture(t)
	const model = "gpt-6.2-sol[effort=medium]"
	if err := f.st.SetAgentModels("codex", []string{model}); err != nil {
		t.Fatal(err)
	}
	cfg := OpenAISettings{Revision: "v1", KeyRef: "reference-only", Route: strings.Repeat("a", 32), Enabled: true, Devices: []string{"local"}, Models: []string{"gpt-6.2-sol"}}
	ids := map[string]string{}
	start := func(op, host string) {
		t.Helper()
		r := StartTaskRequest{Project: "Game", OpID: op, Text: "Check files", Provider: "codex", Model: model, ByOwner: true}
		if host != "" {
			r.Provider = "openai"
		}
		id, created, err := f.st.StartTask(r)
		if err != nil || !created {
			t.Fatal(op, err)
		}
		ids[op] = id
		task, e := f.st.TaskByID(id)
		if e != nil || task.OpenAIHost() != host {
			t.Fatal(op, task.CLI, e)
		}
		snap, found, e := f.st.TaskLocalSnapshot(id)
		if e != nil || found != (host != "") {
			t.Fatal(op, e, found)
		}
		if found && (snap.Agent.ReasoningEffort != "medium" || snap.Agent.Harness != "kotel" || snap.Endpoint.APIKey != "" || snap.Endpoint.BaseURL != "" || snap.EffectiveModel() != "gpt-6.2-sol") {
			t.Fatal(op, "bad binding", snap)
		}
	}
	start("original", "")
	if e := f.st.SetOpenAISettings("", cfg); e != nil {
		t.Fatal(e)
	}
	start("subscription-while-enabled", "")
	start("own", localagent.OpenAISelf)
	if e := f.st.SetOpenAISettings("", cfg); e == nil {
		t.Fatal("stale edit accepted")
	}
	if e := f.st.SetOpenAISettings(cfg.Revision, OpenAISettings{}); e != nil {
		t.Fatal(e)
	}
	start("off", "")
	// Opening a task after a settings change must use its original billing mode.
	for op, id := range ids {
		api := op == "own"
		feed, _, err := f.st.taskFeedHeader(id)
		if err != nil || feed.Task.OpenAIAPI != api {
			t.Fatal(op, "wrong feed mode", err)
		}
		rows, err := f.st.windowTaskRows("WHERE id=?", id)
		if err != nil || len(rows) != 1 || rows[0].OpenAIAPI != api {
			t.Fatal(op, "wrong window mode", err)
		}
	}
	// Only a real incoming assignment can select another payer.
	if err := f.st.tx(func(tx *sql.Tx) error {
		req := StartTaskRequest{Model: model, Provider: "codex", apiFrom: "host-a", apiRoute: strings.Repeat("a", 32), apiTask: "task-0123456789abcdef", apiHarness: "kotel"}
		if bindOpenAI(tx, req, &localTaskConfig{}, false) == nil {
			t.Fatal("manual request claimed sender billing")
		}
		req.apiFrom = localagent.OpenAISelf
		if bindOpenAI(tx, req, &localTaskConfig{}, true) == nil {
			t.Fatal("forged owner")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if e := f.st.SetOpenAISettings("", cfg); e != nil {
		t.Fatal(e)
	}
	cfg.Enabled, cfg.Harness = true, "pi"
	if e := f.st.SetOpenAISettings(cfg.Revision, cfg); e != nil {
		t.Fatal(e)
	}
	if _, created, err := f.st.StartTask(StartTaskRequest{Project: "Game", OpID: "restricted", Provider: "openai", Text: "Check", Model: model, Access: "standard"}); err == nil || created || !strings.Contains(err.Error(), "Kotel Harness") {
		t.Fatal("external harness accepted restricted task", err)
	}
}

func TestCoordinatorContinueKeepsOpenAIBinding(t *testing.T) {
	f := newTaskFixture(t)
	const model = "gpt-6.2-sol[effort=medium]"
	const next = "gpt-6-luna[effort=high]"
	if err := f.st.SetAgentModels("codex", []string{model, next}); err != nil {
		t.Fatal(err)
	}
	cfg := OpenAISettings{Revision: "v1", KeyRef: "reference-only", Route: strings.Repeat("a", 32), Enabled: true, Devices: []string{"local"}, Models: []string{"gpt-6.2-sol", "gpt-6-luna"}}
	if err := f.st.SetOpenAISettings("", cfg); err != nil {
		t.Fatal(err)
	}
	id, _, err := f.st.StartTask(StartTaskRequest{Project: "Game", OpID: "api", Text: "Check", Provider: "openai", Model: model})
	if err != nil {
		t.Fatal(err)
	}
	run := f.launch(t, id, "local-test-api")
	f.dispose(t, run, DispositionReport, "Done")
	if _, err := f.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	for _, selection := range []string{model, next} {
		if err := f.st.ContinueTaskWithModel(id, "switch", "Next", selection, CheckWorkerGone); !errors.Is(err, ErrRejected) {
			t.Fatalf("accepted explicit model %q on an API task: %v", selection, err)
		}
	}
	for range 2 {
		if err := f.st.ContinueTaskWithModel(id, "keep", "Next", "", CheckWorkerGone); err != nil {
			t.Fatal(err)
		}
	}
	if runs, err := f.st.NextTaskRunIntents(10); err != nil || len(runs) != 1 {
		t.Fatalf("unexpected follow-up count: %v %v", runs, err)
	}
	task, err := f.st.TaskByID(id)
	if err != nil || task.OpenAIHost() != localagent.OpenAISelf || task.Model != model || task.SessionID != "local-test-api" {
		t.Fatalf("lost API binding: %+v %v", task, err)
	}
}

func TestOpenAIDisableAfterNetworkChange(t *testing.T) {
	st := newTaskFixture(t).st
	v := OpenAISettings{Broker: "old-network", Owner: "old-device", KeyRef: "ref", Route: strings.Repeat("a", 32), Devices: []string{"local"}, Models: []string{"gpt-6.2-sol"}}
	if err := st.SetOpenAISettings("", v); err != nil {
		t.Fatal("cannot disable after leaving the network", err)
	}
	v.Enabled = true
	if err := st.SetOpenAISettings("", v); err == nil {
		t.Fatal("enabled remote billing for a different network")
	}
}

func TestOpenAIPayerFollowsAuthenticatedSender(t *testing.T) {
	t.Run("regular", func(t *testing.T) { testOpenAIAssignment(t, newNetPair(t)) })
	t.Run("split", func(t *testing.T) {
		p := &netPair{}
		for _, f := range []*taskFixture{&p.a, &p.b} {
			st, err := openSplitStore(t.Context(), newSplitRunFixture(t).root)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			f.st = st
		}
		testOpenAIAssignment(t, p)
	})
}

func testOpenAIAssignment(t *testing.T, p *netPair) {
	const model = "gpt-6.2-sol[effort=medium]"
	a, b := p.a.st, p.b.st
	owner := OpenAISettings{Revision: "v1", KeyRef: "host-ref", Route: strings.Repeat("a", 32), Enabled: true, Devices: []string{"local"}, Models: []string{"gpt-6.2-sol"}, Broker: testBroker, Owner: HostPeerID, Harness: "kotel"}
	self := OpenAISettings{Revision: "v2", KeyRef: "self-ref", Route: strings.Repeat("b", 32), Enabled: true, Devices: []string{"local"}, Models: owner.Models, Harness: "kotel"}
	for _, st := range []*Store{a, b} {
		if e := st.SetAgentModels("codex", []string{model}); e != nil {
			t.Fatal(e)
		}
	}
	worker := NetPeer{ID: "dev-b", Name: "Worker", Age: 1, Version: "1.0.44", Agents: []NetAgent{{Agent: "codex", Models: []string{model}}}, Ready: &NetReady{APIHarnesses: []string{"kotel", ExplicitBilling}, OpenAI: &broker.OpenAIGrant{Devices: []string{"dev-b"}, Models: self.Models, Route: self.Route, Harness: self.Harness}, Accept: true}}
	host := NetPeer{ID: HostPeerID, Name: "Host", Host: true, Age: 1, Ready: &NetReady{Accept: true}}
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{worker}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetNetwork(testBroker, "dev-b", []NetPeer{host}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetOpenAISettings("", owner); err != nil {
		t.Fatal(err)
	}
	if err := b.SetOpenAISettings("", self); err != nil {
		t.Fatal(err)
	}
	req := StartTaskRequest{Project: "Game", Computer: "dev-b", Provider: "openai", AgentComputer: "local", Model: model, Text: "Run", OpID: "from-owner"}
	// A coordinator explicitly selects a key. An incompatible worker must
	// never receive a subscription start for an explicitly funded device.
	stale := worker
	stale.Age = PeerFresh + 1
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{stale}); err != nil {
		t.Fatal(err)
	}
	if _, created, err := a.StartTask(req); created || err != ErrAPIPeerStale {
		t.Fatal("stale API worker", created, err)
	}
	legacy := worker
	legacy.Ready = &NetReady{Accept: true}
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{legacy}); err != nil {
		t.Fatal(err)
	}
	if _, created, err := a.StartTask(req); err == nil || err == ErrAPIPeerStale || created || !strings.Contains(err.Error(), "OpenAI API") {
		t.Fatal("incompatible worker", created, err)
	}
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{worker}); err != nil {
		t.Fatal(err)
	}
	id, _, e := a.StartTask(req)
	if e != nil {
		t.Fatal(e)
	}
	project, err := a.projectStore("Game")
	if err != nil {
		t.Fatal(err)
	}
	if feed, _, err := project.taskFeedHeader(id); err != nil || !feed.Task.OpenAIAPI || feed.Task.OpenAIComputer != "local" {
		t.Fatal("missing sender billing in task feed", err)
	}
	network := broker.Network{BrokerID: testBroker, Self: HostPeerID}
	if !a.OpenAIAssignment(owner, network, "dev-b", id, "gpt-6.2-sol") || a.OpenAIAssignment(owner, network, "another", id, "gpt-6.2-sol") || a.OpenAIAssignment(owner, network, "dev-b", id, "other") {
		t.Fatal("assignment scope")
	}
	unpinned := owner
	unpinned.Owner, unpinned.Broker = "", ""
	if a.OpenAIAssignment(unpinned, broker.Network{Self: HostPeerID, BrokerID: "other"}, "dev-b", id, "gpt-6.2-sol") {
		t.Fatal("assignment crossed network")
	}
	msgs := p.carry(t, true)
	if len(msgs) != 1 || strings.Contains(string(msgs[0].Body), "host-ref") {
		t.Fatal("invalid grant envelope")
	}
	remote := p.mirror(t, id)
	if remote.OpenAIHost() != HostPeerID {
		t.Fatal("wrong sender billing", remote.CLI)
	}
	workerProject, err := b.projectStore("Game")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := workerProject.windowTaskRows("WHERE id=?", remote.ID)
	if err != nil || len(rows) != 1 || !rows[0].OpenAIAPI || rows[0].OpenAIComputer != HostPeerID {
		t.Fatalf("worker list lost the API source: %+v, %v", rows, err)
	}
	snap, e := b.LocalTaskLaunchSettings(remote.ID)
	if e != nil || !b.OpenAIEndpointMatches(remote, snap) {
		t.Fatal("bad frozen route", e)
	}
	for _, team := range []string{"team-device", "ta-" + strings.Repeat("b", 32)} {
		for _, keyHost := range []bool{false, true} {
			bad := req
			bad.OpID = "team-api"
			if keyHost {
				bad.AgentComputer = team
			} else {
				bad.Computer = team
			}
			if _, created, e := a.StartTask(bad); e == nil || created {
				t.Fatal("Team may not use personal OpenAI credentials")
			}
		}
	}
	// A third personal computer can be the key source. Neither the
	// sender nor the project may substitute their own configured key.
	third := NetPeer{ID: "dev-c", Name: "Keys", Age: 1, Ready: &NetReady{APIHarnesses: []string{"kotel", ExplicitBilling}, OpenAI: &broker.OpenAIGrant{Devices: []string{"dev-c"}, Route: strings.Repeat("c", 32), Harness: "kotel", Models: owner.Models}}}
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{worker, third}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetNetwork(testBroker, "dev-b", []NetPeer{host, third}); err != nil {
		t.Fatal(err)
	}
	withPeer := req
	withPeer.AgentComputer = "dev-c"
	if _, _, e := a.StartTask(withPeer); e == nil {
		t.Fatal("retry changed key source")
	}
	withPeer.OpID = "third-override"
	withPeer.Harness = "pi"
	if _, _, e := a.StartTask(withPeer); e == nil {
		t.Fatal("unavailable remote harness")
	}
	worker.Ready.APIHarnesses = append(worker.Ready.APIHarnesses, "pi")
	if e := a.SetNetwork(testBroker, HostPeerID, []NetPeer{worker, third}); e != nil {
		t.Fatal(e)
	}
	override, _, e := a.StartTask(withPeer)
	if e != nil {
		t.Fatal(e)
	}
	p.carry(t, true)
	overrideTask := p.mirror(t, override)
	if !b.ConfirmOpenAI("dev-c", overrideTask.ID, third.Ready.OpenAI.Route, "pi", owner.Models[0]) || b.ConfirmOpenAI("dev-c", overrideTask.ID, third.Ready.OpenAI.Route, "kotel", owner.Models[0]) {
		t.Fatal("third computer lost override")
	}
	withPeer.Harness = ""
	withPeer.OpID = "third-device"
	thirdID, _, e := a.StartTask(withPeer)
	if e != nil {
		t.Fatal(e)
	}
	p.carry(t, true)
	mirror := p.mirror(t, thirdID)
	if mirror.OpenAIHost() != "dev-c" || !b.ConfirmOpenAI("dev-c", mirror.ID, third.Ready.OpenAI.Route, "kotel", owner.Models[0]) || b.ConfirmOpenAI(HostPeerID, mirror.ID, third.Ready.OpenAI.Route, "kotel", owner.Models[0]) {
		t.Fatal("third device task binding", mirror.CLI)
	}
	owner.Enabled = false
	if e = a.SetOpenAISettings(owner.Revision, owner); e != nil {
		t.Fatal(e)
	}
	if a.OpenAIAssignment(owner, network, "dev-b", id, "gpt-6.2-sol") {
		t.Fatal("revocation ignored")
	}
	req.AgentComputer = ""
	checkExecutor := func(op, want string) {
		t.Helper()
		req.OpID = op
		id, _, err := a.StartTask(req)
		if err != nil {
			t.Fatal(err)
		}
		if messages := p.carry(t, true); len(messages) != 1 || strings.Contains(string(messages[0].Body), "api_route") != (want != "") {
			t.Fatal("remote API off")
		}
		if tsk := p.mirror(t, id); tsk.OpenAIHost() != want {
			t.Fatal(op, "executor payment", tsk.CLI)
		}
	}
	checkExecutor("executor-pays", localagent.OpenAISelf)
	req.Provider = "codex"
	checkExecutor("subscription-with-key", "")
	req.Provider = "openai"
	req.Computer = ""
	req.ByOwner = true
	for i, host := range []string{localagent.OpenAISelf, ""} {
		if i == 1 {
			if e = b.SetOpenAISettings(self.Revision, OpenAISettings{}); e != nil {
				t.Fatal(e)
			}
			req.Computer = "dev-b"
			req.Provider = "codex"
			checkExecutor("subscription", "")
			req.Computer = ""
		}
		req.OpID = "manual-" + host
		id, _, e = b.StartTask(req)
		if e != nil {
			t.Fatal(e)
		}
		task, e := b.TaskByID(id)
		if e != nil || task.OpenAIHost() != host {
			t.Fatal("manual", task.CLI, e)
		}
	}
}

func TestOpenAIChoicesSeparateFromSubscription(t *testing.T) {
	f := newTaskFixture(t)
	const selector = "gpt-6.2-sol[effort=medium]"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.st.SetAgentModels("codex", []string{selector, "gpt-6-luna[effort=high]"}))
	cfg := OpenAISettings{Revision: "a", KeyRef: "ref", Route: strings.Repeat("d", 32), Enabled: true, Devices: []string{"local"}, Models: []string{"gpt-5-mini", "gpt-6.2-sol"}}
	must(f.st.SetOpenAISettings("", cfg))
	view, err := f.st.WindowView("Game", "")
	must(err)
	if got := view.OpenAIModels["local"]; strings.Join(got, ",") != selector {
		t.Fatal(got)
	}
	overview, err := f.st.ProjectAgents("Game")
	must(err)
	var matched bool
	for _, a := range overview["computers"].([]ComputerSummary)[0].Agents {
		if a.Agent == "codex" && len(a.Models) != 2 {
			t.Fatal("subscription catalog replaced")
		}
		if a.Agent == "openai" {
			matched = strings.Join(a.Models, ",") == strings.Join(view.OpenAIModels["local"], ",")
			if a.AgentName != "OpenAI API" || a.DefaultHarness != "kotel" || len(a.ModelOptions) != 1 || a.ModelOptions[0].Name != "GPT-6.2 Sol Medium" || a.ModelOptions[0].Model != selector {
				t.Fatalf("missing API model metadata: %+v", a)
			}
		}
	}
	if !matched {
		t.Fatal("coordinator and window disagree")
	}
	// An explicit supported ID is still valid even when omitted from the picker.
	req := StartTaskRequest{Project: "Game", OpID: "api-only", Provider: "openai", Model: "gpt-5-mini", Text: "check", ByOwner: true}
	id, _, err := f.st.StartTask(req)
	must(err)
	snap, err := f.st.LocalTaskLaunchSettings(id)
	must(err)
	if snap.EffectiveModel() != req.Model {
		t.Fatal("wrong API model")
	}
	overview, err = f.st.ProjectAgents("Game")
	must(err)
	for _, a := range overview["computers"].([]ComputerSummary)[0].Agents {
		if a.Agent == "codex" && a.Running != 0 || a.Agent == "openai" && a.Running != 1 {
			t.Fatal("wrong provider count", a.Agent, a.Running)
		}
	}
	must(f.st.SetOpenAISettings("a", OpenAISettings{}))
	req.OpID = "off"
	if _, _, err := f.st.StartTask(req); err == nil {
		t.Fatal("API model leaked into subscription")
	}
	view, err = f.st.WindowView("Game", "")
	must(err)
	if len(view.OpenAIModels) != 0 || len(view.CoordinatorModels["codex"]) != 2 {
		t.Fatal("changed subscription")
	}
}

func TestAPITaskHarnessDefaults(t *testing.T) {
	f := newTaskFixture(t)
	cfg := OpenAISettings{KeyRef: "ref", Enabled: true, Route: strings.Repeat("f", 32), Devices: []string{"local"}, Harness: "pi", Models: []string{"gpt-5-mini"}}
	if err := f.st.SetOpenAISettings("", cfg); err != nil {
		t.Fatal(err)
	}
	for _, h := range append([]string{"", "kotel"}, localagent.ExternalHarnessIDs...) {
		r := StartTaskRequest{Project: "Game", OpID: "choose-" + h, Text: "read", Model: cfg.Models[0], Provider: "openai", Harness: h}
		id, _, e := f.st.StartTask(r)
		if e != nil {
			t.Fatal(h, e)
		}
		want := h
		if want == "" {
			want = "pi"
		}
		task, _ := f.st.TaskByID(id)
		snap, ok, e := f.st.TaskLocalSnapshot(id)
		if e != nil || !ok || snap.Agent.Harness != want || !f.st.OpenAIEndpointMatches(task, snap) {
			t.Fatal(h, snap.Agent, e)
		}
		if got, created, e := f.st.StartTask(r); e != nil || created || got != id {
			t.Fatal("retry", h, e)
		}
		snap.Agent.Harness = "mismatch"
		if f.st.OpenAIEndpointMatches(task, snap) {
			t.Fatal("accepted changed harness")
		}
	}
	got, _ := f.st.OpenAISettings()
	if got.Harness != cfg.Harness {
		t.Fatal("overwrote default")
	}
	for _, v := range []struct{ provider, h, access string }{{"codex", "pi", ""}, {"openai", "unknown", ""}, {"openai", "pi", "standard"}} {
		r := StartTaskRequest{Project: "Game", OpID: "deny", Text: "read", Model: cfg.Models[0], Provider: v.provider, Harness: v.h, Access: v.access}
		if _, _, e := f.st.StartTask(r); e == nil {
			t.Fatal("accepted", v)
		}
	}
}

func TestLocalHarnessPreference(t *testing.T) {
	s := newTaskFixture(t).st
	if e := s.SaveLocalEndpoint(localagent.EndpointConfig{ID: "one", Name: "One", Mode: localagent.EndpointModeRemote, BaseURL: "http://localhost:8000", Model: "tiny"}); e != nil {
		t.Fatal(e)
	}
	for _, h := range []string{"pi", "kotel", "pi"} {
		if e := s.SaveLocalAgent(localagent.AgentConfig{ID: h, Name: h, EndpointID: "one", Harness: h, DefaultHarness: true}); e != nil {
			t.Fatal(e)
		}
		list, e := s.ListLocalAgents()
		if e != nil || len(list) == 0 {
			t.Fatal(e)
		}
		for _, a := range list {
			if a.DefaultHarness != (a.ID == h) {
				t.Fatalf("wrong default: %+v", a)
			}
		}
	}
}

func TestOpenAIPeerChoicesFollowConfiguredSelectors(t *testing.T) {
	f := newTaskFixture(t)
	want := []string{"gpt-6.3-astra[effort=high]", "gpt-6.1-terra[effort=medium]", "gpt-6.3-astra[effort=medium]"}
	if err := f.st.SetAgentModels("codex", append(want, "gpt-6-luna[effort=high]")); err != nil {
		t.Fatal(err)
	}
	g := &broker.OpenAIGrant{Devices: []string{"dev-b"}, Models: []string{"gpt-6.1-terra-healthcare", "gpt-6.1-terra", "gpt-6.3-astra", "gpt-4.1"}, Route: strings.Repeat("a", 32), Harness: "pi"}
	peer := NetPeer{ID: "dev-b", Name: "Keys", Version: "1.0.47", Age: 1, Ready: &NetReady{OpenAI: g, APIHarnesses: []string{ExplicitBilling, "pi"}}}
	if err := f.st.SetNetwork(testBroker, HostPeerID, []NetPeer{peer}); err != nil {
		t.Fatal(err)
	}
	v, err := f.st.WindowView("Game", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := v.OpenAIModels[peer.ID]; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("remote picker: %v", got)
	}
	out, err := f.st.ProjectAgents("Game")
	if err != nil {
		t.Fatal(err)
	}
	agents := out["computers"].([]ComputerSummary)[1].Agents
	if len(agents) != 1 || agents[0].Agent != "openai" || agents[0].DefaultHarness != "pi" || len(agents[0].ModelOptions) != len(want) {
		t.Fatalf("peer API options: %+v", agents)
	}
	if got := agents[0].ModelOptions[1].Name; got != "GPT-6.1 Terra Medium" {
		t.Fatalf("saved model name: %q", got)
	}
	for i, o := range agents[0].ModelOptions {
		if o.Model != want[i] || o.Name == "" || o.Name == o.Model {
			t.Fatalf("model %d: %+v", i, o)
		}
	}
}
