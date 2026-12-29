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

func pairedSteer(t *testing.T) (*netPair, string, TaskRun) {
	t.Helper()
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
	return p, task, run
}

func TestCoordinatorNoteSteersPairedRunOnce(t *testing.T) {
	p, task, run := pairedSteer(t)
	send := func(op string, now bool, want string) {
		t.Helper()
		state, err := p.a.st.SendCoordinatorNote("Game", task, op, op, now)
		if err != nil || state != want {
			t.Fatalf("%s: %s, %v, want %s", op, state, err, want)
		}
	}
	send("later", false, "sent")
	send("correction", true, "sent")
	send("correction", true, "sent")
	wakes := 0
	for _, m := range p.carry(t, true) {
		if CommittedInboxWakes(m.Body).Steer {
			wakes++
		}
	}
	if wakes != 1 {
		t.Fatalf("%d wakes", wakes)
	}
	p.carry(t, false)
	send("correction", true, "steer_requested")
	id, text, err := p.b.st.ClaimSteerNote(run.ID)
	if err != nil || id == "" || text != "Correction from the project coordinator:\ncorrection" {
		t.Fatalf("claim: %s %q %v", id, text, err)
	}
	if err := p.b.st.ConfirmSteerNote(run.ID, id); err != nil {
		t.Fatal(err)
	}
	p.carry(t, false)
	send("correction", true, "steered")
	send("later", true, "sent")
	if len(p.carry(t, true)) != 0 {
		t.Fatal("retried note went back on wire")
	}
	if dup, _, err := p.b.st.ClaimSteerNote(run.ID); dup != "" || err != nil {
		t.Fatalf("duplicate %q %v", dup, err)
	}
	if _, err := p.a.st.SendCoordinatorNote("Game", task, "later", "changed", true); !errors.Is(err, ErrRejected) {
		t.Fatalf("conflicting retry: %v", err)
	}
	if !p.b.st.TaskNotesPending(run.ID) {
		t.Fatal("deferred note missing")
	}
}

func TestCoordinatorNoteSteerFallback(t *testing.T) {
	p := newNetPair(t)
	task, mirror := startRemoteLocalAgent(t, p)
	p.carry(t, false)
	run := p.b.launch(t, mirror.ID, "local-test-session")
	send := func(op, want string) {
		t.Helper()
		state, err := p.a.st.SendCoordinatorNote("Game", task, op, op, true)
		if err != nil || state != want {
			t.Fatalf("%s: %s, %v, want %s", op, state, err, want)
		}
	}
	send("first", "sent")
	p.carry(t, true)
	p.carry(t, false)
	send("first", "steer_deferred")
	if err := p.b.st.EnableLocalSteer(run.ID, run.Receipt); err != nil {
		t.Fatal(err)
	}
	send("first", "steer_deferred")
	send("second", "sent")
	p.carry(t, true)
	p.carry(t, false)
	send("second", "steer_requested")
	if id, text, err := p.b.st.ClaimSteerNote(run.ID); err != nil || id == "" || text != "Correction from the project coordinator:\nsecond" {
		t.Fatalf("claim %q %v", text, err)
	}
}

func checkRemoteSteer(t *testing.T, late bool) {
	p, task, run := pairedSteer(t)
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
