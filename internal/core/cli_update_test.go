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

func TestAgentInstallKeepsLastConfirmedStage(t *testing.T) {
	p := newNetPair(t)
	id, err := p.a.st.RequestAgentInstall("dev-b", "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	p.carry(t, true)
	p.carry(t, false)
	if _, err := p.a.st.db.Exec(`UPDATE net_agent_installs SET created_at=? WHERE id=?`, versionRequestCutoff(11*time.Minute), id); err != nil {
		t.Fatal(err)
	}
	status, err := p.a.st.AgentInstallStatus(id)
	if err != nil || status.State != "unknown" || status.Reason != "no_reply" || status.Stage != "delivered" {
		t.Fatalf("%+v: %v", status, err)
	}

	// A delayed acknowledgement must not move a running installation back.
	for _, state := range []string{"running", "delivered", "installed"} {
		p.seq++
		body, err := json.Marshal(netBody{Kind: "agent_install", Task: id, Agent: "antigravity", State: state, Text: "1.6.7"})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.a.st.ApplyNet(testBroker, NetIncoming{Seq: p.seq, From: "dev-b", OpID: "test." + state, Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	status, err = p.a.st.AgentInstallStatus(id)
	if err != nil || status.State != "installed" || status.Stage != "running" || !status.CLIRegistered {
		t.Fatalf("%+v: %v", status, err)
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

func TestCLIUpdateRequiresComparableVersions(t *testing.T) {
	p := newNetPair(t)
	for _, tc := range []struct{ agent, before, after, want string }{
		{"codex", "1.0.2", "1.0.1", "unknown"},
		{"codex", "1.0.2", "1.0.2", "unknown"},
		{"codex", "1.1.0-beta.1", "1.1.0-alpha.1", "unknown"},
		{"cursor", "2026.10.08-abcdef1", "2026.10.07-abcdef2", "unknown"},
		{"cursor", "2026.10.08-abcdef1", "2026.10.08-abcdef2", "unknown"},
		{"cursor", "2026.10.08-abcdef1", "2026.10.09-abcdef2", "updated"},
		{"codex", "1.0.1", "1.0.2", "updated"},
	} {
		id, err := p.a.st.RequestAgentUpdate("dev-b", tc.agent)
		if err != nil {
			t.Fatal(err)
		}
		p.carry(t, true)
		r, err := p.b.st.ClaimAgentInstallRequest(testBroker)
		if err != nil || r.ID != id {
			t.Fatal(r, err)
		}
		r.PreviousVersion = tc.before
		if err := p.b.st.ReplyAgentInstall(r, "updated", tc.after, ""); err != nil {
			t.Fatal(err)
		}
		p.carry(t, false)
		got, err := p.a.st.AgentInstallStatus(id)
		if err != nil || got.State != tc.want || (tc.want == "unknown" && got.Reason != "unverified_update") {
			t.Errorf("%s to %s: %+v %v", tc.before, tc.after, got, err)
		}
	}
}
