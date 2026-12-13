package supervisor

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestProjectReportAndSharedResults(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	source, _ := netComputer(t, ctx, "report-source")
	reader, _ := netComputer(t, ctx, "report-reader")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(source.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	inv, err := source.server.Invite(source.server.Status().Host.Addresses[0])
	must(err)
	must(reader.server.Connect(ctx, inv.Code, "Reader"))
	source.server.ReportPresence(ctx)
	reader.server.ReportPresence(ctx)
	source.networkRound(ctx)
	reader.networkRound(ctx)
	origin, _ := source.server.Network()
	if computers, peers := reader.benchmarkSources(); len(computers) != 1 || computers[0].Peer != origin.Self || len(peers) != 1 || peers[0].Peer != origin.Self {
		t.Fatalf("sources %+v", peers)
	}
	_, _, err = source.store.StartTask(core.StartTaskRequest{Project: "Game", Provider: "codex", Text: "Private", OpID: "stat-only"})
	must(err)
	runs, err := source.store.NextTaskRunIntents(1)
	must(err)
	run, _, err := source.store.BeginTaskRun(runs[0], "fixture-reservation")
	must(err)
	must(source.store.RecordTaskRunProcess(runs[0], platform.Observation{PID: 7, PGID: 7, StartToken: "fixture", BootID: "fixture"}))
	session, err := core.NewSessionUUID()
	must(err)
	must(source.store.BindTaskSession(runs[0], session))
	_, err = source.store.ReadTask(run.ID, run.Receipt, true)
	must(err)
	must(source.store.RecordDisposition(run.ID, run.Receipt, core.DispositionReport, "Private"))
	_, err = source.store.FinishTaskRun(run.ID, core.RunEvidence{ExitObserved: true, GroupEmpty: true, ProviderOK: true, Usage: &core.TaskUsage{InputTokens: 42, OutputTokens: 8}})
	must(err)
	store, _, err := source.ensureBenchmarks()
	must(err)
	defer source.closeBenchmarks()
	r, err := store.CreateRun(benchmarks.Run{Status: "completed", Note: "Private", Participants: []benchmarks.Participant{{ID: "a", Label: "Model A"}}, Benchmarks: []string{"x"}})
	must(err)
	must(store.UpsertTrial(benchmarks.Trial{RunID: r.ID, ParticipantID: "a", BenchmarkID: "x", Status: "passed", Score: 100, DurationMs: 100}))
	var group sync.WaitGroup
	defer func() { cancel(); group.Wait() }()
	for _, sup := range []*Supervisor{source, reader} {
		group.Add(1)
		go func() {
			defer group.Done()
			n, _ := sup.server.Network()
			for ctx.Err() == nil {
				sup.exchangeNetworkMessages(ctx, n)
				time.Sleep(5 * time.Millisecond)
			}
		}()
	}
	v, err := reader.UsageStatsForProjects("Game", nil, "week", "", "codex", "")
	must(err)
	usage := v.(core.UsageStats)
	if usage.Reported != 1 || usage.Total.Tokens != 50 || usage.Total.Tasks != 1 || len(usage.Top) != 0 {
		t.Fatalf("usage %+v", usage)
	}
	v, err = reader.SharedBenchmarkResults(ctx, origin.Self, "")
	must(err)
	results := v.(*benchmarks.SharedPage)
	if len(results.Runs) != 1 || results.Runs[0].Note != "" || len(results.Runs[0].Scores["x"]) != 1 || reader.benchStore != nil {
		t.Fatalf("remote results %+v", results)
	}
	v, err = reader.UsageStatsForProjects("Game", nil, "week", "local", "codex", "")
	must(err)
	if local := v.(core.UsageStats); local.Total.Tasks != 0 || local.Reported != 0 {
		t.Fatal("local filter included peer")
	}
	if _, err := reader.SharedBenchmarkResults(ctx, "stranger", ""); err == nil {
		t.Fatal("unknown reader")
	}
}
