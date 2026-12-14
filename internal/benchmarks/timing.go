package benchmarks

import (
	"slices"
	"time"
)

// Fixed precision also distinguishes new full intervals from whole-second
// legacy stamps, where the finish could precede grading.
func benchmarkTime() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
}

type interval struct {
	start, end time.Time
	estimated  bool
}

func elapsedMillis(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return max(1, d.Milliseconds())
}

func (t *Trial) measure() interval {
	start, _ := time.Parse(time.RFC3339, t.StartedAt)
	end, _ := time.Parse(time.RFC3339, t.FinishedAt)
	t.ElapsedMs = max(0, t.DurationMs)
	if start.IsZero() {
		return interval{}
	}
	estimated := len(t.StartedAt) == len("2006-01-02T15:04:05Z") || !end.After(start)
	if t.ElapsedMs > 0 && estimated {
		end = start.Add(time.Duration(t.ElapsedMs) * time.Millisecond)
	}
	t.ElapsedMs = elapsedMillis(end.Sub(start))
	return interval{start, end, estimated}
}

// Only count time during which this suite was active. Computers can overlap,
// and the next repeat may come after unrelated suites.
func (r *Run) aggregateTiming(trials []Trial) {
	start, _ := time.Parse(time.RFC3339, r.CreatedAt)
	end, _ := time.Parse(time.RFC3339, r.FinishedAt)
	r.ElapsedMs = 0
	if !start.IsZero() && r.Status != "running" && r.Status != "interrupted" {
		r.ElapsedMs = elapsedMillis(end.Sub(start))
	}
	r.SuiteTimings = make(map[string]SuiteTiming)
	spans := make(map[string][]interval)
	for i := range trials {
		t := &trials[i]
		span := t.measure()
		timing := r.SuiteTimings[t.BenchmarkID]
		timing.Trials++
		timing.Estimated = timing.Estimated || span.estimated
		r.SuiteTimings[t.BenchmarkID] = timing
		if span.end.After(span.start) {
			spans[t.BenchmarkID] = append(spans[t.BenchmarkID], span)
		}
	}

	for id, ranges := range spans {
		slices.SortFunc(ranges, func(a, b interval) int { return a.start.Compare(b.start) })
		var total time.Duration
		var until time.Time
		for _, span := range ranges {
			if span.start.After(until) {
				until = span.start
			}
			if span.end.After(until) {
				total += span.end.Sub(until)
				until = span.end
			}
		}
		timing := r.SuiteTimings[id]
		if len(ranges) == timing.Trials {
			timing.ElapsedMs = elapsedMillis(total)
			r.SuiteTimings[id] = timing
		}
	}
}
