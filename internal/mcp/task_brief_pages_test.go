package mcp

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestTaskBriefPageRequiresActiveReceipt(t *testing.T) {
	st := newCoordinatorStore(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetComputerAgent("antigravity", exe, "", "worker"); err != nil {
		t.Fatal(err)
	}
	_, _, err = st.StartTask(core.StartTaskRequest{
		Project: "Game", Provider: "antigravity", OpID: "page-receipt", Text: strings.Repeat("ё🙂", 3000),
	})
	if err != nil {
		t.Fatal(err)
	}
	runs, err := st.NextTaskRunIntents(1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("fixture run: %v %v", runs, err)
	}
	run, _, err := st.BeginTaskRun(runs[0], "fixture-reservation")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTaskRunProcess(run.ID, platform.Observation{PID: 9, PGID: 9, StartToken: "fixture", BootID: "fixture"}); err != nil {
		t.Fatal(err)
	}
	if err := st.BindTaskSession(run.ID, "10000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	var tools taskToolSession
	value, err := tools.readTask(st, run.ID, run.Receipt, nil)
	first, ok := value.(taskBriefPage)
	if err != nil || !ok || first.NextOffset <= 0 {
		t.Fatalf("expected a first page and a continuation offset, got %T, %v", value, err)
	}
	args := map[string]any{"offset": float64(first.NextOffset)}
	if value, err := tools.readTask(st, run.ID, "invalid-receipt", args); value != nil || !errors.Is(err, core.ErrRejected) {
		t.Fatalf("an invalid receipt read the cached task brief: %T, %v", value, err)
	}
	if _, err := tools.readTask(st, run.ID, run.Receipt, args); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FinishTaskRun(run.ID, core.RunEvidence{ExitObserved: true, GroupEmpty: true, ProviderOK: true}); err != nil {
		t.Fatal(err)
	}
	if value, err := tools.readTask(st, run.ID, run.Receipt, args); value != nil || !errors.Is(err, core.ErrRejected) {
		t.Fatalf("a closed run read the cached task brief: %T, %v", value, err)
	}
}
