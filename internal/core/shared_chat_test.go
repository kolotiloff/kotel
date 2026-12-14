package core

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSharedChatPagesAndLiveSuffix(t *testing.T) {
	large := strings.Repeat("🦉\x00", 20000)
	items := []FeedItem{
		{Kind: "task", Author: "owner", Text: "First message"},
		{Kind: "command_end", Text: "Private tool log"},
		{Kind: "text_delta", Run: 1, Author: "worker", Text: large},
		{Kind: "text_delta", Run: 1, Author: "worker", Text: " last fragment"},
	}
	parts := sharedChatParts(items)
	page := sharedChatPage(parts, "", "first", "")
	if page.Before == "" || page.After == "" || page.Parts[len(page.Parts)-1].Item.Text == "" ||
		!strings.HasSuffix(page.Parts[len(page.Parts)-1].Item.Text, "last fragment") {
		t.Fatalf("tail missing pagination or last fragment: start=%d count=%d", page.Start, len(page.Parts))
	}
	var all []SharedChatPart
	for {
		raw, _ := json.Marshal(page)
		if len(raw) > SharedChatPageBytes-120 || !slices.IsSortedFunc(page.Parts, func(a, b SharedChatPart) int { return a.Message - b.Message }) {
			t.Fatalf("page %d encoded to %d bytes or was unordered", page.Start, len(raw))
		}
		all = append(slices.Clone(page.Parts), all...)
		if page.Before == "" {
			break
		}
		page = sharedChatPage(parts, page.Before, "first", "")
	}
	var joined strings.Builder
	for _, part := range all {
		if !utf8.ValidString(part.Item.Text) {
			t.Fatal("page split a Unicode character")
		}
		joined.WriteString(part.Item.Text)
	}
	if joined.String() != "First message"+large+" last fragment" {
		t.Fatalf("page walk returned %d bytes", joined.Len())
	}
	last := sharedChatPage(parts, "", "first", "")
	items[3].Text += " updated"
	updated := sharedChatPage(sharedChatParts(items), "", "next", last.After)
	if len(updated.Parts) != 1 || updated.Start != len(parts)-1 || !strings.HasSuffix(updated.Parts[0].Item.Text, "fragment updated") {
		t.Fatalf("expected only the updated final part, got %d parts at %d", len(updated.Parts), updated.Start)
	}
	items[0].Text = "Revised prefix"
	stale := sharedChatPage(sharedChatParts(items), last.Before, "next", "")
	if stale.State != "changed" {
		t.Fatalf("stale boundary returned %s", stale.State)
	}
}

func TestSharedChatCanonicalReportReplacesStream(t *testing.T) {
	parts := sharedChatParts([]FeedItem{
		{Kind: "text_delta", Run: 1, Text: "Provisional"},
		{Kind: "report", Run: 1, Text: "Final answer", Verified: true, Images: []TaskImage{{ID: "private-image"}}},
		{Kind: "text", Run: 1, Text: "Post-report content", Description: "after_report"},
		{Kind: "question", Run: 2, Text: "Unverified"},
	})
	if len(parts) != 1 || parts[0].Item.Text != "Final answer" || len(parts[0].Item.Images) != 0 {
		t.Fatalf("unexpected transcript: %+v", parts)
	}
}

