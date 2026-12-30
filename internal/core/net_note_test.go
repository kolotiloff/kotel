package core

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	brokerapi "github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

// T-149: the coordinator writes to a worker on another computer; that
// computer keeps the note for its worker, or says why not.
func TestCoordinatorNoteReachesAnotherComputer(t *testing.T) {
	p := newNetPair(t)
	if err := p.b.st.SetNetAccept(true); err != nil {
		t.Fatal(err)
	}
	id := p.startRemote(t, "op", "codex", "Long work")
	p.carry(t, true)
	m := p.mirror(t, id)
	p.carry(t, false)

	// A computer before 0.67 would drop the message: refused here.
	err := p.a.st.AddCoordinatorNote("Game", id, "note-1", "Stop and report what is done")
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "older version of Kotel") {
		t.Fatalf("old version: %v", err)
	}
	agents := []NetAgent{{Agent: "codex"}}
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "Ноутбук", Age: PeerFresh + 1, Agents: agents, Version: "0.0.0-preview.67"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.a.st.AddCoordinatorNote("Game", id, "note-1", "Stop and report what is done"); err != ErrNotePeerStale || noteStates(t, p.a.st, id) != "" {
		t.Fatal("stale peer queued a note", err)
	}
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "Ноутбук", Age: 1, Agents: agents, Version: "0.0.0-preview.67"}}); err != nil {
		t.Fatal(err)
	}
	sender := MessageSender{Agent: "claude"}
	if err := p.a.st.AddCoordinatorNote("Game", id, "note-1", "Stop and report what is done", sender); err != nil {
		t.Fatal(err)
	}
	// The same call again is safe; another text with the same id is not.
	if err := p.a.st.AddCoordinatorNote("Game", id, "note-1", "Stop and report what is done"); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if err := p.a.st.AddCoordinatorNote("Game", id, "note-1", "Other"); !errors.Is(err, ErrRejected) {
		t.Fatalf("reused id: %v", err)
	}
	if got := noteStates(t, p.a.st, id); got != "sent" {
		t.Fatalf("giver note %s", got)
	}
	p.carry(t, true)
	if got := noteStates(t, p.b.st, m.ID); got != "pending" {
		t.Fatalf("worker note %s", got)
	}
	assertTaskMessageSender(t, p.a.st, id, "note", "Stop and report what is done", sender)
	assertTaskMessageSender(t, p.b.st, m.ID, "note", "Stop and report what is done", sender)
	var author, text string
	if err := p.b.st.db.QueryRow(`SELECT author,text FROM task_owner_notes WHERE task_id=?`, m.ID).Scan(&author, &text); err != nil || author != AudienceCoordinator || text != "Stop and report what is done" {
		t.Fatalf("worker note %q %q %v", author, text, err)
	}
	if state, err := p.a.st.CoordinatorNoteStatus("Game", "note-1"); err != nil || state != "sent" {
		t.Fatalf("submitted status: %s, %v", state, err)
	}
	var mirrorOp string
	if err := p.b.st.db.QueryRow(`SELECT op_id FROM task_owner_notes WHERE task_id=?`, m.ID).Scan(&mirrorOp); err != nil {
		t.Fatal(err)
	}
	if state, err := p.b.st.CoordinatorNoteStatus("Game", mirrorOp); !errors.Is(err, ErrRejected) || state != "" {
		t.Fatalf("mirror status: %s, %v", state, err)
	}
	feed, err := p.a.st.TaskFeed(id)
	if err != nil {
		t.Fatal(err)
	}
	shown := false
	for _, it := range feed.Items {
		shown = shown || (it.Kind == "note" && it.State == "sent")
	}
	if !shown {
		t.Fatal("sent note not in the window's feed")
	}

	// The task stopped there: the next note comes back refused.
	if _, err := p.b.st.db.Exec(`UPDATE tasks SET state='done' WHERE id=?`, m.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.a.st.AddCoordinatorNote("Game", id, "note-2", "One more thing"); err != nil {
		t.Fatal(err)
	}
	p.carry(t, true)
	p.carry(t, false)
	refused := false
	for _, e := range p.a.events(t, AudienceCoordinator, 0) {
		refused = refused || (e.TaskID == id && e.Kind == "note_refused" && strings.Contains(e.Text, "only a working task"))
	}
	if !refused {
		t.Fatalf("no note_refused: %s", kinds(p.a.events(t, AudienceCoordinator, 0)))
	}
	if got := noteStates(t, p.a.st, id); got != "sent,undelivered" {
		t.Fatalf("giver notes %s", got)
	}
	if state, err := p.a.st.CoordinatorNoteStatus("Game", "note-2"); err != nil || state != "undelivered" {
		t.Fatalf("refused status: %s, %v", state, err)
	}
	if msgs := p.carry(t, true); len(msgs) != 0 {
		t.Fatalf("status lookup queued %d messages", len(msgs))
	}
}

