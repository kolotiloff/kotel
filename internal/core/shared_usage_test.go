package core

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSharedUsageProjectFilters(t *testing.T) {
	source, reader := newTaskFixture(t), newTaskFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(source.st.SetNetwork("net", "worker", []NetPeer{{ID: "reader"}}))
	must(reader.st.SetNetwork("net", "reader", []NetPeer{{ID: "worker", Name: "Worker", Ready: &NetReady{Projects: []string{"Game"}, SharedReports: true}}}))
	zone := time.FixedZone("test", 9*3600)
	now := time.Now().In(zone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
	seed := func(f taskFixture, op, model string, n int) string {
		id := f.start(t, op, "codex", "PRIVATE_TITLE")
		_, err := f.st.db.Exec("UPDATE tasks SET usage_seen=1,usage_input=?,usage_cached=1,usage_output=2,ran_model=?,updated_at=? WHERE id=?", n, model, today.Add(250*time.Millisecond).UTC().Format(time.RFC3339Nano), id)
		must(err)
		return id
	}
	seed(source, "a", "m1", 100)
	seed(source, "b", "m2", 50)
	sent := seed(source, "sent", "m1", 700)
	_, err := source.st.db.Exec("UPDATE tasks SET remote_peer='another',remote_broker='net' WHERE id=?", sent)
	must(err)
	proxy := seed(reader, "proxy", "m1", 100)
	_, err = reader.st.db.Exec("UPDATE tasks SET remote_peer='worker',remote_broker='net' WHERE id=?", proxy)
	must(err)
	seed(reader, "local", "m1", 20)
	daily, err := source.st.UsageDaily(today, zone)
	must(err)
	if len(daily) != 1 || daily[0].Tasks != 2 {
		t.Fatalf("first second of the reporting period: %+v", daily)
	}
	q := SharedUsageQuery{Projects: []string{"Game"}, Starts: []time.Time{today}, Agent: "codex", Model: "m1"}
	result, err := source.st.ReadSharedUsage("net", "worker", "reader", q)
	must(err)
	raw, err := json.Marshal(result)
	must(err)
	if strings.Contains(string(raw), "PRIVATE_TITLE") || !result.Valid(q) || len(result.Days) != 1 || result.Days[0].Input != 100 || result.Days[0].Day != today.Format(time.DateOnly) || len(result.Models) != 2 {
		t.Fatalf("report %s", raw)
	}
	reports := map[string]ScopedUsageReport{"worker": {Broker: "net", Self: "reader", Projects: q.Projects, Usage: result}}
	filter := UsageFilter{Project: "Game", Agent: "codex", Model: "m1"}
	stats, err := reader.st.UsageStatsWithReports(today, zone, "", filter, reports)
	must(err)
	if stats.Total.Tasks != 2 || stats.Total.Tokens != 124 || stats.Total.CachedTokens != 2 || len(stats.Computers) != 2 || len(stats.Models) != 2 || stats.Models[0].Tokens != 124 || stats.Reported != 1 || len(stats.Missing) != 0 {
		t.Fatalf("aggregate %+v", stats)
	}
	stats, err = reader.st.UsageStatsWithReports(today, zone, "worker", filter, reports)
	must(err)
	if stats.Total.Tasks != 1 || stats.Total.Tokens != 102 || len(stats.Computers) != 1 {
		t.Fatal("computer filter")
	}
	reports["worker"] = ScopedUsageReport{Broker: "net", Self: "reader", Projects: q.Projects}
	stats, err = reader.st.UsageStatsWithReports(today, zone, "", filter, reports)
	must(err)
	if stats.Total.Tasks != 2 || len(stats.Missing) != 1 || stats.Reported != 0 || len(stats.Gaps) != 1 || stats.Gaps[0].Reason != "unavailable" {
		t.Fatal("offline fallback")
	}
	for _, reason := range []string{"timeout", "unsupported"} {
		must(reader.st.SetNetwork("net", "reader", []NetPeer{{ID: "worker", Name: "Worker", Ready: &NetReady{Projects: []string{"Game"}, SharedReports: reason != "unsupported"}}}))
		reports["worker"] = ScopedUsageReport{Broker: "net", Self: "reader", Projects: q.Projects, Unavailable: "timeout"}
		fallback, err := reader.st.UsageStatsWithReports(today, zone, "", filter, reports)
		must(err)
		if fallback.Total != stats.Total || len(fallback.Gaps) != 1 || fallback.Gaps[0] != (UsageGap{"Worker", reason}) {
			t.Fatalf("wrong fallback for %s: %+v", reason, fallback)
		}
	}
	if _, err := source.st.ReadSharedUsage("net", "worker", "stranger", q); err == nil {
		t.Fatal("unknown reader")
	}
	q.Projects = []string{"absent"}
	if _, err := source.st.ReadSharedUsage("net", "worker", "reader", q); err == nil {
		t.Fatal("unattached project")
	}
}
