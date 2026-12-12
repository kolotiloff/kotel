package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPagedSharedHistory(t *testing.T) {
	origin, reader := newTaskFixture(t), newTaskFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(origin.st.SetNetwork("net", "source", []NetPeer{{ID: "reader"}, {ID: "other"}}))
	must(reader.st.SetNetwork("net", "reader", []NetPeer{{ID: "source", Name: "Source", Ready: &NetReady{SharedHistory: true, Projects: []string{"Game"}}}}))
	var ids []string
	for i := 0; i < 16; i++ {
		id := origin.start(t, fmt.Sprintf("archive-%d", i), "codex", fmt.Sprintf("Task %d", i))
		ids = append(ids, id)
		_, err := origin.st.CancelTask(id)
		must(err)
		must(origin.st.SetTaskArchive(id, "archive", 0))
	}
	_, err := origin.st.db.Exec(`UPDATE tasks SET created_at='2001-01-01T00:00:00Z',text='PRIVATE_BODY'`)
	must(err)
	_, err = origin.st.db.Exec("UPDATE tasks SET hidden_at=? WHERE id=?", now(), ids[15])
	must(err)
	must(origin.st.SetTaskArchive(ids[14], "remove", 1))
	published, err := origin.st.SharedTasks(time.Time{})
	must(err)
	for _, item := range published {
		if item.ID == ids[13] {
			must(origin.st.RecordSharedTaskEdits("net", []NetTask{item}))
		}
	}
	q := SharedHistoryQuery{Project: "Game"}
	request := func(q SharedHistoryQuery) SharedHistoryPage {
		t.Helper()
		page, err := origin.st.ReadSharedHistory("net", "source", "reader", q)
		must(err)
		if page.State != "ready" {
			t.Fatal(page.State)
		}
		return page
	}
	first := request(q)
	if len(first.Tasks) != 10 || first.Tasks[0].ID != ids[12] || first.Next != ids[3] {
		t.Fatalf("first page %+v", first)
	}
	raw, err := json.Marshal(first)
	must(err)
	if strings.Contains(string(raw), "PRIVATE_BODY") {
		t.Fatal("transcript in archive index")
	}
	for _, id := range []string{ids[2], ids[14], ids[15]} {
		page, err := origin.st.ReadSharedChat("net", "reader", id, "", "", "")
		must(err)
		if page.State != "unavailable" {
			t.Fatal("unlisted or hidden chat was disclosed")
		}
	}
	if other, err := origin.st.ReadSharedChat("net", "other", ids[12], "", "", ""); err != nil || other.State != "unavailable" {
		t.Fatal("grant reached a different peer")
	}
	page, err := reader.st.RecordSharedHistory("net", "reader", "source", q, first)
	must(err)
	if len(page.Tasks) != 10 {
		t.Fatal(page.State)
	}
	view, err := reader.st.WindowView("Game", "")
	must(err)
	if len(view.HistoryPeers) != 1 || len(view.Shared) != 0 {
		t.Fatal("unopened history was loaded on refresh")
	}
	checks, err := reader.st.TakeSharedChatChecks("net", "reader")
	must(err)
	if len(checks) != 0 {
		t.Fatal("index triggered transcript checks")
	}
	if state, err := reader.st.SharedNoteSource("net", "source", ids[12]); err != nil || state == "ready" {
		t.Fatal("read-only title granted write access")
	}
	actual, err := origin.st.ReadSharedChat("net", "reader", ids[12], "", "", "")
	must(err)
	if actual.State != "ready" || len(actual.Parts) == 0 || actual.Parts[0].Item.Text != "PRIVATE_BODY" {
		t.Fatal("selected transcript missing")
	}
	must(reader.st.RecordSharedChatPage("net", "reader", "source", ids[12], "", actual))
	must(reader.st.SetNetTasks(nil))
	view, err = reader.st.WindowView("Game", "")
	must(err)
	if len(view.Shared) != 1 || len(view.Shared[0].Tasks) != 1 {
		t.Fatal("selection failed to retain exactly one chat")
	}
	must(origin.st.SetTaskArchive(first.Next, "remove", 1))
	last := request(SharedHistoryQuery{Project: "Game", Before: first.Next})
	if last.Next != "" || len(last.Tasks) != 3 || last.Tasks[2].ID != ids[0] {
		t.Fatal("hidden cursor skipped history")
	}
	if filtered := request(SharedHistoryQuery{Project: "Game", Agent: "claude"}); len(filtered.Tasks) != 0 {
		t.Fatal("agent filter ignored")
	}
	if filtered := request(SharedHistoryQuery{Project: "Game", Computer: "other"}); len(filtered.Tasks) != 0 {
		t.Fatal("computer filter ignored")
	}
	if page, err := reader.st.RecordSharedHistory("net", "reader", "source", SharedHistoryQuery{Project: "Game", Agent: "claude"}, first); err != nil || page.State != "unavailable" {
		t.Fatal("inconsistent page accepted")
	}
	must(reader.st.SetNetwork("net", "reader", []NetPeer{{ID: "source", Name: "Source"}}))
	if page, err := reader.st.RecordSharedHistory("net", "reader", "source", q, first); err != nil || page.State != "unavailable" {
		t.Fatal("late headers reached an unadvertised project")
	}
	must(reader.st.SetNetwork("net", "replacement", nil))
	old, err := reader.st.RecordSharedHistory("net", "reader", "source", q, first)
	must(err)
	if old.State != "unavailable" {
		t.Fatal("late headers crossed membership change")
	}
}

func TestSharedCardBudget(t *testing.T) {
	f := newTaskFixture(t)
	live := f.start(t, "live", "claude", "Open")
	for i := 0; i < 24; i++ {
		id := f.start(t, fmt.Sprintf("arch-%02d", i), "codex", "archive")
		if _, err := f.st.CancelTask(id); err != nil {
			t.Fatal(err)
		}
		if err := f.st.SetTaskArchive(id, "archive", 0); err != nil {
			t.Fatal(err)
		}
	}
	cards, err := f.st.SharedTasks(time.Time{})
	if err != nil || len(cards) != 21 || cards[20].ID != live {
		t.Fatalf("expected 20 archive cards plus live work, got %d, %v", len(cards), err)
	}
}