func TestCoordinatorNoteCheckpointOnPairedRun(t *testing.T) {
	for _, tc := range []struct {
		name   string
		now    bool
		before string
	}{{"queue", false, "sent"}, {"fallback", true, "steer_deferred"}} {
		t.Run(tc.name, func(t *testing.T) { checkCoordinatorCheckpoint(t, tc.now, tc.before) })
	}
}

func checkCoordinatorCheckpoint(t *testing.T, now bool, before string) {
	p := newNetPair(t)
	id := p.startRemote(t, "start", "codex", "Long work")
	p.carry(t, true)
	mirror := p.mirror(t, id)
	p.carry(t, false)
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "Ноутбук", Age: 1, Version: "0.0.0-preview.86"}}); err != nil {
		t.Fatal(err)
	}
	run := p.b.launch(t, mirror.ID, "019a0000-0000-7000-8000-0000000000b1")
	check := func(req tasknotes.Request) *tasknotes.Note {
		t.Helper()
		result, err := p.b.st.CheckTaskNotes(run.ID, run.Receipt, req)
		if err != nil {
			t.Fatal(err)
		}
		return result.Note
	}
	if _, err := p.b.st.ReadTask(run.ID, run.Receipt, false); err != nil {
		t.Fatal(err)
	}
	if check(tasknotes.Request{}) != nil || p.b.st.TaskNotesPending(run.ID) {
		t.Fatal("empty checkpoint reported a note")
	}
	correction := strings.Repeat("Уточнение <&> 📝 ", 650) + "последняя строка"
	for range 2 {
		if _, err := p.a.st.SendCoordinatorNote("Game", id, "correction", correction, now); err != nil {
			t.Fatal(err)
		}
	}
	p.carry(t, true)
	if !p.b.st.TaskNotesPending(run.ID) {
		t.Fatal("worker boundary missed the note")
	}
	first := check(tasknotes.Request{})
	if first == nil || first.NextOffset == 0 || *first != *check(tasknotes.Request{}) {
		t.Fatalf("checkpoint did not preserve the page for a retry")
	}
	if _, err := p.b.st.CheckTaskNotes(run.ID, "wrong-receipt", tasknotes.Request{Acknowledge: first.ID}); !errors.Is(err, ErrRejected) {
		t.Fatalf("wrong receipt acknowledged a note: %v", err)
	}
	if _, err := p.b.st.CheckTaskNotes(run.ID, run.Receipt, tasknotes.Request{Acknowledge: "note-unrelated"}); !errors.Is(err, ErrRejected) {
		t.Fatalf("unrelated acknowledgment succeeded: %v", err)
	}
	if _, err := p.b.st.CheckTaskNotes(run.ID, run.Receipt, tasknotes.Request{NoteID: "note-unrelated", Offset: first.NextOffset}); !errors.Is(err, ErrRejected) {
		t.Fatalf("unrelated pagination succeeded: %v", err)
	}
	var text strings.Builder
	for page := first; ; {
		text.WriteString(page.Text)
		if page.NextOffset == 0 {
			break
		}
		page = check(tasknotes.Request{NoteID: first.ID, Offset: page.NextOffset})
	}
	p.carry(t, false)
	if text.String() != correction || noteStates(t, p.a.st, id) != before {
		t.Fatal("note was clipped or confirmed before acknowledgment")
	}
	for range 2 {
		if check(tasknotes.Request{Acknowledge: first.ID}) != nil {
			t.Fatal("duplicate delivery")
		}
	}
	p.carry(t, false)
	if got := noteStates(t, p.a.st, id); got != "delivered" {
		t.Fatalf("coordinator's note state: %s", got)
	}
	p.b.dispose(t, run, DispositionReport, "Finished with the correction")
	if _, err := p.b.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	if intents, err := p.b.st.NextTaskRunIntents(10); err != nil || len(intents) != 0 {
		t.Fatalf("acknowledged note started another run: %v, %v", intents, err)
	}
	p.carry(t, false)
	task, err := p.a.st.TaskByID(id)
	if err != nil || task.State != "done" {
		t.Fatalf("origin did not receive the report: %s, %v", task.State, err)
	}
}

