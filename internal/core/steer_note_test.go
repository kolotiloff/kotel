package core

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestClaimSteerNoteAfterStoreClose(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if id, _, err := store.ClaimSteerNote("finished-run"); err == nil || id != "" {
		t.Fatalf("claim after close: %q %v", id, err)
	}
}

func TestSteerRemoteOwnerNoteOnce(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "late confirmation"}[late], func(t *testing.T) { checkRemoteSteer(t, late) })
	}
}
func checkRemoteSteer(t *testing.T, late bool) {
	p := newNetPair(t)
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Age: 1, Version: "1.0.18-preview.220", Agents: []NetAgent{{Agent: "codex"}}}}); err != nil {
		t.Fatal(err)
	}
	agents, err := p.b.st.ComputerAgents()
	if err != nil {
		t.Fatal(err)
	}
	for _, agent := range agents {
		if agent.Provider == "codex" {
			if err := p.b.st.SetComputerAgent(agent.Provider, agent.CLI, agent.Environment, "worker"); err != nil {
				t.Fatal(err)
			}
		}
	}
	task := p.startRemote(t, "start", "codex", "Initial work")
	p.carry(t, true)
	mirror := p.mirror(t, task)
	p.carry(t, false)
	run := p.b.launch(t, mirror.ID, "019a0000-0000-7000-8000-0000000000b1")
	if err := p.a.st.AddOwnerNote(task, "redirect", "Use blue"); err != nil {
		t.Fatal(err)
	}
	p.carry(t, true)
	p.carry(t, false)
	note := ownerNoteForTest(t, p.a.st, task, "Use blue")
	for range 2 {
		if err := p.a.st.SteerOwnerNote(task, note.NoteID); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.a.st.DeleteOwnerNote(task, note.NoteID); !errors.Is(err, ErrRejected) {
		t.Fatalf("recall during steer: %v", err)
	}
	p.carry(t, true)
	id, text, err := p.b.st.ClaimSteerNote(run.ID)
	if err != nil || id == "" || text != "Use blue" {
		t.Fatalf("claim: %q %q %v", id, text, err)
	}
	if duplicate, _, err := p.b.st.ClaimSteerNote(run.ID); err != nil || duplicate != "" {
		t.Fatalf("steer repeated: %q %v", duplicate, err)
	}
	p.carry(t, false)
	if state := ownerNoteForTest(t, p.a.st, task, text).State; state != "steer_requested" {
		t.Fatalf("unconfirmed steer: %s", state)
	}
	if late {
		if _, err := p.b.st.db.Exec("UPDATE task_owner_notes SET state='steer_unknown' WHERE id=? AND run_id=?", id, run.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.b.st.ConfirmSteerNote(run.ID, id); err != nil {
		t.Fatal(err)
	}
	p.carry(t, false)
	if state := ownerNoteForTest(t, p.a.st, task, text).State; state != "steered" {
		t.Fatalf("confirmed steer: %s", state)
	}
	brief, err := p.b.st.ReadTask(run.ID, run.Receipt, false)
	if err != nil || brief.OwnerNotes != "" {
		t.Fatalf("steered note also reached the task tool: %q %v", brief.OwnerNotes, err)
	}
}

func TestRemoteBuiltinSteerAndScanProgress(t *testing.T) {
	p := newNetPair(t)
	task, mirror := startRemoteLocalAgent(t, p)
	p.carry(t, false)
	run := p.b.launch(t, mirror.ID, "local-test-session")
	queue := func(op string) FeedItem {
		t.Helper()
		if err := p.a.st.AddOwnerNote(task, op, op); err != nil {
			t.Fatal(err)
		}
		p.carry(t, true)
		p.carry(t, false)
		return ownerNoteForTest(t, p.a.st, task, op)
	}
	old := queue("ordinary")
	if old.SteerableNote || !errors.Is(p.a.st.SteerOwnerNote(task, old.NoteID), ErrRejected) {
		t.Fatal("offered steering before worker support")
	}
	if err := p.b.st.EnableLocalSteer(run.ID, run.Receipt); err != nil {
		t.Fatal(err)
	}
	for _, v := range [][2]string{{"command_start", "search:target ."}, {"command_progress", "local:scan:12:1"}, {"command_end", "local:grep:1:1:21:false"}} {
		if err := p.b.st.AppendTaskRunItem(run.ID, v[0], "scan", "grep target .", v[1]); err != nil {
			t.Fatal(err)
		}
	}
	note := queue("correction")
	if !note.SteerableNote {
		t.Fatalf("new worker did not expose steering: %+v", note)
	}
	feed, err := p.a.st.TaskFeed(task)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, item := range feed.Items {
		if item.Title == "scan" {
			got = append(got, item.Description)
		}
	}
	if len(got) != 3 || got[1] != "local:scan:12:1" || got[2] != "local:grep:1:1:21:false" {
		t.Fatalf("scan updates: %v", got)
	}
	if err := p.a.st.SteerOwnerNote(task, note.NoteID); err != nil {
		t.Fatal(err)
	}
	p.carry(t, true)
	id, text, err := p.b.st.ClaimSteerNote(run.ID)
	if err != nil || id == "" || text != "correction" {
		t.Fatalf("claim: %q %q %v", id, text, err)
	}
	if err := p.b.st.ConfirmSteerNote(run.ID, id); err != nil {
		t.Fatal(err)
	}
	p.carry(t, false)
	if got := ownerNoteForTest(t, p.a.st, task, text).State; got != "steered" {
		t.Fatal(got)
	}
	if got := ownerNoteForTest(t, p.a.st, task, "ordinary").State; got != "queued_remote" {
		t.Fatal(got)
	}
}
