package benchmarks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

type SharedPage struct {
	Runs []Run  `json:"runs"`
	Next string `json:"next,omitempty"`
}

// A shared result is display-only. Never publish executable configuration,
// free-form notes, trial output, verifier logs or raw execution failures.
func displayRun(src Run) Run {
	r := Run{TaskLimit: src.TaskLimit, Counts: src.Counts, Repeats: src.Repeats, ID: src.ID, Status: src.Status, CreatedAt: src.CreatedAt, FinishedAt: src.FinishedAt,
		KotelVersion: src.KotelVersion, GraderVersion: src.GraderVersion, Benchmarks: src.Benchmarks,
		Scores: map[string]map[string]float64{}, Errors: map[string]map[string]string{}, Perf: map[string]PerfSummary{}}
	r.Steps, r.Versions = src.Steps, src.Versions
	r.ElapsedMs = src.ElapsedMs
	r.SuiteTimings = make(map[string]SuiteTiming)
	for _, suite := range src.Benchmarks {
		if timing, ok := src.SuiteTimings[suite]; ok {
			r.SuiteTimings[suite] = timing
		}
	}
	if src.JudgeID != "" {
		hash := sha256.Sum256([]byte(src.JudgeID))
		r.JudgeID = hex.EncodeToString(hash[:12])
		r.JudgeLabel = src.JudgeLabel
	}
	for _, p := range src.Participants {
		hash := sha256.Sum256([]byte(p.ID))
		key := hex.EncodeToString(hash[:12])
		display := Participant{ID: key, Label: p.Label, Computer: p.Computer, Sub: p.Sub, Local: p.Local,
			Provider: p.Provider, Engine: p.Engine, Effort: p.Effort, Harness: p.Harness, HarnessVersion: p.HarnessVersion}
		// Only a selector already in the public label is needed to format it.
		if !p.Local && strings.HasSuffix(p.Label, p.Model) {
			display.Model = p.Model
		}
		r.Participants = append(r.Participants, display)
		if v, ok := src.Perf[p.ID]; ok {
			r.Perf[key] = v
		}
		for _, suite := range src.Benchmarks {
			if v, ok := src.Outcomes[suite][p.ID]; ok {
				if r.Outcomes == nil {
					r.Outcomes = map[string]map[string]Outcome{}
				}
				if r.Outcomes[suite] == nil {
					r.Outcomes[suite] = map[string]Outcome{}
				}
				r.Outcomes[suite][key] = v
			}
			if v, ok := src.Scores[suite][p.ID]; ok {
				if r.Scores[suite] == nil {
					r.Scores[suite] = map[string]float64{}
				}
				r.Scores[suite][key] = v
			}
			// A scored timeout can coexist with an unscored provider error.
			if seconds := src.Timeouts[suite][p.ID]; seconds > 0 {
				r.recordTimeout(suite, key, seconds)
			}
			if _, ok := src.Errors[suite][p.ID]; ok {
				if r.Errors[suite] == nil {
					r.Errors[suite] = map[string]string{}
				}
				r.Errors[suite][key] = "Ошибка выполнения"
			}
		}
	}
	return r
}

func (s *Store) SharedResults(before string) (*SharedPage, error) {
	const count = 10
	runs, err := s.listRuns(count+1, false, true, before)
	if err != nil {
		return nil, err
	}
	page := &SharedPage{Runs: []Run{}}
	size := 0
	for _, src := range runs {
		r := displayRun(src)
		raw, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		size += len(raw)
		if len(page.Runs) == count || size > 192<<10 {
			if len(page.Runs) == 0 {
				return nil, errors.New("benchmark summary exceeds the mailbox limit")
			}
			page.Next = page.Runs[len(page.Runs)-1].ID
			break
		}
		page.Runs = append(page.Runs, r)
	}
	return page, nil
}
