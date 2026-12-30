package mcp

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// T-120: the background watch exits when an event of its project arrives,
// and only then; another project's events do not wake it.
func TestCoordinatorWatchExitsOnAnEvent(t *testing.T) {
	old := coordinatorWatchPoll
	coordinatorWatchPoll = 20 * time.Millisecond
	defer func() { coordinatorWatchPoll = old }()
	root := t.TempDir()
	st := newCoordinatorStoreAt(t, root)
	reader, err := core.OpenTaskEventReader(filepath.Join(root, "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var out bytes.Buffer
	done := make(chan error, 1)
	watchCtx, cancelWatch := context.WithCancel(context.Background())
	defer cancelWatch()
	go func() { done <- watchCoordinator(watchCtx, reader.TaskEvents, "Game", 0, &out) }()
	other, _, err := st.StartTask(core.StartTaskRequest{Project: "Other", OpID: "o", Provider: "claude", Text: "other work"})
	if err != nil {
		t.Fatal(err)
	}
	finishRun(t, st, other, core.DispositionAsk, "other question")
	select {
	case <-done:
		t.Fatalf("woken by another project: %s", out.String())
	case <-time.After(200 * time.Millisecond):
	}
	mine, _, _ := st.StartTask(core.StartTaskRequest{Project: "Game", OpID: "m", Provider: "claude", Text: "mine"})
	finishRun(t, st, mine, core.DispositionAsk, "a question")
	select {
	case err := <-done:
		if err != nil || !strings.Contains(out.String(), "new event") || !strings.Contains(out.String(), "after=0") {
			t.Fatalf("%v %q", err, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the watch did not exit on the event")
	}
	// With nothing new it ends when its time is up and says so.
	out.Reset()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, cursor, _ := st.TaskEvents("Game", core.AudienceCoordinator, 0, 100)
	if err := watchCoordinator(ctx, reader.TaskEvents, "Game", cursor, &out); err != nil || !strings.Contains(out.String(), "no new events") {
		t.Fatalf("%v %q", err, out.String())
	}
}

func TestCoordinatorWatchReadsThroughWALWriter(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "queue.sqlite")
	st := newCoordinatorStoreAt(t, root)
	task, _, err := st.StartTask(core.StartTaskRequest{Project: "Game", OpID: "work", Provider: "claude", Text: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	finishRun(t, st, task, core.DispositionReport, "committed before the other project wrote")
	lock := holdSQLiteLock(t, path, "BEGIN IMMEDIATE")
	defer lock()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- CoordinatorWatchMain(path, []string{"--project", "Game", "--after", "0"}, &out)
	}()
	select {
	case err := <-done:
		if err != nil || !strings.Contains(out.String(), "(report)") {
			t.Fatalf("watch: %v, %q", err, out.String())
		}
	case <-time.After(4 * time.Second):
		t.Fatal("could not read the committed event while the writer held its transaction")
	}
}

func TestCoordinatorWatchRetriesBusyWithoutMovingCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollback.sqlite")
	db, err := sql.Open("sqlite", filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE fixture (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	release := holdSQLiteLock(t, path, "BEGIN EXCLUSIVE")
	_, err = db.Exec(`SELECT id FROM fixture`)
	release()
	if !sqliteBusy(err) {
		t.Fatalf("expected a real SQLITE_BUSY, got %v", err)
	}
	busy := fmt.Errorf("read fixture: %w", err)
	old := coordinatorWatchPoll
	coordinatorWatchPoll = 10 * time.Millisecond
	defer func() { coordinatorWatchPoll = old }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var out bytes.Buffer
	attempts := 0
	read := func(_ context.Context, project, audience string, after int64, _ int) ([]core.TaskEvent, int64, error) {
		if project != "Game" || audience != core.AudienceCoordinator || after != 42 {
			t.Fatalf("watch changed scope or cursor: %s %s %d", project, audience, after)
		}
		attempts++
		if attempts < 3 {
			return nil, after, busy
		}
		return []core.TaskEvent{{Seq: 51, Kind: "report"}}, 51, nil
	}
	if err := watchCoordinator(ctx, read, "Game", 42, &out); err != nil || attempts != 3 || !strings.Contains(out.String(), "after=42") {
		t.Fatalf("watch recovery: attempts %d, %v, %q", attempts, err, out.String())
	}
	out.Reset()
	ended, stop := context.WithCancel(context.Background())
	defer stop()
	read = func(context.Context, string, string, int64, int) ([]core.TaskEvent, int64, error) {
		stop()
		return nil, 42, busy
	}
	if err := watchCoordinator(ended, read, "Game", 42, &out); err != nil || !strings.Contains(out.String(), "could not check") || !strings.Contains(out.String(), "cursor 42") {
		t.Fatalf("watch ended during lock: %v, %q", err, out.String())
	}
}

func TestCoordinatorWatchDoesNotCreateAMissingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.sqlite")
	var out bytes.Buffer
	if err := CoordinatorWatchMain(path, []string{"--project", "Game", "--after", "0"}, &out); err == nil || !strings.Contains(err.Error(), "read coordinator events") {
		t.Fatalf("expected a database read error, got %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing queue should not be created: %v", err)
	}
}

func holdSQLiteLock(t *testing.T, path, begin string) func() {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(begin); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return func() {
		_, _ = db.Exec("ROLLBACK")
		_ = db.Close()
	}
}

func TestCoordinatorWatchLineIsQuoted(t *testing.T) {
	t.Setenv(CoordinatorProgramVariable, "/Applications/Agent Messenger.app/Contents/MacOS/messenger")
	line := coordinatorWatchLine("/Users/o/data dir/queue.sqlite", "Game's")
	want := `'/Applications/Agent Messenger.app/Contents/MacOS/messenger' --root '/Users/o/data dir' coordinator-watch --project 'Game'\''s' --after CURSOR`
	if line != want {
		t.Fatalf("got  %s\nwant %s", line, want)
	}
}

func TestCoordinatorWatchWakesForOverdueRestartWithoutWriting(t *testing.T) {
	root := t.TempDir()
	store := newCoordinatorStoreAt(t, root)
	if err := store.NoteMacUpdateRestart(time.Now().Add(-3 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, cursor, err := store.TaskEvents("Game", core.AudienceCoordinator, 0, 10)
	if err != nil || cursor == 0 {
		t.Fatalf("restart event: %d %v", cursor, err)
	}
	var out bytes.Buffer
	if err := CoordinatorWatchMain(filepath.Join(root, "queue.sqlite"), []string{"--project", "Game", "--after", strconv.FormatInt(cursor, 10)}, &out); err != nil || !strings.Contains(out.String(), "planned restart deadline passed") {
		t.Fatalf("watch: %v %q", err, out.String())
	}
	events, _, err := store.TaskEvents("Game", core.AudienceCoordinator, cursor, 10)
	if err != nil || len(events) != 0 {
		t.Fatalf("watch wrote additional events: %+v %v", events, err)
	}
}

// Row 28: clients cut long instructions short, so the watch command comes
// first and every wait and tasks result carries it with the cursor in place.
func TestWatchCommandComesFirstAndInResults(t *testing.T) {
	watch := "messenger coordinator-watch --project 'Game' --after CURSOR"
	if note := watchNote(watch); !strings.HasPrefix(note, "Background watch command") || !strings.Contains(note, watch) {
		t.Fatalf("note %q", note)
	}
	c := &coordinator{watch: watch, clientName: "claude-code"}
	got := c.withWatch(map[string]any{"cursor": int64(42)}, 42)["watch"]
	if got != "messenger coordinator-watch --project 'Game' --after 42" {
		t.Fatalf("watch %v", got)
	}
	if _, ok := (&coordinator{}).withWatch(map[string]any{}, 1)["watch"]; ok {
		t.Fatal("watch without a command")
	}
}

// Each provider gets the current cursor and its own event delivery instructions.
func TestCoordinatorWaitingMode(t *testing.T) {
	for name, mechanism := range map[string]string{"codex": "--wake-codex", "Codex Desktop": "--wake-codex", "codex-mcp-client": "--wake-codex", "grok-build": "native Grok Build monitor", "cursor": "native Grok Build monitor", "Google Antigravity": "exact task ID", "agy": "exact task ID", "antigravity-client": "exact task ID", "cursor-vscode": "notify_on_output", "claude-code": "background watch for Claude Code", "unknown": "", "": ""} {
		t.Run(name, func(t *testing.T) {
			st := newCoordinatorStore(t)
			client := startCoordinatorWithWatch(t, st, "Game", "messenger coordinator-watch --after CURSOR")
			client.send(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": name}})
			response, _ := client.expect(1, 2*time.Second)
			instructions := response["result"].(map[string]any)["instructions"].(string)
			if mechanism != "" && !strings.Contains(instructions, mechanism) {
				t.Fatal(instructions)
			}
			check := func(result map[string]any) {
				command, ok := result["watch"].(string)
				if mechanism == "" {
					if ok || result["waiting"] != activeWaitInstructions {
						t.Fatal(result)
					}
					return
				}
				if !ok || !strings.Contains(command, fmt.Sprintf("--after %v", result["cursor"])) || !strings.Contains(instructions, result["waiting"].(string)) {
					t.Fatal(result)
				}
				if (name != "claude-code") != strings.Contains(command, "--owner-chat") || strings.Contains(command, "--wake-codex") != (mechanism == "--wake-codex") {
					t.Fatal(command)
				}
			}
			var tasks, waited map[string]any
			if _, ok := client.tool("tasks", map[string]any{}, &tasks); !ok {
				t.Fatal(tasks)
			}
			check(tasks)
			var same map[string]any
			if _, ok := client.tool("tasks", map[string]any{"if_version": tasks["version"]}, &same); !ok || same["unchanged"] != true {
				t.Fatal(same)
			}
			reminder, _ := same["waiting"].(string)
			if reminder == "" || len(reminder) >= len(tasks["waiting"].(string)) || same["watch"] != tasks["watch"] || same["cursor"] != tasks["cursor"] {
				t.Fatal(same)
			}
			if _, ok := client.tool("wait", map[string]any{"after": tasks["cursor"], "timeout_seconds": 1}, &waited); !ok {
				t.Fatal(waited)
			}
			check(waited)
		})
	}
	c := &coordinator{watch: "messenger coordinator-watch --after CURSOR"}
	if got := c.withWatch(map[string]any{}, 7); got["watch"] != nil || got["waiting"] != activeWaitInstructions {
		t.Fatalf("unknown client was offered background wake: %v", got)
	}
}

// Other tools can describe the watch without consuming the first wait reply.
// A different delivery mechanism needs its own full instructions.
func TestRepeatedWaitGuidance(t *testing.T) {
	c := &coordinator{watch: "kotel coordinator-watch --after CURSOR", chat: "chat-0000000000000001", w: io.Discard}
	for i, step := range []struct {
		client string
		full   bool
	}{
		{"codex", true}, {"Codex Desktop", false},
		{"antigravity", true}, {"agy", false},
		{"unknown", true}, {"unknown", false}, {"codex", true},
	} {
		c.clientName = step.client
		cursor := int64(i + 1)
		ordinary := c.withWatch(map[string]any{}, cursor)
		result := map[string]any{"cursor": cursor}
		c.respondWait([]byte("1"), result, cursor, "")
		full := result["waiting"] == ordinary["waiting"]
		if full != step.full || result["watch"] != ordinary["watch"] {
			t.Fatalf("%s at %d: full=%t watch=%v", step.client, cursor, full, result["watch"])
		}
		if reminder := result["waiting"].(string); !full && (reminder == "" || len(reminder) > 160) {
			t.Fatalf("unexpected reminder %q", reminder)
		}
		started := map[string]any{}
		c.respondTool([]byte("2"), "start_task", started, unreadEventNotice{}, "")
		// The first wait in each mode must not consume the first launch's guidance.
		startGuide, _ := started["waiting"].(string)
		if (startGuide == ordinary["waiting"]) != step.full || startGuide == "" || (!step.full && len(startGuide) > 160) {
			t.Fatalf("%s start guidance after wait at %d: %s", step.client, cursor, startGuide)
		}
		if started["watch"] != ordinary["watch"] || started["cursor"] != cursor {
			t.Fatalf("%s start command after wait at %d: %v", step.client, cursor, started)
		}
		if started["watch"] == nil {
			next := fmt.Sprint(started["next"])
			if !strings.Contains(next, fmt.Sprintf("after=%d", cursor)) || !strings.Contains(next, "timeout_seconds") {
				t.Fatalf("active wait command: %s", next)
			}
		}
	}
}

func TestStartAcknowledgmentPreservesPendingReports(t *testing.T) {
	st := newCoordinatorStore(t)
	const chat = "chat-0000000000000001"
	t.Setenv(CoordinatorChatVariable, chat)
	c := startCoordinatorWithWatch(t, st, "Game", "kotel coordinator-watch --after CURSOR")
	c.send(100, "initialize", map[string]any{"clientInfo": map[string]string{"name": "codex"}})
	c.expect(100, 2*time.Second)
	historical, _, err := st.StartTask(core.StartTaskRequest{Project: "Game", OpID: "older-task", Provider: "codex", Text: "Previous fixture"})
	if err != nil {
		t.Fatal(err)
	}
	finishRun(t, st, historical, core.DispositionReport, "Previous fixture passed")
	if _, ok := c.tool("start_task", map[string]any{"op_id": "invalid", "agent": "codex", "text": ""}, nil); ok {
		t.Fatal("invalid start succeeded")
	}
	var list struct {
		Waiting string
		Cursor  int64
	}
	if text, ok := c.tool("tasks", nil, &list); !ok {
		t.Fatal(text)
	}
	initial := list.Cursor
	if initial <= 0 {
		t.Fatal("expected a nonzero starting cursor from tasks")
	}

	start := func(op string, full bool, cursor int64) map[string]any {
		t.Helper()
		var result map[string]any
		if text, ok := c.tool("start_task", map[string]any{"op_id": op, "agent": "codex", "text": "Test the fixture"}, &result); !ok {
			t.Fatal(text)
		}
		wantCommand := fmt.Sprintf("kotel coordinator-watch --after %d --owner-chat %s --wake-codex", cursor, shellWord(chat))
		if result["watch"] != wantCommand || result["cursor"] != float64(cursor) {
			t.Fatalf("start %s watch = %v, want %s", op, result["watch"], wantCommand)
		}
		waiting, _ := result["waiting"].(string)
		fullGuide := list.Waiting
		if full && !strings.Contains(waiting, fullGuide) {
			t.Fatalf("first start omitted the full waiting guide: %q", waiting)
		}
		if !full && (waiting == "" || len(waiting) >= len(fullGuide)) {
			t.Fatalf("repeat start expected a short reminder, got %q", waiting)
		}
		return result
	}
	first := start("first", true, initial)
	finishRun(t, st, first["task_id"].(string), core.DispositionReport, "First fixture passed")
	// The first task has finished, but its report has not reached wait yet.
	var later waitResult
	if text, ok := c.tool("tasks", nil, &later); !ok || later.Cursor <= initial {
		t.Fatalf("expected a newer task list snapshot: %s", text)
	}
	second := start("second", false, initial)
	if second["created"] != true {
		t.Fatalf("second assignment: %v", second)
	}
	var report waitResult
	if text, ok := c.tool("wait", map[string]any{"after": second["cursor"], "timeout_seconds": 1}, &report); !ok {
		t.Fatal(text)
	}
	if len(report.Events) != 1 || report.Events[0].TaskID != first["task_id"] || report.Events[0].Text != "First fixture passed" || report.Cursor <= initial {
		t.Fatalf("pending report: %+v", report)
	}
	replay := start("second", false, report.Cursor)
	if replay["created"] != false || replay["task_id"] != second["task_id"] {
		t.Fatalf("replayed launch: %v", replay)
	}
}

func TestFollowupGuidanceUsesDeliveredMode(t *testing.T) {
	c := &coordinator{watch: "kotel coordinator-watch --after CURSOR", chat: "chat-0000000000000001", w: io.Discard}
	for _, step := range []struct {
		client, tool string
		cursor       int64
		full         bool
	}{
		{"codex", "start_task", 0, true},
		{"codex", "answer", 0, false},
		{"unknown", "continue_task", 0, true},
		{"unknown", "answer", 0, false},
		{"agy", "wait", 12, true},
		{"agy", "continue_task", 12, false},
		{"codex", "answer", 12, true},
		{"codex", "continue_task", 12, false},
	} {
		c.clientName = step.client
		want := c.withWatch(map[string]any{}, step.cursor)
		reply := map[string]any{}
		if step.tool == "wait" {
			reply["cursor"] = step.cursor
			c.respondWait([]byte("1"), reply, step.cursor, "")
		} else {
			c.respondTool([]byte("1"), step.tool, reply, unreadEventNotice{}, "")
		}
		guide, _ := reply["waiting"].(string)
		if guide == "" || (guide == want["waiting"]) != step.full || (!step.full && len(guide) > 160) {
			t.Fatalf("%s/%s: unexpected waiting guide %q", step.client, step.tool, guide)
		}
		if reply["cursor"] != step.cursor || reply["watch"] != want["watch"] {
			t.Fatalf("%s/%s: wrong cursor or command: %v", step.client, step.tool, reply)
		}
		if step.tool != "wait" && want["watch"] == nil {
			next, _ := reply["next"].(string)
			if !strings.Contains(next, fmt.Sprintf("after=%d", step.cursor)) || !strings.Contains(next, "timeout_seconds") || !strings.Contains(next, "if_owner") {
				t.Fatalf("active wait: %s", next)
			}
		}
	}
}

// A new coordinator can resume an existing task before its own first start
// or wait. A later listing can include a report it still needs to receive.
func TestInheritedFollowupPreservesPendingReport(t *testing.T) {
	for _, name := range []string{"answer", "continue_task"} {
		t.Run(name, func(t *testing.T) {
			st := newCoordinatorStore(t)
			id, _, err := st.StartTask(core.StartTaskRequest{Project: "Game", OpID: "previous-coordinator", Provider: "codex", Text: "Check fixture"})
			if err != nil {
				t.Fatal(err)
			}
			c := startCoordinator(t, st, "Game")
			args := map[string]any{"task_id": id, "op_id": "follow", "text": "Check the small fixture"}
			if _, ok := c.tool(name, args, nil); ok {
				t.Fatal("invalid follow-up succeeded before the first run finished")
			}
			if name == "answer" {
				finishRun(t, st, id, core.DispositionAsk, "Which fixture?")
				task, err := st.TaskByID(id)
				if err != nil || task.OpenQuestion == nil {
					t.Fatalf("expected an open question: %v", err)
				}
				args["question_id"] = task.OpenQuestion.ID
			} else {
				finishRun(t, st, id, core.DispositionReport, "First pass")
			}
			var initial waitResult
			if text, ok := c.tool("tasks", nil, &initial); !ok || initial.Cursor <= 0 {
				t.Fatalf("expected a nonzero starting cursor: %s", text)
			}
			var first map[string]any
			if text, ok := c.tool(name, args, &first); !ok || first["cursor"] != float64(initial.Cursor) {
				t.Fatalf("follow-up lost the initial cursor: %s", text)
			}
			finishRun(t, st, id, core.DispositionReport, "Small fixture passed")
			var later waitResult
			if text, ok := c.tool("tasks", nil, &later); !ok || later.Cursor <= initial.Cursor {
				t.Fatalf("expected the early report in the newer snapshot: %s", text)
			}
			var replay map[string]any
			if text, ok := c.tool(name, args, &replay); !ok || replay["cursor"] != first["cursor"] {
				t.Fatalf("replayed follow-up skipped the pending report: %s", text)
			}
			var report waitResult
			if text, ok := c.tool("wait", map[string]any{"after": replay["cursor"], "timeout_seconds": 1}, &report); !ok ||
				len(report.Events) != 1 || report.Events[0].TaskID != id || report.Events[0].Kind != "report" || report.Events[0].Text != "Small fixture passed" || report.Cursor != later.Cursor {
				t.Fatalf("pending report: %s", text)
			}
		})
	}
}

func TestCursorCoordinatorReceivesQuestionAndReport(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinatorWithWatch(t, st, "Game", "messenger coordinator-watch --after CURSOR")
	c.send(1, "initialize", map[string]any{"clientInfo": map[string]any{"name": "cursor"}})
	c.expect(1, 2*time.Second)
	var started map[string]any
	if _, ok := c.tool("start_task", map[string]any{"op_id": "cursor-start", "agent": "codex", "text": "Build a fixture"}, &started); !ok || !strings.Contains(fmt.Sprint(started["waiting"]), "native Grok Build monitor") {
		t.Fatal(started)
	}
	task := started["task_id"].(string)
	c.next++
	waitID := c.next
	c.send(waitID, "tools/call", map[string]any{"name": "wait", "arguments": map[string]any{"after": 0, "timeout_seconds": 30}})
	c.none(waitID, 100*time.Millisecond)
	finishRun(t, st, task, core.DispositionAsk, "Which fixture?")
	response, _ := c.expect(waitID, 3*time.Second)
	var question waitResult
	decodeTool(t, response, &question)
	if len(question.Events) != 1 || question.Events[0].Kind != "question" {
		t.Fatal(question)
	}
	var answered map[string]any
	if text, ok := c.tool("answer", map[string]any{"task_id": task, "question_id": question.Events[0].QuestionID, "op_id": "cursor-answer", "text": "The small fixture"}, &answered); !ok {
		t.Fatal(text)
	}
	waiting, _ := answered["waiting"].(string)
	startWatch, _ := started["watch"].(string)
	watch := strings.Replace(startWatch, "--after 0 ", fmt.Sprintf("--after %d ", question.Cursor), 1)
	if watch == startWatch || answered["answered"] != true || answered["cursor"] != float64(question.Cursor) || answered["watch"] != watch || waiting == "" || len(waiting) > 160 {
		t.Fatal(answered)
	}
	finishRun(t, st, task, core.DispositionReport, "Fixture built")
	var report waitResult
	if _, ok := c.tool("wait", map[string]any{"after": answered["cursor"], "timeout_seconds": 1}, &report); !ok || len(report.Events) != 1 || report.Events[0].Kind != "report" || report.Events[0].Text != "Fixture built" || report.Cursor <= question.Cursor {
		t.Fatal(report)
	}
}

func TestEventWatchStopsWhenProjectOwnerChanges(t *testing.T) {
	root := t.TempDir()
	st := newCoordinatorStoreAt(t, root)
	chat, err := core.NewChatID()
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = st.ClaimCoordinator("Game", chat, platform.Observation{})
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--project", "Game", "--after", "0", "--owner-chat", chat}
	db := filepath.Join(root, "queue.sqlite")
	lockPath := filepath.Join(root, "watch-"+chat+".lock")
	held, err := platform.Acquire(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := CoordinatorWatchMain(db, args, io.Discard)
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(duplicate, platform.ErrAlreadyRunning) {
		t.Fatalf("second watch: %v", duplicate)
	}
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- CoordinatorWatchMain(db, args, &out) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(lockPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("watch did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	other, err := core.NewChatID()
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = st.ClaimCoordinator("Game", other, platform.Observation{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || out.Len() != 0 {
			t.Fatalf("superseded watch: %v %q", err, out.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("superseded watch still running")
	}
}
