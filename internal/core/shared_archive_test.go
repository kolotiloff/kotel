package core

import (
	"testing"
	"time"
)

func TestOldOwnerTaskRemoteArchive(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "status"
		if legacy {
			name = "legacy history"
		}
		t.Run(name, func(t *testing.T) {
			p := newNetPair(t)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			source, reader := p.a.st, p.b.st
			check(reader.SetNetwork(testBroker, "dev-b", []NetPeer{{ID: HostPeerID, Name: "Source", Ready: &NetReady{SharedHistory: true, Projects: []string{"Game"}}}}))
			id, _, err := source.StartTask(StartTaskRequest{
				Project: "Game", OpID: "old-owner", Provider: "codex", Text: "Old owner task", ByOwner: true,
			})
			check(err)
			_, err = source.CancelTask(id)
			check(err)
			publish := func() []NetTask {
				t.Helper()
				// Simulate a cutoff well after this conversation finished.
				rows, err := source.SharedTasks(time.Now().AddDate(1, 0, 0))
				check(err)
				check(source.RecordSharedTaskEdits(testBroker, rows))
				check(reader.SetNetTasks([]NetPeerTasks{{Peer: HostPeerID, Tasks: rows}}))
				return rows
			}
			rows := publish()
			if len(rows) != 1 || rows[0].Edit == nil || !rows[0].KeepOpen || rows[0].FinishedAt == "" {
				t.Fatalf("missing archive action: %+v", rows)
			}
			read := func(known string) SharedChatPage {
				t.Helper()
				page, err := source.ReadSharedChat(testBroker, "dev-b", id, "", known, "")
				check(err)
				return page
			}
			record := func(page SharedChatPage) {
				t.Helper()
				check(reader.RecordSharedChatPage(testBroker, "dev-b", HostPeerID, id, "", page))
			}
			page := read("")
			record(page)
			old := read(SharedChatAccessCheck)
			if legacy {
				old.Status.Archived = nil
			}
			record(old)
			r := TaskEdit{ID: "archive-old", Peer: HostPeerID, Task: id, Action: "archive", Version: rows[0].Edit.Archive, FinishedAt: rows[0].FinishedAt}
			_, err = reader.RequestTaskEdit(r)
			check(err)
			p.carry(t, false)
			p.carry(t, true)
			result, err := reader.TaskEditStatus(r.ID)
			check(err)
			if result.State != "committed" {
				t.Fatal(result)
			}
			if len(publish()) != 0 {
				t.Fatal("old archive filled the recent list")
			}
			status := read(SharedChatAccessCheck)
			if legacy {
				status.Status.Archived = nil
			}
			record(status)
			q := SharedHistoryQuery{Project: "Game"}
			history, err := source.ReadSharedHistory(testBroker, HostPeerID, "dev-b", q)
			check(err)
			if len(history.Tasks) != 1 || !history.Tasks[0].Archived {
				t.Fatal(history)
			}
			merge := func() {
				t.Helper()
				_, err := reader.RecordSharedHistory(testBroker, "dev-b", HostPeerID, q, history)
				check(err)
			}
			if legacy {
				merge()
			}
			record(old)
			record(page)
			assertCard := func(archived bool) {
				t.Helper()
				rows, err := reader.ProjectSharedTasks("Game")
				check(err)
				if len(rows) != 1 || len(rows[0].Tasks) != 1 {
					t.Fatalf("missing retained card: %+v", rows)
				}
				card := rows[0].Tasks[0]
				if card.ID != id || card.KeepOpen == archived || card.Archived != archived || card.Edit != nil || card.ChatWrite {
					t.Fatalf("incorrect retained card: %+v", card)
				}
			}
			assertCard(true)
			check(source.SetTaskArchive(id, "restore", 1))
			record(read(SharedChatAccessCheck))
			record(status)
			merge()
			assertCard(false)
			if rows = publish(); len(rows) != 1 || rows[0].Edit.Archive != 2 {
				t.Fatal("restore lost revision")
			}
			r.ID = "stale"
			if _, err = reader.RequestTaskEdit(r); err == nil {
				t.Fatal("accepted stale archive")
			}
		})
	}
}

// An executor displays its local mirror, but must address the origin's
// completion and archive revision when it submits a change.
func TestOldOwnerTaskArchiveFromExecutor(t *testing.T) {
	p := newNetPair(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// This scenario exercises manually archiving an old card from the executor.
	check(p.a.st.SetArchiveDelays("manual", "0"))
	id, _, err := p.a.st.StartTask(StartTaskRequest{Project: "Game", OpID: "old-mirror", Computer: "dev-b", Provider: "codex", Text: "Old remote task", ByOwner: true})
	check(err)
	p.carry(t, true)
	mirror := p.mirror(t, id).ID
	p.carry(t, false)
	run := p.b.launch(t, mirror, "019a0000-0000-7000-8000-000000000001")
	p.b.dispose(t, run, DispositionReport, "Verified")
	_, err = p.b.st.FinishTaskRun(run.ID, cleanExit)
	check(err)
	p.carry(t, false)
	rows, err := p.a.st.SharedTasks(time.Now().AddDate(1, 0, 0))
	check(err)
	check(p.a.st.RecordSharedTaskEdits(testBroker, rows))
	check(p.b.st.SetNetTasks([]NetPeerTasks{{Peer: HostPeerID, Tasks: rows}}))
	v, err := p.b.st.WindowView("Game", "")
	check(err)
	target := v.MirrorEdits[mirror]
	if len(v.Shared) != 0 || target.Task != id || target.Edit == nil || target.FinishedAt == "" {
		t.Fatalf("missing origin or duplicate card: %+v", target)
	}
	_, err = p.b.st.RequestTaskEdit(TaskEdit{ID: "archive-mirror", Peer: target.Peer, Task: target.Task, Action: "archive", Version: target.Edit.Archive, FinishedAt: target.FinishedAt})
	check(err)
	p.carry(t, false)
	p.carry(t, true)
	for st, key := range map[*Store]string{p.a.st: id, p.b.st: mirror} {
		task, err := st.TaskByID(key)
		check(err)
		if archived, version := task.Archive(); !archived || version != 1 {
			t.Fatalf("archive mismatch: %v, %d", archived, version)
		}
	}
}