func TestOwnerNoteWaitsForRemoteRun(t *testing.T) {
	p := newNetPair(t)
	id := p.startRemote(t, "start", "codex", "Long work")
	p.carry(t, true)
	m := p.mirror(t, id)
	p.carry(t, false)

	if err := p.a.st.AddOwnerNote(id, "owner-note", "Use blue"); !errors.Is(err, ErrRejected) {
		t.Fatalf("peer without note support: %v", err)
	}
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "Ноутбук", Age: 1, Version: "0.0.0-preview.86"}}); err != nil {
		t.Fatal(err)
	}
	const session = "019a0000-0000-7000-8000-0000000000b1"
	run := p.b.launch(t, m.ID, session)
	for range 2 {
		if err := p.a.st.AddOwnerNote(id, "owner-note", "Use blue"); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.a.st.AddOwnerNote(id, "owner-note-2", "And bigger cells"); err != nil {
		t.Fatal(err)
	}
	feed, err := p.a.st.TaskFeed(id)
	if err != nil {
		t.Fatal(err)
	}
	notes := 0
	for _, item := range feed.Items {
		if item.Kind == "note" && item.Author == AudienceOwner && item.State == "sent" {
			notes++
		}
	}
	if notes != 2 {
		t.Fatalf("queued owner notes: %d", notes)
	}
	if got := strings.Count(kinds(p.a.events(t, AudienceCoordinator, 0)), "owner_note"); got != 2 {
		t.Fatalf("owner note events: %d", got)
	}
	p.carry(t, true)
	if got := noteStates(t, p.b.st, m.ID); got != "pending,pending" {
		t.Fatalf("worker notes %s", got)
	}
	p.b.dispose(t, run, DispositionReport, "Work complete")
	if _, err := p.b.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	next := p.b.launch(t, m.ID, session)
	brief, err := p.b.st.ReadTask(next.ID, next.Receipt, false)
	if err != nil || next.Kind != "note" || brief.OwnerNotes != "Use blue" || brief.HeldReport != "Work complete" {
		t.Fatalf("continuation: %+v, %+v, %v", next, brief, err)
	}
	p.carry(t, false)
	for op, want := range map[string]string{"owner-note": "delivered", "owner-note-2": "queued_remote"} {
		var state string
		if err := p.a.st.db.QueryRow(`SELECT state FROM task_owner_notes WHERE task_id=? AND op_id=?`, id, op).Scan(&state); err != nil || state != want {
			t.Fatalf("origin note %s: %q, %v", op, state, err)
		}
	}
	p.b.dispose(t, next, DispositionReport, "Blue")
	if _, err := p.b.st.FinishTaskRun(next.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	last := p.b.launch(t, m.ID, session)
	brief, err = p.b.st.ReadTask(last.ID, last.Receipt, false)
	if err != nil || last.Kind != "note" || brief.OwnerNotes != "And bigger cells" {
		t.Fatalf("continuation: %+v, %+v, %v", last, brief, err)
	}
	const reportText = "Blue with bigger cells"
	p.b.dispose(t, last, DispositionReport, reportText)
	if _, err := p.b.st.FinishTaskRun(last.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	// The executor finished, but the origin has not received its last
	// note confirmation or the final report. Reopen both stores in that state.
	for _, f := range []*taskFixture{&p.a, &p.b} {
		if err := f.st.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(f.path)
		if err != nil {
			t.Fatal(err)
		}
		f.st = reopened
		t.Cleanup(func() { _ = reopened.Close() })
	}
	updates := p.carry(t, false)
	for _, update := range updates {
		if err := p.a.st.ApplyNet(testBroker, update); err != nil {
			t.Fatal(err)
		}
	}
	if got := noteStates(t, p.a.st, id); got != "delivered,delivered" {
		t.Fatalf("origin notes %s", got)
	}
	for task, st := range map[string]*Store{id: p.a.st, m.ID: p.b.st} {
		feed, err := st.TaskFeed(task)
		if err != nil {
			t.Fatal(err)
		}
		reports := 0
		for _, item := range feed.Items {
			if item.Kind == "report" && item.Text == reportText && item.Verified {
				reports++
			}
		}
		if feed.Task.State != "done" || reports != 1 {
			t.Fatalf("after reconnect: %s, verified final reports: %d", feed.Task.State, reports)
		}
	}
}

func TestSharedNoteDoesNotResumeFinishedExecutor(t *testing.T) {
	p := newNetPair(t)
	id := p.startRemote(t, "start", "codex", "Initial work")
	p.carry(t, true)
	mirror := p.mirror(t, id)
	p.carry(t, false)
	peers := []NetPeer{
		{ID: "dev-b", Name: "Executor", Age: 1, Version: "0.0.0-preview.86"},
		{ID: "dev-c", Name: "Observer", Age: 1},
	}
	if err := p.a.st.SetNetwork(testBroker, HostPeerID, peers); err != nil {
		t.Fatal(err)
	}
	if err := p.a.st.RecordSharedTaskEdits(testBroker, []NetTask{{ID: id, Edit: &brokerapi.TaskEditRevision{}}}); err != nil {
		t.Fatal(err)
	}
	run := p.b.launch(t, mirror.ID, "019a0000-0000-7000-8000-0000000000b2")
	p.b.dispose(t, run, DispositionReport, "Finished")
	if _, err := p.b.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	// The origin has not yet seen the executor's report.
	note := SharedNote{Task: id, ID: "late-note", Text: "Late message"}
	if result, err := p.a.st.AcceptSharedNote(testBroker, "dev-c", note); err != nil || result.State != "queued" {
		t.Fatalf("origin result: %+v %v", result, err)
	}
	in := p.carry(t, true)
	var body netBody
	if len(in) != 1 || json.Unmarshal(in[0].Body, &body) != nil || body.Kind != "note" || body.By == AudienceOwner {
		t.Fatalf("unsupported executor would treat this as an owner follow-up: %+v", body)
	}
	p.carry(t, false)
	if state := noteStates(t, p.a.st, id); state != "undelivered" {
		t.Fatalf("origin note: %s", state)
	}
	if intents, err := p.b.st.NextTaskRunIntents(10); err != nil || len(intents) != 0 {
		t.Fatalf("late note resumed task: %v %v", intents, err)
	}
}

func noteStates(t *testing.T, st *Store, task string) string {
	t.Helper()
	rows, err := st.db.Query(`SELECT state FROM task_owner_notes WHERE task_id=? ORDER BY created_at,rowid`, task)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}
