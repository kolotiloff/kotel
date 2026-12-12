package core

import (
	"context"
	"testing"
)

func TestCLIInboxUpgradeUnblocksNextTask(t *testing.T) {
	f := newSplitRunFixture(t)
	if _, err := f.computer.Exec(`DROP TABLE IF EXISTS net_agent_installs;
 DROP TABLE IF EXISTS net_agent_install_requests;
 DROP TABLE IF EXISTS net_agent_versions;
 DROP TABLE IF EXISTS net_agent_version_requests;`); err != nil {
		t.Fatal(err)
	}
	start := NetIncoming{Seq: 2, From: "dev-a", OpID: "start-game", Body: []byte(`{"kind":"start","task":"task-origin-game","project":"Game","agent":"codex","text":"test"}`)}
	req := NetIncoming{Seq: 1, From: "dev-a", OpID: "install-test", Body: []byte(`{"kind":"agent_install_request","task":"install-test","agent":"codex"}`)}
	for attempt := 0; attempt < 2; attempt++ {
		store, err := openSplitStore(context.Background(), f.root)
		if err != nil {
			t.Fatal(err)
		}
		for _, msg := range []NetIncoming{req, start} {
			if err := store.ApplyNet(testBroker, msg); err != nil {
				t.Fatal(err)
			}
		}
		r, err := store.ClaimAgentInstallRequest(testBroker)
		if err != nil || (attempt == 0 && r.ID != "install-test") || (attempt == 1 && r.ID != "") {
			t.Fatalf("claim %+v: %v", r, err)
		}
		if seq, err := store.NetCursor(testBroker); err != nil || seq != 2 {
			t.Fatalf("cursor %d: %v", seq, err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := f.projects[projectMigrationFile("Game")].QueryRow("SELECT COUNT(*) FROM tasks WHERE origin_task='task-origin-game'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("tasks: %d, %v", n, err)
	}
}
