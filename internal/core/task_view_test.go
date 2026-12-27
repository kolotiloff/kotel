package core

import (
	"os"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestWaitingSinceFollowsOpenQuestion(t *testing.T) {
	f := newTaskFixture(t)
	id := f.start(t, "wait", "codex", "Review the menu")
	const asked = "2026-01-03T08:12:34Z"
	for step, disposition := range []string{DispositionAsk, DispositionAskOwner} {
		run := f.launch(t, id, "019a0000-0000-7000-8000-000000000001")
		f.dispose(t, run, disposition, "Proceed?")
		if _, err := f.st.FinishTaskRun(run.ID, cleanExit); err != nil {
			t.Fatal(err)
		}
		if step == 0 {
			if _, err := f.st.db.Exec("UPDATE task_questions SET created_at=? WHERE task_id=? AND state='open'", asked, id); err != nil {
				t.Fatal(err)
			}
			if err := f.st.RenameTask(id, "Review the menu", "New title"); err != nil {
				t.Fatal(err)
			}
			if err := f.st.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(f.path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			f.st = reopened
		}
		view, err := f.st.WindowView("Game", "")
		if err != nil || len(view.Tasks) != 1 {
			t.Fatalf("waiting tasks %d: %v", len(view.Tasks), err)
		}
		row := view.Tasks[0]
		feed, err := f.st.TaskFeed(id)
		if err != nil || row.WaitingSince == "" || feed.Task.WaitingSince != row.WaitingSince || row.ActiveStartedAt != "" {
			t.Fatalf("question time in row %q, feed %q: %v", row.WaitingSince, feed.Task.WaitingSince, err)
		}
		if step == 1 {
			if row.WaitingSince == asked || row.State != "waiting_owner" || row.OwnerQuestion == nil {
				t.Fatal("new owner question inherited the previous wait")
			}
			continue
		}
		if row.WaitingSince != asked || row.State != "waiting_coordinator" || row.OwnerQuestion != nil {
			t.Fatal("coordinator wait changed after rename or reopen")
		}
		task, err := f.st.TaskByID(id)
		if err != nil || task.OpenQuestion == nil {
			t.Fatalf("open question: %v", err)
		}
		if err := f.st.AnswerTask(id, task.OpenQuestion.ID, "reply", "Yes", AudienceCoordinator); err != nil {
			t.Fatal(err)
		}
		feed, err = f.st.TaskFeed(id)
		if err != nil || feed.Task.WaitingSince != "" {
			t.Fatalf("answered question retained its timer: %v", err)
		}
	}
}

func TestWindowShowsOnlyLiveCoordinatorOfSelectedProject(t *testing.T) {
	f := newTaskFixture(t)
	self, err := platform.ReadObservation(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.CreateProject("Other", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := f.st.TouchCoordinatorClient("Game", "codex"); err != nil {
		t.Fatal(err)
	}
	check := func(project string, active bool) {
		t.Helper()
		view, err := f.st.WindowView(project, "")
		if err != nil || view.Coordinator.Active != active {
			t.Fatalf("%s coordinator = %+v, want active=%t: %v", project, view.Coordinator, active, err)
		}
		activity, err := f.st.ProjectActivity(project)
		if err != nil || activity.Coordinator.Active != active || activity.Coordinator.Client != view.Coordinator.Client {
			t.Fatalf("%s activity coordinator = %+v, want active=%t and client=%q: %v", project, activity.Coordinator, active, view.Coordinator.Client, err)
		}
	}
	check("Game", false)
	stale := self
	stale.StartToken += "-old"
	if _, _, err := f.st.ClaimCoordinator("Game", "first", stale); err != nil {
		t.Fatal(err)
	}
	check("Game", false)
	if old, _, err := f.st.ClaimCoordinator("Game", "first", self); err != nil || old != "" {
		t.Fatalf("relay restart replaced %q: %v", old, err)
	}
	check("Game", true)
	check("Other", false)
	if old, _, err := f.st.ClaimCoordinator("Game", "next", self); err != nil || old != "first" {
		t.Fatalf("takeover replaced %q: %v", old, err)
	}
	check("Game", true)
}

func TestWindowViewAndTaskFeed(t *testing.T) {
	f := newTaskFixture(t)
	v, err := f.st.WindowView("", "2000-01-01T00:00:00Z")
	if err != nil || v.Project != "Game" || v.Folder != f.folder || v.Coordinator.Connected || len(v.Agents) != 2 || len(v.Tasks) != 0 {
		t.Fatalf("empty view %+v %v", v, err)
	}
	if err := f.st.TouchCoordinatorClient("Game", "claude-ai"); err != nil {
		t.Fatal(err)
	}
	id := f.start(t, "op", "claude", "Fix the menu\nDetails follow")
	if v, _ = f.st.WindowView("Game", "2000-01-01T00:00:00Z"); v.Pending != 1 || !v.Coordinator.Connected || v.Coordinator.Client != "claude-ai" || len(v.Tasks) != 1 || !v.Tasks[0].PendingLaunch {
		t.Fatalf("pending %+v", v)
	}
	if feed, err := f.st.TaskFeed(id); err != nil || !feed.Task.PendingLaunch {
		t.Fatalf("feed of an unlaunched task %+v %v", feed.Task, err)
	}
	r := f.launch(t, id, f.sessionOf(t, id))
	if v, _ = f.st.WindowView("Game", "2000-01-01T00:00:00Z"); v.Tasks[0].PendingLaunch || v.Tasks[0].StartedAt == "" || v.Tasks[0].StartedAt < v.Tasks[0].CreatedAt {
		t.Fatalf("launched task %+v", v.Tasks[0])
	}
	if err := f.st.AppendTaskRunItem(r.ID, "text", "", "Looking at the menu", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.st.AppendTaskRunItem(r.ID, "tool", "Bash", "go test ./...", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.st.AppendTaskRunItem(r.ID, "other", "", "x", ""); err == nil {
		t.Fatal("unknown item kind accepted")
	}
	const question = "May I rename the save file?"
	if err := f.st.AppendTaskRunItem(r.ID, "text", "commentary", question, ""); err != nil {
		t.Fatal(err)
	}
	live, err := f.st.TaskFeed(id)
	if err != nil {
		t.Fatal(err)
	}
	public := live.Items[len(live.Items)-1]
	if public.Kind != "text" || public.Run != r.Ordinal || public.Text != question || live.Task.OwnerQuestion != nil {
		t.Fatalf("live text = %+v, open question = %+v", public, live.Task.OwnerQuestion)
	}
	f.dispose(t, r, DispositionAskOwner, question)
	if _, err := f.st.FinishTaskRun(r.ID, cleanExit); err != nil {
		t.Fatal(err)
	}
	v, _ = f.st.WindowView("Game", "2000-01-01T00:00:00Z")
	if len(v.Tasks) != 1 || v.Tasks[0].Title != "Fix the menu" || v.Tasks[0].OwnerQuestion == nil {
		t.Fatalf("tasks %+v", v.Tasks)
	}
	var claude WindowAgent
	for _, a := range v.Agents {
		if a.Agent == "claude" {
			claude = a
		}
	}
	if claude.Waiting != 1 || claude.ProjectToday != 1 {
		t.Fatalf("agent %+v", claude)
	}
	q := v.Tasks[0].OwnerQuestion.ID
	if err := f.st.WindowAnswer(id, q, "w-1", "Yes"); err != nil {
		t.Fatal(err)
	}
	feed, err := f.st.TaskFeed(id)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, it := range feed.Items {
		kinds = append(kinds, it.Kind+":"+it.Author)
	}
	want := "task:coordinator,text:worker,tool:worker,text:worker,question:worker,answer:owner"
	if got := join(kinds); got != want {
		t.Fatalf("feed %s", got)
	}
	recorded := feed.Items[4]
	if !recorded.Verified || recorded.Audience != AudienceOwner || recorded.Run != public.Run || recorded.Text != public.Text {
		t.Fatalf("recorded question = %+v, public text = %+v", recorded, public)
	}
}

func join(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}
