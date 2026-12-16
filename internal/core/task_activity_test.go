package core

import (
	"fmt"
	"testing"
	"time"
)

func TestTaskActivity(t *testing.T) {
	f := newTaskFixture(t)
	id := f.start(t, "op", "claude", "Fix the menu")
	if a, err := f.st.TaskActivity(id); err != nil || a.At != "" || a.Last != "" || a.Tokens != 0 {
		t.Fatalf("fresh %+v %v", a, err)
	}
	r := f.launch(t, id, f.sessionOf(t, id))
	_ = f.st.AppendTaskRunItem(r.ID, "text", "", "Looking at the menu", "")
	_ = f.st.AppendTaskRunItem(r.ID, "tool", "Bash", "go test ./...", "")
	a, err := f.st.TaskActivity(id)
	if err != nil || a.At == "" || a.Last != "Bash: go test ./..." {
		t.Fatalf("tool %+v %v", a, err)
	}
	long := ""
	for len(long) < 1000 {
		long += "слово "
	}
	_ = f.st.AppendTaskRunItem(r.ID, "text", "", long, "")
	if a, _ = f.st.TaskActivity(id); len([]rune(a.Last)) > maxActivityText {
		t.Fatalf("not clipped %d", len([]rune(a.Last)))
	}
	if _, err := f.st.db.Exec(`UPDATE tasks SET usage_input=1200,usage_output=300 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if a, _ = f.st.TaskActivity(id); a.Tokens != 1500 {
		t.Fatalf("tokens %+v", a)
	}
}

func TestRemoteTaskActivity(t *testing.T) {
	p := newNetPair(t)
	id := p.startRemote(t, "op", "codex", "Build")
	p.carry(t, true)
	m := p.mirror(t, id)
	r := p.b.launch(t, m.ID, p.b.sessionOf(t, m.ID))
	_ = p.b.st.AppendTaskRunItem(r.ID, "text", "", "Building the player", "")
	p.carry(t, false)
	if a, err := p.a.st.TaskActivity(id); err != nil || a.At == "" || a.Last != "Building the player" {
		t.Fatalf("remote %+v %v", a, err)
	}
}

func TestCodexRunningCommandAndQuietNoticeStayOnTheTaskRoute(t *testing.T) {
	p := newNetPair(t)
	id := p.startRemote(t, "op", "codex", "Run the checks")
	p.carry(t, true)
	mirror := p.mirror(t, id)
	run := p.b.launch(t, mirror.ID, p.b.sessionOf(t, mirror.ID))

	appendItem := func(kind, key, command string) {
		t.Helper()
		if err := p.b.st.AppendTaskRunItem(run.ID, kind, run.ID+"/"+key, command, ""); err != nil {
			t.Fatal(err)
		}
	}
	assertCommand := func(want string) {
		t.Helper()
		p.carry(t, false)
		local, err := p.b.st.TaskRunningCommand(mirror.ID, false)
		if err != nil || local.Command != want || (local.At != "") != (want != "") {
			t.Fatalf("local command: %+v %v", local, err)
		}
		remote, err := p.a.st.TaskRunningCommand(id, true)
		if err != nil || remote.Command != want || (remote.At != "") != (want != "") {
			t.Fatalf("remote command: %+v %v", remote, err)
		}
	}
	appendItem("command_start", "first", "go test ./...")
	appendItem("command_start", "second", "go vet ./...")
	assertCommand("go vet ./...")
	appendItem("command_end", "second", "")
	assertCommand("go test ./...")
	appendItem("command_end", "first", "")
	assertCommand("")
	if err := p.b.st.NotifyCodexQuiet(run.ID, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	p.carry(t, false)
	events, _, err := p.a.st.TaskEvents("Game", AudienceCoordinator, 0, 50)
	if err != nil || len(events) != 1 || events[0].Kind != TaskEventWorkerQuiet || events[0].TaskID != id {
		t.Fatalf("coordinator events: %+v %v", events, err)
	}
	if events, _, err := p.b.st.TaskEvents("Game", AudienceCoordinator, 0, 50); err != nil || len(events) != 0 {
		t.Fatalf("the executor's coordinator saw the notice: %+v %v", events, err)
	}
	if task, err := p.a.st.TaskByID(id); err != nil || task.State != "running" {
		t.Fatalf("remote task: %+v %v", task, err)
	}
}

func TestLongHarnessFeedAcrossComputers(t *testing.T) {
	p := newNetPair(t)
	id := p.startRemote(t, "op", "codex", "Run the checks")
	p.carry(t, true)
	mirror := p.mirror(t, id)
	run := p.b.launch(t, mirror.ID, p.b.sessionOf(t, mirror.ID))
	appendItem := func(kind, detail string) {
		t.Helper()
		if err := p.b.st.AppendTaskRunItem(run.ID, kind, run.ID+"/runner", "OpenCode", detail); err != nil {
			t.Fatal(err)
		}
	}
	appendItem("command_start", "")
	p.carry(t, false)
	old, err := p.a.st.TaskFeedDelta(id, "")
	if err != nil || old.Cursor == "" {
		t.Fatal(err)
	}
	for step := 1; step <= 450; step++ {
		appendItem("command_progress", fmt.Sprintf("local:harness:%d:start", step))
		if step%40 == 0 {
			p.carry(t, false)
		}
	}
	appendItem("command_end", "")
	p.carry(t, false)
	for st, key := range map[*Store]string{p.a.st: id, p.b.st: mirror.ID} {
		f, err := st.TaskFeed(key)
		if err != nil {
			t.Fatal(err)
		}
		count := map[string]int{}
		var last string
		for _, item := range f.Items {
			count[item.Kind]++
			if item.Kind == "command_progress" {
				last = item.Description
			}
		}
		if count["command_start"] != 1 || count["command_end"] != 1 || count["command_progress"] > harnessHistory || last != "local:harness:450:start" {
			t.Fatalf("counts %v last %q", count, last)
		}
		if key == id {
			live, err := st.TaskFeedDelta(id, old.Cursor)
			if err != nil || live.AppendFrom != 0 || len(live.Items) != len(f.Items) {
				t.Fatal("stale view", err, live.AppendFrom, len(live.Items), len(f.Items))
			}
		}
	}
}

func TestCoordinatorHarnessStopReason(t *testing.T) {
	for failure, reason := range map[string]string{
		"loop_detected: stopped after 3 identical tool errors (run_command)": "the worker stopped after repeated tool errors before submitting a report",
		"max_steps":     "the worker reached its step limit before submitting a report",
		"loop_detected": "the worker stopped after repeated tool calls before submitting a report",
	} {
		ev := RunEvidence{ExitObserved: true, ExitCode: 1, Detail: failure}
		if got := failedRunWhy(ev, true, ""); got != reason {
			t.Fatalf("%q got %q", failure, got)
		}
		if got := failedRunWhy(ev, false, ""); got == reason {
			t.Fatal("trusted unbound failure")
		}
	}
}

func TestHarnessCommandDelivery(t *testing.T) {
	for _, owner := range []bool{false, true} {
		p := newNetPair(t)
		id, created, err := p.a.st.StartTask(StartTaskRequest{Project: "Game", OpID: "operation", Computer: "dev-b", Provider: "codex", Text: "Check", ByOwner: owner})
		if err != nil || !created {
			t.Fatal(err)
		}
		p.carry(t, true)
		mirror := p.mirror(t, id)
		run := p.b.launch(t, mirror.ID, p.b.sessionOf(t, mirror.ID))
		const detail = "local:harness:1:bash_pending:100:python"
		const text = "run_command python check.py --seed 7"
		if err := p.b.st.AppendTaskRunItem(run.ID, "command_progress", "runner", text, detail); err != nil {
			t.Fatal(err)
		}
		p.carry(t, false)
		f, err := p.a.st.TaskFeed(id)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, item := range f.Items {
			if item.Description == detail {
				found = true
				if owner && item.Text != text || !owner && item.Text != "" {
					t.Fatalf("owner %t got %q", owner, item.Text)
				}
				if len(sharedChatParts([]FeedItem{item})) != 0 {
					t.Fatal("command exposed to shared chat")
				}
			}
		}
		if !found {
			t.Fatal("missing normalized action")
		}
	}
}
