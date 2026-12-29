package core

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

func TestTaskSoundsFollowLocalOwnershipAndNewEvents(t *testing.T) {
	for _, layout := range []string{"single", "split"} {
		t.Run(layout, func(t *testing.T) {
			f := newTaskFixture(t)
			if layout == "split" {
				if err := ActivateProjectStorage(context.Background(), f.path); err != nil {
					t.Fatal(err)
				}
				var err error
				f.st, err = Open(f.path)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { f.st.Close() })
			}
			start := func(title string, owner bool) string {
				t.Helper()
				id, _, err := f.st.StartTask(StartTaskRequest{
					Project: "Game", OpID: title, Provider: "claude", Text: title, ByOwner: owner,
				})
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			finish := func(id, disposition string, evidence RunEvidence) {
				t.Helper()
				run := f.launch(t, id, f.sessionOf(t, id))
				if disposition != "" {
					worker := f
					var err error
					worker.st, err = f.st.storeForTask(id)
					if err != nil {
						t.Fatal(err)
					}
					worker.dispose(t, run, disposition, "Worker outcome")
				}
				if _, err := f.st.FinishTaskRun(run.ID, evidence); err != nil {
					t.Fatal(err)
				}
			}

			finish(start("past report", false), DispositionReport, cleanExit)
			baseline := checkTaskSounds(t, f.st, nil)
			finish(start("report", false), DispositionReport, cleanExit)
			fail := cleanExit
			fail.ExitCode = 1
			finish(start("error", false), "", fail)
			finish(start("owner report", true), DispositionReport, cleanExit)
			finish(start("owner error", true), "", fail)
			finish(start("question to coordinator", false), DispositionAsk, cleanExit)
			finish(start("question to owner", true), DispositionAsk, cleanExit)
			finish(start("coordinator asks the owner", false), DispositionAskOwner, cleanExit)
			answered := start("already answered", false)
			finish(answered, DispositionAskOwner, cleanExit)
			task, err := f.st.TaskByID(answered)
			if err != nil || task.OpenQuestion == nil {
				t.Fatalf("question missing: %+v, %v", task, err)
			}
			if err := f.st.WindowAnswer(answered, task.OpenQuestion.ID, "reply", "Answer"); err != nil {
				t.Fatal(err)
			}
			cancelled := cleanExit
			cancelled.Cancelled = true
			finish(start("cancelled", false), "", cancelled)

			through := checkTaskSounds(t, f.st, baseline, "report", "failed", "report", "question", "question")
			checkTaskSounds(t, f.st, through)
			checkTaskSounds(t, f.st, nil)

			for i := 0; i < 17; i++ {
				finish(start(fmt.Sprintf("paged report %d", i), false), DispositionReport, cleanExit)
			}
			page := make([]string, 16)
			for i := range page {
				page[i] = "report"
			}
			through = checkTaskSounds(t, f.st, through, page...)
			through = checkTaskSounds(t, f.st, through, "report")
			checkTaskSounds(t, f.st, through)
		})
	}
}

func TestTaskSoundsForRemoteWorkOnlyOnStartingComputer(t *testing.T) {
	p := newNetPair(t)
	if err := p.b.st.SetNetAccept(true); err != nil {
		t.Fatal(err)
	}
	a := checkTaskSounds(t, p.a.st, nil)
	b := checkTaskSounds(t, p.b.st, nil)
	id := p.startRemote(t, "sound-remote", "codex", "Do the work")
	p.carry(t, true)
	mirror := p.mirror(t, id)
	run := p.b.launch(t, mirror.ID, "019a0000-0000-7000-8000-0000000000b1")
	p.b.dispose(t, run, DispositionReport, "Finished")
	if _, err := p.b.st.FinishTaskRun(run.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	checkTaskSounds(t, p.b.st, b)
	checkTaskSounds(t, p.a.st, a)
	p.carry(t, false)
	checkTaskSounds(t, p.a.st, a, "report")
	feed, err := p.a.st.TaskSounds(a)
	if err != nil {
		t.Fatal(err)
	}
	event := feed["Game"].Events[0]
	if event.TaskID != id || event.Agent != "codex" || event.State != "done" || event.RemotePeer != "dev-b" || event.Title == "" {
		t.Fatalf("remote task card lost its source: %+v", event)
	}
}

func checkTaskSounds(t *testing.T, s *Store, after map[string]int64, want ...string) map[string]int64 {
	t.Helper()
	out, err := s.TaskSounds(after)
	if err != nil {
		t.Fatal(err)
	}
	feed, ok := out["Game"]
	if !ok {
		t.Fatal("no Game sound cursor")
	}
	var got []string
	seq := after["Game"]
	for _, event := range feed.Events {
		if event.TaskID == "" || event.Title == "" || event.Agent == "" || (event.Kind == "report" && event.RemotePeer == "" && event.ActiveDurationMS == nil) {
			t.Fatalf("missing task card details: %+v", event)
		}
		if event.Seq <= seq || event.Seq > feed.Through {
			t.Fatalf("invalid sound sequence after %d: %+v", seq, feed)
		}
		seq = event.Seq
		got = append(got, event.Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sounds after %v = %v, want %v", after, got, want)
	}
	return map[string]int64{"Game": feed.Through}
}
