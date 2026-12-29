package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestNativeAttachmentReadsAreScopedToTheListedRun(t *testing.T) {
	st, err := core.Open(filepath.Join(t.TempDir(), "queue.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old := core.TemporaryFolder
	core.TemporaryFolder = func(string) bool { return false }
	t.Cleanup(func() { core.TemporaryFolder = old })
	folder := t.TempDir()
	if err := st.CreateProject("Game", folder); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetComputerAgent("antigravity", exe, "", "worker"); err != nil {
		t.Fatal(err)
	}
	task, _, err := st.StartTask(core.StartTaskRequest{
		Project: "Game", Provider: "antigravity", OpID: "start", ByOwner: true, Text: "Compare the inputs",
		Attachments: []core.TaskAttachment{
			{Path: "empty", Dir: true},
			{Path: "message-attachments/1/panel.png", Data: []byte("first")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := func() *storeTaskSink {
		t.Helper()
		runs, err := st.NextTaskRunIntents(1)
		if err != nil || len(runs) != 1 {
			t.Fatalf("expected one run: %v, %v", runs, err)
		}
		run, _, err := st.BeginTaskRun(runs[0], "fixture-"+runs[0])
		if err != nil {
			t.Fatal(err)
		}
		if err := st.RecordTaskRunProcess(run.ID, platform.Observation{PID: 9, PGID: 9, BootID: "fixture", StartToken: "fixture"}); err != nil {
			t.Fatal(err)
		}
		if err := st.BindTaskSession(run.ID, "10000000-0000-4000-8000-000000000001"); err != nil {
			t.Fatal(err)
		}
		return &storeTaskSink{store: st, run: run.ID, receipt: run.Receipt}
	}
	list := func(sink *storeTaskSink, want ...string) {
		t.Helper()
		raw, refs, err := sink.ReadNativeTask()
		if err != nil || !slices.Equal(refs, want) {
			t.Fatalf("attachment references: %q, %v", refs, err)
		}
		if plain, err := sink.ReadTask(true); err != nil || plain != raw {
			t.Fatalf("ordinary and native task JSON differ: %v", err)
		}
	}
	read := func(sink *storeTaskSink, ref, want string) {
		t.Helper()
		data, err := sink.ReadNativeAttachment(ref)
		if err != nil || string(data) != want {
			t.Fatalf("read %q: %q, %v", ref, data, err)
		}
	}
	const first = "kotel-attachment:1/message-attachments/1/panel.png"
	initial := start()
	list(initial, "kotel-attachment:1/empty/", first)
	read(initial, first, "first")
	if err := st.AddOwnerMessageWithAttachments(task, "", "note", "Check the new panel", []core.TaskAttachment{
		{Path: "panel.png", Data: []byte("second")},
	}); err != nil {
		t.Fatal(err)
	}
	if err := initial.Report("Done", "", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FinishTaskRun(initial.run, core.RunEvidence{ExitObserved: true, GroupEmpty: true, ProviderOK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := initial.ReadNativeAttachment(first); !errors.Is(err, core.ErrRejected) {
		t.Fatalf("closed receipt reading a listed attachment: %v", err)
	}
	const original = "kotel-attachment:2/message-attachments/1/panel.png"
	const correction = "kotel-attachment:2/message-attachments-/1/panel.png"
	next := start()
	list(next, "kotel-attachment:2/empty/", original, correction)
	read(next, original, "first")
	read(next, correction, "second")
	for _, invalid := range []string{first, "panel.png", "kotel-attachment:2/empty/", "kotel-attachment:2/empty", "kotel-attachment:2/../panel.png"} {
		if _, err := next.ReadNativeAttachment(invalid); err == nil {
			t.Errorf("unexpected access through %q", invalid)
		}
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
		t.Fatalf("project folder after reading inputs: %v, %v", entries, err)
	}
}
