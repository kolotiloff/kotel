package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

// listBenchmarks returns the benchmark catalog, live discovered participants,
// saved profiles, recent runs, and active run progress from benchmarks.sqlite.
func (c *coordinator) listBenchmarks(ctx context.Context) (any, error) {
	raw, err := c.callLocalModelControl(ctx, "benchmarks-state", "", nil, 15*time.Second)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// runBenchmark starts a real benchmark run across selected participants and benchmark suites.
func (c *coordinator) runBenchmark(ctx context.Context, profileName, note string, saveProfile bool, participantIDs, benchmarkIDs []string, repeats, taskLimit int) (any, error) {
	if len(participantIDs) == 0 {
		return nil, fmt.Errorf("%w: participant_ids is required; get ids from list_benchmarks", core.ErrRejected)
	}
	if len(benchmarkIDs) == 0 {
		return nil, fmt.Errorf("%w: benchmark_ids is required; get ids from list_benchmarks", core.ErrRejected)
	}
	raw, err := c.callLocalModelControl(ctx, "benchmarks-start", "", map[string]any{
		"profile_name":    strings.TrimSpace(profileName),
		"note":            strings.TrimSpace(note),
		"save_profile":    saveProfile,
		"participant_ids": participantIDs,
		"benchmark_ids":   benchmarkIDs,
		"task_limit":      taskLimit,
		"repeats":         repeats,
	}, 20*time.Second)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// benchmarkReport returns one page of details (scores, perf, trials) of a specific benchmark run.
func (c *coordinator) benchmarkReport(ctx context.Context, runID string, offset int) (any, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, fmt.Errorf("%w: run_id is required; get ids from list_benchmarks", core.ErrRejected)
	}
	var page any
	if offset != 0 {
		page = map[string]int{"offset": offset}
	}
	raw, err := c.callLocalModelControl(ctx, "benchmarks-run-report", runID, page, 15*time.Second)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
