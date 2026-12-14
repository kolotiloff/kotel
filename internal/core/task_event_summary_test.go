package core

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"
)

func TestFormatDurationText(t *testing.T) {
	cases := []struct {
		sec  int64
		want string
	}{
		{-1, ""},
		{0, "0s"},
		{42, "42s"},
		{59, "59s"},
		{60, "1m"},
		{960, "16m"},
		{3590, "1h"},
		{3600, "1h"},
		{4320, "1h 12m"},
	}
	for _, tc := range cases {
		if got := FormatDurationText(tc.sec); got != tc.want {
			t.Errorf("FormatDurationText(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}

func TestFormatTokenCount(t *testing.T) {
	cases := []struct {
		tokens int64
		want   string
	}{
		{-5, ""},
		{0, "0"},
		{850, "850"},
		{1000, "1K"},
		{1500, "1.5K"},
		{12400, "12.4K"},
		{340000, "340K"},
		{999499, "999K"},
		{999500, "1M"},
		{10_400_000, "10.4M"},
		{21_500_000, "21.5M"},
		{1_200_000_000, "1.2B"},
	}
	for _, tc := range cases {
		if got := FormatTokenCount(tc.tokens); got != tc.want {
			t.Errorf("FormatTokenCount(%d) = %q, want %q", tc.tokens, got, tc.want)
		}
	}
}

func TestTaskEventsPopulateTerminalSummary(t *testing.T) {
	f := newTaskFixture(t)

	// Task 1: finishes with a report after 960s and 10.4M total tokens.
	task1, _, err := f.st.StartTask(StartTaskRequest{
		Project: "Game", OpID: "op-summary-1", Provider: "claude", Text: "do task 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	run1 := f.launch(t, task1, f.sessionOf(t, task1))
	f.dispose(t, run1, DispositionReport, "all done")
	ev1 := cleanExit
	ev1.Usage = &TaskUsage{InputTokens: 10_000_000, CachedTokens: 8_000_000, OutputTokens: 400_000}
	if _, err := f.st.FinishTaskRun(run1.ID, ev1); err != nil {
		t.Fatal(err)
	}

	// Pin the completed run to 16 minutes, with the report published later.
	startTime := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	endTime := startTime.Add(16 * time.Minute)
	if err := f.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE task_runs SET launched_at=?,finished_at=? WHERE id=?`, startTime.Format(time.RFC3339Nano), endTime.Format(time.RFC3339Nano), run1.ID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE task_events SET created_at=? WHERE task_id=? AND kind='report'`, endTime.Add(time.Minute).Format(time.RFC3339Nano), task1)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Task 2: asks a question (non-terminal) — must NOT get summary fields.
	task2, _, err := f.st.StartTask(StartTaskRequest{
		Project: "Game", OpID: "op-summary-2", Provider: "claude", Text: "ask task 2",
	})
	if err != nil {
		t.Fatal(err)
	}
	run2 := f.launch(t, task2, f.sessionOf(t, task2))
	f.dispose(t, run2, DispositionAsk, "need answer")
	ev2 := cleanExit
	ev2.Usage = &TaskUsage{InputTokens: 500, OutputTokens: 350}
	if _, err := f.st.FinishTaskRun(run2.ID, ev2); err != nil {
		t.Fatal(err)
	}

	// Task 3: fails with remote_active_duration_ms set — prefers remote_active_duration_ms.
	task3, _, err := f.st.StartTask(StartTaskRequest{
		Project: "Game", OpID: "op-summary-3", Provider: "claude", Text: "fail task 3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE tasks SET state='failed', remote_peer='remote', finished_at=created_at, remote_active_duration_ms=?, usage_seen=1, usage_input=300000, usage_output=40000 WHERE id=?`,
			int64(4320*1000), task3); err != nil {
			return err
		}
		return insertTaskEvent(tx, "Game", task3, AudienceCoordinator, "failed", "boom", "")
	}); err != nil {
		t.Fatal(err)
	}

	events, _, err := f.st.TaskEvents("Game", AudienceCoordinator, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(events), events)
	}

	// 1) report event
	rep := events[0]
	if rep.Kind != "report" {
		t.Fatalf("event[0].Kind = %q, want report", rep.Kind)
	}
	if rep.DurationSec == nil || *rep.DurationSec != 960 || rep.DurationText != "16m" {
		t.Fatalf("report duration = (%v, %q), want (960, 16m)", rep.DurationSec, rep.DurationText)
	}
	if rep.TotalTokens == nil || *rep.TotalTokens != 10_400_000 || rep.TotalTokensText != "10.4M" {
		t.Fatalf("report tokens = (%v, %q), want (10400000, 10.4M)", rep.TotalTokens, rep.TotalTokensText)
	}

	// 2) question event — summary fields must be omitted
	q := events[1]
	if q.Kind != "question" {
		t.Fatalf("event[1].Kind = %q, want question", q.Kind)
	}
	if q.DurationSec != nil || q.DurationText != "" || q.TotalTokens != nil || q.TotalTokensText != "" {
		t.Fatalf("non-terminal question should have no summary fields: %+v", q)
	}
	rawQ, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	var qMap map[string]any
	if err := json.Unmarshal(rawQ, &qMap); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"duration_sec", "duration_text", "total_tokens", "total_tokens_text"} {
		if _, ok := qMap[forbidden]; ok {
			t.Fatalf("non-terminal event JSON should omit %q: %s", forbidden, rawQ)
		}
	}

	// 3) failed event with remote_active_duration_ms
	failEv := events[2]
	if failEv.Kind != "failed" {
		t.Fatalf("event[2].Kind = %q, want failed", failEv.Kind)
	}
	if failEv.DurationSec == nil || *failEv.DurationSec != 4320 || failEv.DurationText != "1h 12m" {
		t.Fatalf("failed duration = (%v, %q), want (4320, 1h 12m)", failEv.DurationSec, failEv.DurationText)
	}
	if failEv.TotalTokens == nil || *failEv.TotalTokens != 340_000 || failEv.TotalTokensText != "340K" {
		t.Fatalf("failed tokens = (%v, %q), want (340000, 340K)", failEv.TotalTokens, failEv.TotalTokensText)
	}
}
