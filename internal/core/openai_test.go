package core

import (
	"database/sql"
	"strings"
	"testing"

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
		id, created, err := f.st.StartTask(r)
		if host == "reject" {
			if err == nil || created {
				t.Fatal("unavailable host used subscription")
			}
			return
		}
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
	p := NetPeer{ID: "host-a", Name: "Owner", Age: 1, Ready: &NetReady{OpenAI: cfg.Route, Accept: true}}
	if e := f.st.SetNetwork("broker", "pc", []NetPeer{p}); e != nil {
		t.Fatal(e)
	}
	start("network", p.ID)
	if err := f.st.tx(func(tx *sql.Tx) error {
		req := StartTaskRequest{Model: model, Provider: "codex"}
		if bindOpenAI(tx, req, &localTaskConfig{}, true) == nil {
			t.Fatal("implicit third-party charge")
		}
		req.apiFrom, req.apiRoute = p.ID, strings.Repeat("e", 32)
		if bindOpenAI(tx, req, &localTaskConfig{}, true) == nil {
			t.Fatal("accepted a replaced route")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p.Age = PeerFresh + 1
	if e := f.st.SetNetwork("broker", "pc", []NetPeer{p}); e != nil {
		t.Fatal(e)
	}
	start("absent", "reject")
	p.Age = 1
	other := NetPeer{ID: "host-b", Name: "Another", Age: 1, Ready: &NetReady{OpenAI: strings.Repeat("b", 32)}}
	if e := f.st.SetNetwork("broker", "pc", []NetPeer{p, other}); e != nil {
		t.Fatal(e)
	}
	start("ambiguous", "reject")
	// A configured but disabled key must not hide an active permission.
	cfg.Enabled = false
	if e := f.st.SetOpenAISettings("", cfg); e != nil {
		t.Fatal(e)
	}
	other.Ready.OpenAI = ""
	if e := f.st.SetNetwork("broker", "pc", []NetPeer{p, other}); e != nil {
		t.Fatal(e)
	}
	start("disabled-own", p.ID)
	p.Ready.OpenAI = ""
	if e := f.st.SetNetwork("broker", "pc", []NetPeer{p, other}); e != nil {
		t.Fatal(e)
	}
	start("revoked", "")
	cfg.Enabled, cfg.Harness = true, "pi"
	if e := f.st.SetOpenAISettings(cfg.Revision, cfg); e != nil {
		t.Fatal(e)
	}
	if _, created, err := f.st.StartTask(StartTaskRequest{Project: "Game", OpID: "restricted", Provider: "codex", Text: "Check", Model: model, Access: "standard"}); err == nil || created || !strings.Contains(err.Error(), "Kotel Harness") {
		t.Fatal("external harness accepted restricted task", err)
	}
}

func TestOpenAIPayerFollowsAuthenticatedSender(t *testing.T) {
	p := newNetPair(t)
	const model = "gpt-6.2-sol[effort=medium]"
	a, b := p.a.st, p.b.st
	owner := OpenAISettings{Revision: "v1", KeyRef: "host-ref", Route: strings.Repeat("a", 32), Enabled: true, Devices: []string{"dev-b"}, Models: []string{"gpt-6.2-sol"}, Broker: testBroker, Owner: HostPeerID, Harness: "kotel"}
	self := OpenAISettings{Revision: "v2", KeyRef: "self-ref", Route: strings.Repeat("b", 32), Enabled: true, Devices: []string{"local"}, Models: owner.Models, Harness: "kotel"}
	for _, st := range []*Store{a, b} {
		if e := st.SetAgentModels("codex", []string{model}); e != nil {
			t.Fatal(e)
		}
	}
	worker := NetPeer{ID: "dev-b", Name: "Worker", Age: 1, Version: "1.0.44", Agents: []NetAgent{{Agent: "codex", Models: []string{model}}}, Ready: &NetReady{APIHarnesses: []string{"kotel"}, Accept: true}}
	host := NetPeer{ID: HostPeerID, Name: "Host", Host: true, Age: 1, Ready: &NetReady{OpenAI: owner.Route, OpenAIHarness: "kotel", Accept: true}}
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
	req := StartTaskRequest{Project: "Game", Computer: "dev-b", Provider: "codex", Model: model, Text: "Run", OpID: "from-owner"}
	// A coordinator sends the usual selector. An incompatible worker must
	// never receive a subscription start for an explicitly funded device.
	legacy := worker
	legacy.Ready = &NetReady{Accept: true}
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{legacy}); err != nil {
		t.Fatal(err)
	}
	if _, created, err := a.StartTask(req); err == nil || created || !strings.Contains(err.Error(), "OpenAI API") {
		t.Fatal("incompatible worker", created, err)
	}
	if err := a.SetNetwork(testBroker, HostPeerID, []NetPeer{worker}); err != nil {
		t.Fatal(err)
	}
	id, _, e := a.StartTask(req)
	if e != nil {
		t.Fatal(e)
	}
	if feed, _, err := a.taskFeedHeader(id); err != nil || !feed.Task.OpenAIAPI {
		t.Fatal("missing sender billing in task feed", err)
	}
	msgs := p.carry(t, true)
	if len(msgs) != 1 || strings.Contains(string(msgs[0].Body), "host-ref") {
		t.Fatal("invalid grant envelope")
	}
	var mirrorID string
	if e = b.db.QueryRow("SELECT id FROM tasks WHERE origin_task=?", id).Scan(&mirrorID); e != nil {
		t.Fatal(e)
	}
	remote, e := b.TaskByID(mirrorID)
	if e != nil || remote.OpenAIHost() != HostPeerID {
		t.Fatal("wrong sender billing", remote.CLI, e)
	}
	req.Computer = ""
	req.ByOwner = true
	for i, host := range []string{localagent.OpenAISelf, HostPeerID} {
		if i == 1 {
			if e = b.SetOpenAISettings(self.Revision, OpenAISettings{}); e != nil {
				t.Fatal(e)
			}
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
		if a.Agent == "codex" {
			matched = strings.Join(a.Models, ",") == strings.Join(view.OpenAIModels["local"], ",")
		}
	}
	if !matched {
		t.Fatal("coordinator and window disagree")
	}
	req := StartTaskRequest{Project: "Game", OpID: "api-only", Provider: "codex", Model: "gpt-5-mini", Text: "check", ByOwner: true}
	id, _, err := f.st.StartTask(req)
	must(err)
	snap, err := f.st.LocalTaskLaunchSettings(id)
	must(err)
	if snap.EffectiveModel() != req.Model {
		t.Fatal("wrong API model")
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
