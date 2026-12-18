package supervisor

import (
	"bytes"
	"context"
	"encoding/json"

	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestSand3DExecutorCompatibility(t *testing.T) {
	isolateUser(t)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	src, _ := netComputer(t, ctx, "source")
	dst, _ := netComputer(t, ctx, "receiver")
	b, e := broker.Open(t.TempDir())
	must(e)
	defer b.Close()
	tunnel := httptest.NewTLSServer(b.Handler())
	defer tunnel.Close()
	defer cancel()
	dst.launcher = AdapterLauncher{AllowTasks: true}
	must(dst.store.SetNetAccept(true))
	must(src.server.Connect(ctx, timingInvitation(t, b, tunnel), "Source"))
	must(dst.server.Connect(ctx, timingInvitation(t, b, tunnel), "Receiver"))
	a, ok := src.server.Network()
	if !ok {
		t.Fatal("no source")
	}
	n, ok := dst.server.Network()
	if !ok {
		t.Fatal("no receiver")
	}
	const alias = "la-fixture"
	ep := localagent.EndpointConfig{ID: "cad", BaseURL: "http://127.0.0.1:1/v1", Name: "CAD", Model: "dust-research-v1-9b.BF16", Mode: localagent.EndpointModeRemote, Engine: "llama.cpp"}
	must(dst.store.SaveLocalEndpoint(ep))
	must(dst.store.SaveLocalAgent(localagent.AgentConfig{ID: alias, Name: "CAD", EndpointID: ep.ID, Harness: "kotel"}))
	must(dst.store.SyncLocalProvider(""))
	src.net.broker = a.BrokerID
	must(dst.store.SetNetwork(n.BrokerID, n.Self, []core.NetPeer{{ID: a.Self, Name: "Source", Age: 1, Version: "1.0.43"}}))
	q := core.StartTaskRequest{RequireSand3D: true, Project: "Game", Computer: n.Self, Provider: "local", Model: alias, Text: "reference", OpID: "sand3d-test", ByOwner: true, Attachments: []core.TaskAttachment{{Path: "dust-1.jpg", Data: []byte("private reference")}}}
	// An identical display version does not establish support.
	refresh := func(legacy bool) {
		t.Helper()
		dst.server.SetPresence(func() (broker.Presence, error) {
			p, e := dst.presence()
			p.Version = "1.0.43"
			if legacy && p.Ready != nil {
				p.Ready.Sand3D = false
			}
			return p, e
		})
		dst.server.ReportPresence(ctx)
		src.server.ReportPresence(ctx)
		must(src.refreshRoster(a))
	}
	refresh(true)
	id, e := src.OwnerStartWithAgentHost(q)
	if id != "" || e == nil || !strings.Contains(e.Error(), "не подтвердил") {
		t.Fatalf("legacy receiver accepted %q %v", id, e)
	}
	fromCoordinator := q
	fromCoordinator.RequireSand3D = false
	fromCoordinator.ByOwner = false
	if _, _, e := src.store.StartTask(fromCoordinator); e == nil || !strings.Contains(e.Error(), "не подтвердил") {
		t.Fatal("coordinator did not check executor", e)
	}
	refresh(false)
	reject := func(q core.StartTaskRequest) {
		t.Helper()
		if id, e := src.OwnerStartWithAgentHost(q); e == nil || id != "" {
			t.Fatal("invalid selection accepted")
		}
		tasks, e := src.store.Tasks("Game", 10)
		must(e)
		out, e := src.store.NetPending(a.BrokerID, 10)
		must(e)
		if len(out) != 0 || len(tasks) != 0 {
			t.Fatal("rejected task was queued")
		}
	}
	stale := q
	stale.Model = alias + "[effort=low]"
	reject(stale)
	stale.Model = "la-gone"
	reject(stale)
	stale = q
	stale.Provider = "codex"
	reject(stale)
	stale = q
	stale.Computer = "team-no-route"
	reject(stale)
	changed := ep
	changed.Model = "regular-model"
	must(dst.store.SaveLocalEndpoint(changed))
	refresh(false)
	reject(q)
	local := q
	local.Computer = ""
	if id, e := dst.OwnerStartWithAgentHost(local); id != "" || e == nil {
		t.Fatal("local selector changed models")
	}
	must(dst.store.SaveLocalEndpoint(ep))
	refresh(false)
	id, e = src.OwnerStartWithAgentHost(q)
	must(e)
	refresh(true)
	if replay, e := src.OwnerStartWithAgentHost(q); e != nil || replay != id {
		t.Fatal("duplicate submission", e)
	}
	refresh(false)
	out, e := src.store.NetPending(a.BrokerID, 10)
	must(e)
	if len(out) != 1 || !bytes.Contains(out[0].Body, []byte(`"start_sand3d"`)) {
		t.Fatal("missing protected start")
	}
	var packet struct{ Attachments []core.TaskAttachment }
	must(json.Unmarshal(out[0].Body, &packet))
	if len(packet.Attachments) != len(q.Attachments) || !bytes.Equal(packet.Attachments[0].Data, q.Attachments[0].Data) {
		t.Fatal("photo changed")
	}
	deliver := func(index int) {
		t.Helper()
		d := out[index]
		must(dst.store.ApplyNet(n.BrokerID, core.NetIncoming{Seq: int64(index + 1), OpID: d.OpID, Body: d.Body, From: a.Self}))
	}
	// A selector can be reassigned while the message is in the mailbox.
	must(dst.store.SaveLocalEndpoint(changed))
	deliver(0)
	tasks, e := dst.store.Tasks("Game", 10)
	must(e)
	if len(tasks) != 0 {
		t.Fatal("changed model ran under a stale selector")
	}
	must(dst.store.SaveLocalEndpoint(ep))
	q.OpID = "sand3d-accepted"
	_, e = src.OwnerStartWithAgentHost(q)
	must(e)
	out, e = src.store.NetPending(a.BrokerID, 10)
	must(e)
	if len(out) != 2 {
		t.Fatal(len(out))
	}
	deliver(1)
	deliver(1)
	tasks, e = dst.store.Tasks("Game", 10)
	must(e)
	if len(tasks) != 1 {
		t.Fatalf("expected one task, got %d", len(tasks))
	}
	snap, e := dst.store.LocalTaskLaunchSettings(tasks[0].ID)
	must(e)
	if snap.EffectiveModel() != ep.Model || snap.Agent.Harness != "" && snap.Agent.Harness != "kotel" {
		t.Fatal("unexpected protocol")
	}
}
