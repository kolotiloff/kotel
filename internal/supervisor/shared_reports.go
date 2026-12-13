package supervisor

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

const (
	sharedReportRequest = "shared_report_request"
	sharedReportReply   = "shared_report_reply"
)

func (s *Supervisor) serveSharedReport(ctx context.Context, n broker.Network, peer string, request sharedChatMessage) {
	reply := sharedChatMessage{Kind: sharedReportReply, ID: request.ID, Task: request.Task}
	if request.Task == "usage" {
		reply.Usage, _ = s.store.ReadSharedUsage(n.BrokerID, n.Self, peer, *request.UsageQuery)
	} else if request.Task == "benchmarks" && s.store.ReportMember(n.BrokerID, n.Self, peer) {
		if store, _, err := s.ensureBenchmarks(); err == nil {
			reply.Results, _ = store.SharedResults(request.Before)
		}
	}
	if ctx.Err() == nil && s.store.ReportMember(n.BrokerID, n.Self, peer) {
		s.sendSharedChatReply(ctx, n, peer, "report-reply:", reply)
	}
}

func reportReady(p core.NetPeer) bool {
	return p.Ready != nil && p.Ready.SharedReports && !p.Reconnecting && (p.Age >= 0 && p.Age < 45 || p.ContactAge != nil && *p.ContactAge < 45)
}

// The launch selector lists network members even if they cannot publish
// results. The history selector includes only reachable report sources.
func (s *Supervisor) benchmarkSources() (computers, sources []benchmarks.ReportSource) {
	if s.store == nil || s.server == nil {
		return nil, nil
	}
	peers, err := s.store.NetPeers()
	if err != nil {
		return nil, nil
	}
	for _, p := range peers {
		computer := benchmarks.ReportSource{Peer: p.ID, Name: p.Name}
		computers = append(computers, computer)
		if reportReady(p) {
			sources = append(sources, computer)
		}
	}
	return computers, sources
}

func (s *Supervisor) SharedBenchmarkResults(ctx context.Context, peer, before string) (any, error) {
	unavailable := errors.New("Не удалось получить результаты бенчмарков")
	_, sources := s.benchmarkSources()
	if peer == "" || len(before) > 80 || s.server == nil || !slices.ContainsFunc(sources, func(p benchmarks.ReportSource) bool { return p.Peer == peer }) {
		return nil, unavailable
	}
	n, ok := s.server.Network()
	if !ok {
		return nil, unavailable
	}
	reply, _, err := s.exchangeSharedChat(ctx, n, peer, "report-request:", sharedReportReply, sharedChatMessage{
		Kind: sharedReportRequest, Task: "benchmarks", Before: before}, sharedChatWait)
	if err != nil || reply.Results == nil || len(reply.Results.Runs) > 10 || !s.store.ReportMember(n.BrokerID, n.Self, peer) {
		return nil, unavailable
	}
	return reply.Results, nil
}

// Project and model filters cannot be reconstructed from the legacy
// daily presence totals. Ask each executor for just its counters while
// this page is open, never during startup or the background sync loop.
func (s *Supervisor) projectReports(ctx context.Context, since, now time.Time, computer string, filter core.UsageFilter) map[string]core.ScopedUsageReport {
	if s.server == nil || computer == "local" || filter.Project == "" && len(filter.Projects) == 0 {
		return nil
	}
	n, ok := s.server.Network()
	if !ok {
		return nil
	}
	peers, err := s.store.NetPeers()
	if err != nil {
		return nil
	}
	projects := filter.Projects
	if filter.Project != "" {
		projects = []string{filter.Project}
	}
	var starts []time.Time
	for t := since; !t.After(now); t = t.AddDate(0, 0, 1) {
		starts = append(starts, t)
	}
	reports := map[string]core.ScopedUsageReport{}
	type result struct {
		peer   string
		usage  *core.SharedUsage
		reason string
	}
	done := make(chan result, len(peers))
	pending := 0
	call, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	for _, p := range peers {
		if computer != "" && computer != p.ID {
			continue
		}
		q := core.SharedUsageQuery{Agent: filter.Agent, Model: filter.Model, Starts: starts}
		for _, name := range projects {
			if p.Ready == nil || slices.Contains(p.Ready.Projects, name) {
				q.Projects = append(q.Projects, name)
			}
		}
		if len(q.Projects) == 0 {
			continue
		}
		scope := core.ScopedUsageReport{Broker: n.BrokerID, Self: n.Self, Projects: q.Projects}
		if !reportReady(p) || !q.Valid() {
			scope.Unavailable = "unavailable"
			reports[p.ID] = scope
			continue
		}
		scope.Unavailable = "timeout"
		reports[p.ID] = scope
		pending++
		go func(peer string, q core.SharedUsageQuery) {
			reply, reason, err := s.exchangeSharedChat(call, n, peer, "report-request:", sharedReportReply, sharedChatMessage{
				Kind: sharedReportRequest, Task: "usage", UsageQuery: &q}, 4*time.Second)
			if err != nil || !reply.Usage.Valid(q) {
				reply.Usage = nil
				if reason == "" {
					reason = "unavailable"
				}
			}
			done <- result{peer, reply.Usage, reason}
		}(p.ID, q)
	}
	for ; pending > 0; pending-- {
		select {
		case <-call.Done():
			return reports
		case r := <-done:
			scope := reports[r.peer]
			scope.Usage = r.usage
			scope.Unavailable = r.reason
			reports[r.peer] = scope
		}
	}
	return reports
}
