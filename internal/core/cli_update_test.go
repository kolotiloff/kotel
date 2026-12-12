package core

import (
	"encoding/json"
	"testing"
	"time"
)

func TestExpiredAgentInstallInTransit(t *testing.T) {
	p := newNetPair(t)
	if _, err := p.a.st.RequestAgentInstall("dev-b", "codex"); err != nil {
		t.Fatal(err)
	}
	msgs := p.carry(t, true)
	var b netBody
	if len(msgs) != 1 || json.Unmarshal(msgs[0].Body, &b) != nil || b.CheckedAt == "" {
		t.Fatal("missing creation time")
	}
	if first, err := p.b.st.ClaimAgentInstallRequest(testBroker); err != nil || first.ID != b.Task {
		t.Fatal(first, err)
	}
	b.Task = "install-expired"
	b.CheckedAt = time.Now().Add(-6 * time.Minute).UTC().Format(time.RFC3339Nano)
	raw, _ := json.Marshal(b)
	if err := p.b.st.ApplyNet(testBroker, NetIncoming{From: HostPeerID, Seq: 55, OpID: b.Task, Body: raw}); err != nil {
		t.Fatal(err)
	}
	if r, err := p.b.st.ClaimAgentInstallRequest(testBroker); err != nil || r.ID != "" {
		t.Fatal(r, err)
	}
}

func TestCLIUpdateMailbox(t *testing.T) {
	p := newNetPair(t)
	id, err := p.a.st.RequestAgentUpdate("dev-b", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if other, err := p.a.st.RequestAgentUpdate("dev-b", "codex"); err != nil || other != id {
		t.Fatalf("duplicate %s %v", other, err)
	}
	msgs := p.carry(t, true)
	if len(msgs) != 1 {
		t.Fatal(msgs)
	}
	r, err := p.b.st.ClaimAgentInstallRequest(testBroker)
	if err != nil || !r.Update || r.ID != id || r.Agent != "codex" {
		t.Fatalf("claim %+v %v", r, err)
	}
	if next, err := p.b.st.ClaimAgentInstallRequest(testBroker); err != nil || next.ID != "" {
		t.Fatalf("second claim %+v %v", next, err)
	}
	r.PreviousVersion = "0.166.0"
	for _, state := range []string{"running", "updated", "failed"} {
		if err := p.b.st.ReplyAgentInstall(r, state, "0.170.0", ""); err != nil {
			t.Fatal(err)
		}
		p.carry(t, false)
		got, err := p.a.st.AgentInstallStatus(id)
		if err != nil || !got.Update || got.PreviousVersion != r.PreviousVersion || (state == "running" && got.State != "running") || (state != "running" && (got.State != "updated" || got.Version != "0.170.0")) || len(got.SignInSteps) > 0 {
			t.Fatalf("status %+v %v", got, err)
		}
	}
	var b netBody
	if err := json.Unmarshal(msgs[0].Body, &b); err != nil {
		t.Fatal(err)
	}
	b.Task = "cli-update-expired"
	b.CheckedAt = time.Now().Add(-6 * time.Minute).UTC().Format(time.RFC3339Nano)
	raw, _ := json.Marshal(b)
	if err := p.b.st.ApplyNet(testBroker, NetIncoming{From: HostPeerID, Seq: 55, OpID: b.Task, Body: raw}); err != nil {
		t.Fatal(err)
	}
	if next, err := p.b.st.ClaimAgentInstallRequest(testBroker); err != nil || next.ID != "" {
		t.Fatalf("expired %+v %v", next, err)
	}
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "B", Version: "1.0.37", Age: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.a.st.RequestAgentUpdate("dev-b", "codex"); err == nil {
		t.Fatal("sent update to old client")
	}
	if _, err := p.a.st.RequestAgentUpdate("", "local"); err == nil {
		t.Fatal("accepted invalid provider")
	}
}
