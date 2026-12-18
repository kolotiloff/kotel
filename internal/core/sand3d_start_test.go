package core

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestSand3DSplitRemoteStart(t *testing.T) {
	f := newSplitRunFixture(t)
	machine := &Store{db: f.computer}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	const model = "dust-research-v1-9b.BF16"
	ep := localagent.EndpointConfig{ID: "cad", Name: "CAD", BaseURL: "http://127.0.0.1:1/v1", Engine: "llama.cpp", Mode: localagent.EndpointModeRemote, Model: model}
	must(machine.SaveLocalEndpoint(ep))
	must(machine.SaveLocalAgent(localagent.AgentConfig{ID: "la-cad", Name: "CAD", EndpointID: ep.ID}))
	must(machine.SyncLocalProvider(""))
	packet := netBody{Kind: sand3DStartKind, Task: "task-remote-dust", Project: "Game", Agent: "local", Text: "object", Computer: "origin-machine", Model: "la-cad", Access: "standard", Attachments: []TaskAttachment{{Path: "dust-1.jpg", Data: []byte("image")}}}
	data, e := json.Marshal(packet)
	must(e)
	m := NetIncoming{Seq: 1, From: "dev-a", OpID: "dust-start", Body: data}
	for range 2 {
		must(applySplitRemoteStart(t.Context(), f.computer, f.project, testBroker, m))
	}
	game := f.projects[projectMigrationFile("Game")]
	var id string
	var n int
	must(game.QueryRow("SELECT COUNT(*), COALESCE(MAX(id),'') FROM tasks WHERE origin_task=?", packet.Task).Scan(&n, &id))
	if n != 1 {
		t.Fatal("missing or repeated Dust task", n)
	}
	snap, ok, e := machine.TaskLocalSnapshot(id)
	must(e)
	if !ok || snap.EffectiveModel() != model {
		t.Fatal("lost model snapshot")
	}
	tx, e := game.Begin()
	must(e)
	defer tx.Rollback()
	files, e := getTaskAttachments(tx, id)
	must(e)
	if len(files) != 1 || !bytes.Equal(files[0].Data, packet.Attachments[0].Data) {
		t.Fatal("lost reference")
	}
}
func TestSand3DEnvelopeScope(t *testing.T) {
	for _, mutate := range []func(*netBody){
		func(p *netBody) { p.Agent = "codex" }, func(p *netBody) { p.Model = "" }, func(p *netBody) { p.AgentComputer = "other" }, func(p *netBody) { p.Access = "unknown" },
	} {
		p := netBody{Kind: sand3DStartKind, Task: "task-dust", Agent: "local", Model: "la-test"}
		mutate(&p)
		data, e := json.Marshal(p)
		if e != nil {
			t.Fatal(e)
		}
		if _, ok := decodeNetIncoming(NetIncoming{Body: data}); ok {
			t.Fatal("invalid Sand3D start accepted")
		}
	}
}
