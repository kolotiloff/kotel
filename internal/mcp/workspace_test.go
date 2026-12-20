package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"os"
	"path/filepath"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

func TestWorkspaceCoordinatorRoute(t *testing.T) {
	st := newCoordinatorStore(t)
	if err := st.SetComputerName("Project Mac"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNetwork("broker", "dev-a", []core.NetPeer{{ID: "dev-b", Name: "PC-1", Age: 1, Ready: &core.NetReady{Accept: true}}}); err != nil {
		t.Fatal(err)
	}
	c := coordinator{store: st, project: "Game"}
	self, err := st.ComputerID()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range [][2]string{{self, "dev-b"}, {"Project Mac", "pc-1"}} {
		w, h, err := c.workspaceRoute(context.Background(), a[0], a[1])
		if err != nil || w != self || h != "dev-b" {
			t.Fatal(w, h, err)
		}
	}
	for _, a := range [][2]string{{"PC-1", "pc-1"}, {"Project Mac", "missing"}, {"PC-1", "Project Mac"}} {
		if _, _, err := c.workspaceRoute(context.Background(), a[0], a[1]); err == nil {
			t.Fatal("unsupported route", a)
		}
	}
	if _, err := resolveComputer([]core.ComputerSummary{{Computer: "one", Name: "PC"}, {Computer: "two", Name: "pc"}}, "Pc"); err == nil {
		t.Fatal("ambiguous name")
	}
}

func simulatePersonalProviders(t *testing.T) {
	native := cloudaccess.NativeProviders
	cloudaccess.NativeProviders = nil
	t.Cleanup(func() { cloudaccess.NativeProviders = native })
	previous := cloudaccess.PersonalSplitProviders
	cloudaccess.PersonalSplitProviders = []string{"codex", "cursor", "claude"}
	t.Cleanup(func() { cloudaccess.PersonalSplitProviders = previous })
}

func TestWorkspaceCoordinatorLocalAccount(t *testing.T) {
	simulatePersonalProviders(t)
	root, err := os.MkdirTemp("", "kw")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	if len(control.SocketPath(root)) >= 103 {
		t.Skip("control socket path too long")
	}
	st := newCoordinatorStoreAt(t, root)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SetComputerName("Agent Mac"))
	must(st.SetNetwork("broker", "dev-a", []core.NetPeer{{ID: "dev-b", Name: "PC-1", Age: 1, Version: "1.0.43-preview.308", Agents: []core.NetAgent{{Agent: "local", Models: []string{"la-shared[effort=high]"}}}, Ready: &core.NetReady{Accept: true, WorkspaceTools: true}}}))
	cli := filepath.Join(root, exeName("agent"))
	must(st.SetComputerAgent("codex", cli, "", "worker"))
	model := "gpt-6.2-sol[effort=medium]"
	must(st.SetAgentModels("codex", []string{model}))
	must(st.SetShareWorkspaceAgent("codex", true))
	ln, err := control.Listen(root)
	must(err)
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var req control.Request
			if json.NewDecoder(conn).Decode(&req) == nil && req.Cmd == "server" && req.Action == "status" {
				_ = json.NewEncoder(conn).Encode(control.Response{OK: true, Overview: json.RawMessage(`{"member":{"device_id":"dev-a"},"own_workspace_agents":{"codex":true},"peers":[{"id":"other","local_agents":[{"id":"la-shared","name":"Wrong host"}]},{"id":"dev-b","local_agents":[{"id":"la-shared","model":"Qwen4","name":"Local coding","harness":"codex-cli"},{"id":"la-hidden","name":"Unavailable"}]}]}`)})
			}
			conn.Close()
		}
	}()
	c := coordinator{store: st, project: "Game", dataRoot: root}
	out, _, err := c.projectAgents(context.Background())
	must(err)
	found := false
	for _, a := range out["computers"].([]core.ComputerSummary)[0].Agents {
		if a.Agent == "codex" && a.SplitWorkspace && len(a.WorkspaceModels) == 1 && a.WorkspaceModels[0] == model {
			found = true
		}
		if a.Agent == "claude" && a.SplitWorkspace {
			t.Fatal("unshared account advertised")
		}
	}
	if !found {
		t.Fatal("missing local agent host")
	}
	peer := out["computers"].([]core.ComputerSummary)[1]
	if len(peer.Agents) != 1 || len(peer.Agents[0].ModelOptions) != 1 {
		t.Fatalf("peer metadata: %+v", peer.Agents)
	}
	o := peer.Agents[0].ModelOptions[0]
	if o.Model != "la-shared[effort=high]" || o.Name != "Local coding" || o.Harness != "codex-cli" || o.RuntimeModel != "Qwen4" {
		t.Fatalf("wrong peer model: %+v", o)
	}
	w, h, err := c.workspaceRoute(context.Background(), "PC-1", "Agent Mac")
	must(err)
	if w != "dev-b" || h != "dev-a" {
		t.Fatal(w, h)
	}

	// An upgraded coordinator can still receive an old permission from the
	// background client. Keep the account and project unchanged throughout.
	approved := cloudaccess.PersonalSplitProviders
	cloudaccess.PersonalSplitProviders = nil
	out, _, err = c.projectAgents(context.Background())
	must(err)
	found = false
	for _, a := range out["computers"].([]core.ComputerSummary)[0].Agents {
		if a.SplitWorkspace || len(a.WorkspaceModels) != 0 {
			t.Fatal("stale client permission advertised")
		}
		if a.Agent == "codex" && len(a.Models) == 1 && a.Models[0] == model {
			found = true
		}
	}
	if !found {
		t.Fatal("missing whole-task model")
	}
	request := json.RawMessage(`{"name":"start_task","arguments":{"agent":"codex","model":"gpt-6.2-sol[effort=medium]","op_id":"old-route","computer":"PC-1","agent_computer":"Agent Mac","text":"inspect"}}`)
	if _, err := c.call(context.Background(), request); !errors.Is(err, core.ErrRejected) {
		t.Fatal("stale route", err)
	}
	// Prove the exact same request is valid under the simulated old policy.
	cloudaccess.PersonalSplitProviders = approved
	result, err := c.call(context.Background(), request)
	must(err)
	if result.(map[string]any)["created"] != true {
		t.Fatal("expected a fresh task under the simulated policy")
	}
}
