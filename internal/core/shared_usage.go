package core

import (
	"database/sql"
	"slices"
	"sort"
	"time"
)

// Day boundaries come from the reader. A computer in a different time
// zone must count the same period, including a clock change within it.
type SharedUsageQuery struct {
	Projects []string    `json:"projects"`
	Starts   []time.Time `json:"starts"`
	Agent    string      `json:"agent,omitempty"`
	Model    string      `json:"model,omitempty"`
}

// UsageReportStarts represents each boundary as midnight on the requested
// date. After a jump across midnight, reducing the encoded offset preserves
// both the date and the true start instant for existing report readers.
func UsageReportStarts(since, through time.Time) []time.Time {
	var starts []time.Time
	for start := since; !start.After(through); start = UsageDayStart(start, 1) {
		boundary := start
		hour, minute, second := start.Clock()
		if elapsed := hour*3600 + minute*60 + second; elapsed > 0 {
			_, offset := start.Zone()
			boundary = start.In(time.FixedZone("", offset-elapsed))
		}
		starts = append(starts, boundary)
	}
	return starts
}

func (q SharedUsageQuery) Valid() bool {
	if len(q.Projects) == 0 || len(q.Projects) > 64 || len(q.Model) > 512 || q.Agent != "" && !TaskProviders[q.Agent] {
		return false
	}
	if len(q.Starts) != 1 && len(q.Starts) != 7 && len(q.Starts) != 30 {
		return false
	}
	for i, name := range q.Projects {
		if !ValidProjectName(name) || slices.Contains(q.Projects[:i], name) {
			return false
		}
	}
	for i, d := range q.Starts {
		if d.Hour() != 0 || d.Minute() != 0 || d.Second() != 0 || d.Nanosecond() != 0 {
			return false
		}
		if i > 0 {
			prev := q.Starts[i-1]
			if gap := d.Sub(prev); gap < 22*time.Hour || gap > 26*time.Hour || d.Format(time.DateOnly) != prev.AddDate(0, 0, 1).Format(time.DateOnly) {
				return false
			}
		}
	}
	age := time.Since(q.Starts[len(q.Starts)-1])
	return age >= -time.Hour && age <= 26*time.Hour
}

// Only grouped counts leave the executor. The task table, titles, raw
// messages and execution details stay on the computer that owns them.
type SharedUsage struct {
	Days   []UsageDayAgent       `json:"days,omitempty"`
	Models map[string]UsageTotal `json:"models,omitempty"`
}

func (u *SharedUsage) Valid(q SharedUsageQuery) bool {
	if u == nil || len(u.Days) > len(q.Starts)*len(TaskProviders) {
		return false
	}
	valid := func(n int, in, cached, out int64) bool {
		return n >= 0 && n <= 1_000_000 && in >= 0 && in <= 1e15 && cached >= 0 && cached <= 1e15 && out >= 0 && out <= 1e15
	}
	dates := map[string]bool{}
	for _, t := range q.Starts {
		dates[t.Format(time.DateOnly)] = true
	}
	seen := map[[2]string]bool{}
	for _, d := range u.Days {
		key := [2]string{d.Day, d.Agent}
		if !dates[d.Day] || seen[key] || !TaskProviders[d.Agent] || q.Agent != "" && q.Agent != d.Agent || !valid(d.Tasks, d.Input, d.Cached, d.Output) {
			return false
		}
		seen[key] = true
	}
	for key, t := range u.Models {
		if key == "" || len(key) > 512 || !valid(t.Tasks, t.InputTokens, t.CachedTokens, t.OutputTokens) {
			return false
		}
	}
	return true
}

func (s *Store) ReportMember(broker, self, peer string) bool {
	var allowed bool
	err := s.readTx(func(tx *sql.Tx) error {
		_, ok, err := historyMember(tx, broker, self, peer)
		allowed = ok
		return err
	})
	return err == nil && allowed
}

func (s *Store) ReadSharedUsage(broker, self, peer string, q SharedUsageQuery) (*SharedUsage, error) {
	if !q.Valid() {
		return nil, ErrRejected
	}
	out := &SharedUsage{Models: map[string]UsageTotal{}}
	err := s.readTx(func(tx *sql.Tx) error {
		if _, ok, err := historyMember(tx, broker, self, peer); err != nil {
			return err
		} else if !ok {
			return ErrRejected
		}
		groups := map[[2]string]*UsageDayAgent{}
		query := `SELECT provider,COALESCE(finished_at,updated_at),usage_input,usage_cached,usage_output,
 COALESCE(NULLIF(ran_model,''),NULLIF(model,''),'') FROM tasks
 WHERE project=? AND usage_seen=1 AND COALESCE(remote_peer,'')='' AND COALESCE(finished_at,updated_at)>=? AND (?='' OR provider=?)`
		visit := func(rows *sql.Rows) error {
			for rows.Next() {
				var agent, at, model string
				var in, cached, output int64
				if err := rows.Scan(&agent, &at, &in, &cached, &output, &model); err != nil {
					return err
				}
				when, err := time.Parse(time.RFC3339Nano, at)
				if err != nil || when.Before(q.Starts[0]) {
					continue
				}
				if model != "" {
					total := out.Models[model]
					total.add(in, cached, output)
					out.Models[model] = total
				}
				if q.Model != "" && q.Model != model {
					continue
				}
				i := sort.Search(len(q.Starts), func(i int) bool { return q.Starts[i].After(when) }) - 1
				day := q.Starts[i].Format(time.DateOnly)
				key := [2]string{day, agent}
				d := groups[key]
				if d == nil {
					d = &UsageDayAgent{Day: day, Agent: agent}
					groups[key] = d
				}
				d.Tasks++
				d.Input += in
				d.Cached += cached
				d.Output += output
			}
			return rows.Err()
		}
		for _, project := range q.Projects {
			visible, err := attachedHistoryProject(tx, project)
			if err != nil {
				return err
			}
			if !visible {
				return ErrRejected
			}
			if err := s.visitProjectTaskRows(tx, project, query, []any{project, usageLowerBound(q.Starts[0]), q.Agent, q.Agent}, visit); err != nil {
				return err
			}
		}
		for _, d := range groups {
			out.Days = append(out.Days, *d)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// These reports live only for one window request. Match the membership,
// source and project again before replacing a local sender's totals.
type ScopedUsageReport struct {
	Unavailable  string
	Broker, Self string
	Projects     []string
	Usage        *SharedUsage
}

func containsProjects(available, requested []string) bool {
	for _, name := range requested {
		if !slices.Contains(available, name) {
			return false
		}
	}
	return len(requested) > 0
}