func TestSharedChatCacheGrant(t *testing.T) {
	f := newTaskFixture(t)
	st := f.st
	publish := []NetPeerTasks{{Peer: "src", Tasks: []NetTask{{ID: "t", Chat: true}}}}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(st.SetNetwork("broker", "self", nil))
	check(st.SetNetTasks(publish))
	page := SharedChatPage{State: "ready", Known: "v1", Parts: []SharedChatPart{{Key: "k1"}, {Key: "k2"}}}
	check(st.RecordSharedChatPage("broker", "self", "src", "t", "", page))
	delta := SharedChatPage{State: "ready", Start: 1, Previous: "k1", Known: "v2", Parts: []SharedChatPart{{Key: "revised"}}}
	check(st.RecordSharedChatPage("broker", "self", "src", "t", "", delta))
	got, err := st.CachedSharedChat("src", "t", "")
	check(err)
	if len(got.Parts) != 2 || got.Parts[1].Key != "revised" || got.Known != "v2" {
		t.Fatal(got)
	}
	// Emulate a saved tail from a client that kept Previous but omitted Before.
	legacy := SharedChatPage{State: "ready", Start: 2, Previous: "k2", Parts: []SharedChatPart{{Key: "k3"}}}
	raw, err := json.Marshal(legacy)
	check(err)
	_, err = st.db.Exec(`UPDATE shared_chat_pages SET page=? WHERE boundary=''`, raw)
	check(err)
	got, err = st.CachedSharedChat("src", "t", "")
	check(err)
	if got.Before != "2.k2" {
		t.Fatalf("cached boundary was lost: %+v", got)
	}
	suffix := SharedChatPage{State: "ready", Start: 3, Previous: "k3", Parts: []SharedChatPart{{Key: "k4"}}}
	check(st.RecordSharedChatPage("broker", "self", "src", "t", "", suffix))
	got, err = st.CachedSharedChat("src", "t", "")
	check(err)
	if got.Start != 2 || got.Before != "2.k2" || len(got.Parts) != 2 {
		t.Fatalf("merging a live suffix lost the cached boundary: %+v", got)
	}
	check(st.SetNetTasks(nil))
	check(st.RecordSharedChatPage("broker", "self", "src", "t", "", page))
	got, err = st.CachedSharedChat("src", "t", "")
	check(err)
	if got.State != "missing" {
		t.Fatal("withdrawn grant exposed stale page")
	}
	check(st.SetNetTasks(publish))
	check(st.RecordSharedChatPage("broker", "self", "src", "t", "", page))
	check(st.SetNetwork("broker", "replacement", nil))
	got, err = st.CachedSharedChat("src", "t", "")
	check(err)
	if got.State != "missing" {
		t.Fatal("changed identity retained old grant")
	}
}

func TestRetainedChatAfterPublicationExpires(t *testing.T) {
	f := newTaskFixture(t)
	st := f.st
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	peers := []NetPeer{{ID: "reader", Age: 0}, {ID: "other", Age: 0}}
	check(st.SetNetwork("broker", "source", peers))
	id := f.start(t, "retained", "codex", "Previously opened")
	tasks, err := st.SharedTasks(time.Now().Add(-time.Hour))
	check(err)
	check(st.RecordSharedTaskEdits("broker", tasks))
	read := func(peer string) string {
		p, err := st.ReadSharedChat("broker", peer, id, "", "", "")
		check(err)
		return p.State
	}
	if read("reader") != "ready" {
		t.Fatal("first authorized read")
	}
	check(st.RecordSharedTaskEdits("broker", nil))
	if read("reader") != "ready" || read("other") != "unavailable" {
		t.Fatal("aged publication leaked or lost access")
	}
	if _, err := st.db.Exec(`UPDATE tasks SET hidden_at=? WHERE id=?`, now(), id); err != nil {
		t.Fatal(err)
	}
	if read("reader") != "unavailable" {
		t.Fatal("hidden transcript remained readable")
	}

	check(st.SetNetTasks([]NetPeerTasks{{Peer: "reader", Name: "Source", Tasks: []NetTask{{ID: "saved", Project: "Game", Chat: true, ChatWrite: true}}}}))
	check(st.RecordSharedChatPage("broker", "source", "reader", "saved", "", SharedChatPage{State: "ready", Retained: true, Known: "v1"}))
	check(st.SetNetTasks(nil))
	// Reading many older pages may evict old history. The retained tail
	// must still open when the source goes away.
	_, err = st.db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<515)
 INSERT INTO shared_chat_pages SELECT 'broker','reader','saved',CAST(i AS TEXT),'{}' FROM n`)
	check(err)
	check(st.RecordSharedChatPage("broker", "source", "reader", "saved", "older", SharedChatPage{State: "ready", Retained: true}))
	reopened, err := Open(f.path)
	check(err)
	defer reopened.Close()
	got, err := reopened.CachedSharedChat("reader", "saved", "")
	check(err)
	window, err := reopened.WindowView("Game", "")
	check(err)
	if got.Known != "v1" || len(window.Shared) != 1 || window.Shared[0].Tasks[0].ChatWrite {
		t.Fatal("retained read-only listing did not survive restart")
	}
	check(reopened.RecordSharedChatPage("broker", "source", "reader", "saved", "", SharedChatPage{State: "unavailable"}))
	got, err = reopened.CachedSharedChat("reader", "saved", "")
	check(err)
	window, err = reopened.WindowView("Game", "")
	check(err)
	if got.State != "missing" || len(window.Shared) != 0 {
		t.Fatal("revoked copy survived")
	}
}

func TestRetainedChatRefreshesStatusAndKeepsHistoryWhenHidden(t *testing.T) {
	source, reader := newTaskFixture(t), newTaskFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(source.st.SetNetwork("broker", "source", []NetPeer{{ID: "reader"}, {ID: "other"}}))
	check(reader.st.SetNetwork("broker", "reader", []NetPeer{{ID: "source"}}))
	id := source.start(t, "retained-status", "codex", "Opening")
	run := source.launch(t, id, "019a0000-0000-7000-8000-000000000001")
	tasks, err := source.st.SharedTasks(time.Now().Add(-time.Hour))
	check(err)
	check(source.st.RecordSharedTaskEdits("broker", tasks))
	publication := []NetPeerTasks{{Peer: "source", Tasks: tasks}}
	check(reader.st.SetNetTasks(publication))
	page, err := source.st.ReadSharedChat("broker", "reader", id, "", "", "")
	check(err)
	if page.State != "ready" || !page.Retained {
		t.Fatalf("opening the shared task failed: %+v", page)
	}
	check(reader.st.RecordSharedChatPage("broker", "reader", "source", id, "", page))
	check(source.st.RecordSharedTaskEdits("broker", nil))
	check(reader.st.SetNetTasks(nil))
	running, err := source.st.ReadSharedChat("broker", "reader", id, "", SharedChatAccessCheck, "")
	check(err)
	if running.Status == nil || running.Status.State != "running" {
		t.Fatalf("running status missing: %+v", running)
	}
	running.Status.WorkerSeen = true
	check(reader.st.RecordSharedChatPage("broker", "reader", "source", id, "", running))
	window, err := reader.st.WindowView("Game", "")
	check(err)
	if len(window.Shared) != 1 || len(window.Shared[0].Tasks) != 1 ||
		!window.Shared[0].RetainedTasks[id] || window.Shared[0].Tasks[0].State != "running" {
		t.Fatalf("expected a retained running card: %+v", window.Shared)
	}
	_, err = reader.st.db.Exec(`UPDATE shared_chat_catalog SET summary=json_set(summary,'$.worker_seen_at',unixepoch()-120) WHERE task=?`, id)
	check(err)
	window, err = reader.st.WindowView("Game", "")
	check(err)
	if window.Shared[0].RetainedTasks[id] {
		t.Fatal("old worker evidence still marked the card as running")
	}
	before, err := reader.st.WindowChanges(context.Background(), "Game", "")
	check(err)

	source.dispose(t, run, DispositionReport, "Verified")
	_, err = source.st.FinishTaskRun(run.ID, cleanExit)
	check(err)
	denied, err := source.st.ReadSharedChat("broker", "other", id, "", SharedChatAccessCheck, "")
	check(err)
	if denied.State != "unavailable" || denied.Status != nil {
		t.Fatalf("status was disclosed without a grant: %+v", denied)
	}
	done, err := source.st.ReadSharedChat("broker", "reader", id, "", SharedChatAccessCheck, "")
	check(err)
	if done.State != "authorized" || done.Status == nil || done.Status.State != "done" || done.Status.FinishedAt == "" {
		t.Fatalf("source did not report the finished task: %+v", done)
	}
	fresh, err := reader.st.ConsumeSharedChatPage("broker", "reader", "source", id, "", 1, done)
	check(err)
	if !fresh {
		t.Fatal("reader did not consume the status reply")
	}
	after, err := reader.st.WindowChanges(context.Background(), "Game", "")
	check(err)
	if before.Window == after.Window {
		t.Fatal("status update did not invalidate the window")
	}
	check(reader.st.RecordSharedChatPage("broker", "reader", "source", id, "", running))
	check(reader.st.SetNetTasks(publication))
	check(reader.st.RecordSharedChatPage("broker", "reader", "source", id, "", page))
	check(reader.st.SetNetTasks(nil))
	window, err = reader.st.WindowView("Game", "")
	check(err)
	if len(window.Shared) != 1 || len(window.Shared[0].Tasks) != 1 {
		t.Fatalf("status update did not reach the window: %+v", window.Shared)
	}
	card := window.Shared[0].Tasks[0]
	workerSeen, retained := window.Shared[0].RetainedTasks[id]
	if !retained || workerSeen || card.State != "done" || card.FinishedAt != done.Status.FinishedAt {
		t.Fatalf("stale data replaced the finished status: %+v", card)
	}

	cachedHistory := func() (summary, transcript string) {
		check(reader.st.db.QueryRow(`SELECT summary FROM shared_chat_catalog WHERE peer='source' AND task=?`, id).Scan(&summary))
		check(reader.st.db.QueryRow(`SELECT page FROM shared_chat_pages WHERE peer='source' AND task=? AND boundary=''`, id).Scan(&transcript))
		return summary, transcript
	}
	summary, transcript := cachedHistory()
	check(reader.st.HideNetTask("source", id))
	window, err = reader.st.WindowView("Game", "")
	check(err)
	if len(window.Shared) != 0 {
		t.Fatalf("hidden card remained in the window: %+v", window.Shared)
	}
	if gotSummary, gotTranscript := cachedHistory(); gotSummary != summary || gotTranscript != transcript {
		t.Fatal("local hide altered the saved summary or transcript")
	}
	current, err := source.st.ReadSharedChat("broker", "reader", id, "", "", "")
	check(err)
	if current.State != "ready" || !slices.ContainsFunc(current.Parts, func(p SharedChatPart) bool {
		return p.Item.Kind == "report" && p.Item.Text == "Verified"
	}) {
		t.Fatalf("local hide affected the source report: %+v", current)
	}
}

func TestPreparedTranscriptKeepsAccessAndCanonicalPages(t *testing.T) {
	f := newTaskFixture(t)
	st := f.st
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(st.SetNetwork("broker", "source", []NetPeer{{ID: "reader", Age: 0}, {ID: "other", Age: 0}}))
	id := f.start(t, "warm-archive", "codex", "Opening")
	r := f.launch(t, id, "019a0000-0000-7000-8000-000000000001")
	for i := 0; i < 140; i++ {
		check(st.AppendTaskRunItem(r.ID, "text", "commentary", strconv.Itoa(i), ""))
	}
	f.dispose(t, r, DispositionReport, "Verified")
	_, err := st.FinishTaskRun(r.ID, cleanExit)
	check(err)
	_, err = st.db.Exec(`INSERT INTO task_owner_notes(id,task_id,op_id,text,state,created_at) VALUES('prepared-note',?,'prepared-note','owner note','delivered',?)`, id, now())
	check(err)
	ctx := context.Background()
	prepared, err := st.PreparePublishedTranscript(ctx, id)
	check(err)
	if !prepared {
		t.Fatal("no prepared pages")
	}
	prepared, err = st.PreparePublishedTranscript(ctx, id)
	check(err)
	if prepared {
		t.Fatal("rebuilt unchanged transcript")
	}
	var grants int
	check(st.db.QueryRow(`SELECT COUNT(*) FROM shared_chat_readers`).Scan(&grants))
	if grants != 0 {
		t.Fatal("preparation created a reader grant")
	}
	denied, err := st.ReadSharedChat("broker", "other", id, "", "", "")
	check(err)
	if denied.State != "unavailable" {
		t.Fatal("preparation granted access to an unpublished task")
	}
	tasks, err := st.SharedTasks(time.Now().Add(-time.Hour))
	check(err)
	check(st.RecordSharedTaskEdits("broker", tasks))
	feed, err := st.taskFeed(id, true)
	check(err)
	pos, err := st.feedPosition(id)
	check(err)
	parts := sharedChatParts(feed.Items)
	key := ""
	for {
		page, err := st.ReadSharedChat("broker", "reader", id, key, "", "")
		check(err)
		want := sharedChatPage(parts, key, pos.version(), "")
		want.Retained = true
		if !reflect.DeepEqual(page, want) {
			t.Fatalf("page differs for boundary %q", key)
		}
		if page.Before == "" {
			break
		}
		key = page.Before
	}
	var localCount int
	check(st.db.QueryRow(`SELECT count(*) FROM transcript_pages WHERE task=? AND kind='local'`, id).Scan(&localCount))
	if localCount == 0 || localCount > transcriptReadAhead {
		t.Fatalf("local page count %d", localCount)
	}
	check(st.RecordSharedTaskEdits("broker", nil))
	denied, err = st.ReadSharedChat("broker", "other", id, "", "", "")
	check(err)
	if denied.State != "unavailable" {
		t.Fatal("cache granted access after publication expired")
	}
}

func TestSharedChatReadsDuringWrite(t *testing.T) {
	f := newTaskFixture(t)
	task := f.start(t, "chat-read", "codex", "committed")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(f.st.SetNetwork("broker", "origin", []NetPeer{{ID: "reader", Age: 0}}))
	published, err := f.st.SharedTasks(time.Now().Add(-time.Hour))
	check(err)
	check(f.st.RecordSharedTaskEdits("broker", published))
	check(f.st.SetNetTasks([]NetPeerTasks{{Peer: "reader", Tasks: []NetTask{{ID: "published", Chat: true}}}}))
	initial, err := f.st.ReadSharedChat("broker", "reader", task, "", "", "")
	check(err)
	if initial.State != "ready" {
		t.Fatal(initial.State)
	}
	reader := mustOpen(t, f.path)
	_, err = reader.db.Exec("PRAGMA busy_timeout=1")
	check(err)
	tx, err := f.st.db.Begin()
	check(err)
	defer tx.Rollback()
	_, err = tx.Exec("UPDATE tasks SET text='uncommitted' WHERE id=?", task)
	check(err)
	if state, err := reader.SharedChatSource("broker", "reader", "published"); err != nil || state != "ready" {
		t.Errorf("reader route blocked: %q %v", state, err)
	}
	if page, err := reader.ReadSharedChat("broker", "reader", task, "", "", ""); err != nil || page.State != "ready" || len(page.Parts) == 0 || page.Parts[0].Item.Text != "committed" {
		t.Errorf("granted transcript blocked: %q %v", page.State, err)
	}
	if page, err := reader.ReadSharedChat("broker", "reader", task, "", initial.Known, ""); err != nil || page.State != "unchanged" {
		t.Errorf("watch blocked: %q %v", page.State, err)
	}
}

func TestSharedChatKeepsLongerPublicStream(t *testing.T) {
	list := "01\n02\n03\n04\n05\n06\n07\n08\n09\n10"
	for _, final := range []bool{false, true} {
		for _, report := range []string{"Done", list} {
			items := []FeedItem{{Kind: "text_delta", Text: list[:12], Run: 1}, {Kind: "text_delta", Text: list[12:], Run: 1}}
			if final {
				items = append(items, FeedItem{Kind: "text", Title: "final_answer", Text: list, Run: 1})
			}
			items = append(items, FeedItem{Kind: "report", Text: report + "\n[Messenger] Tokens of this task so far: 10000", Verified: true, Run: 1})
			parts := sharedChatParts(items)
			if len(parts) == 0 || !strings.HasPrefix(parts[0].Item.Text, list) || (report == list && len(parts) != 1) || (report != list && len(parts) != 2) {
				t.Fatal(parts)
			}
		}
	}
	parts := sharedChatParts([]FeedItem{{Kind: "outcome", State: "failed", Text: "harness_error: private log", Verified: true}})
	if len(parts) != 1 || parts[0].Item.Kind != "outcome" || strings.Contains(parts[0].Item.Text, "private") {
		t.Fatal(parts)
	}
}
