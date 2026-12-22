package benchmarks

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store persists benchmark profiles, runs, and trials in a dedicated
// benchmarks.sqlite database separate from Kotel's main store.
type Store struct {
	packMu    sync.Mutex
	packStamp string
	private   []sampleSet
	mu        sync.Mutex
	db        *sql.DB
	path      string
	summaries map[string][]byte
}

// OpenStore opens (or creates) <dataRoot>/benchmarks.sqlite and migrates its schema.
func OpenStore(dataRoot string) (*Store, error) {
	if strings.TrimSpace(dataRoot) == "" {
		return nil, errors.New("benchmarks store: data root is required")
	}
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return nil, fmt.Errorf("benchmarks store: mkdir: %w", err)
	}
	dbPath := filepath.Join(dataRoot, "benchmarks.sqlite")
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("benchmarks store: open: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := migrateStore(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, path: dbPath}
	s.currentPrivate()
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

// Path returns the filesystem path of benchmarks.sqlite.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func migrateStore(db *sql.DB) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS benchmark_profiles (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	participants_json TEXT NOT NULL,
	benchmarks_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	last_run_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS benchmark_runs (
	id TEXT PRIMARY KEY,
	profile_id TEXT NOT NULL DEFAULT '',
	profile_name TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	kotel_version TEXT NOT NULL DEFAULT '',
	grader_version INTEGER NOT NULL DEFAULT 1,
	status TEXT NOT NULL,
	participants_json TEXT NOT NULL,
	benchmarks_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	finished_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS benchmark_trials (
	id TEXT PRIMARY KEY,
	run_id TEXT NOT NULL REFERENCES benchmark_runs(id) ON DELETE CASCADE,
	participant_id TEXT NOT NULL,
	participant_label TEXT NOT NULL DEFAULT '',
	computer TEXT NOT NULL DEFAULT '',
	provider TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	engine TEXT NOT NULL DEFAULT '',
	effort TEXT NOT NULL DEFAULT '',
	is_local INTEGER NOT NULL DEFAULT 0,
	benchmark_id TEXT NOT NULL,
	status TEXT NOT NULL,
	score REAL NOT NULL DEFAULT 0,
	passed INTEGER NOT NULL DEFAULT 0,
	duration_ms INTEGER NOT NULL DEFAULT 0,
	ttft_ms INTEGER NOT NULL DEFAULT 0,
	gen_tok_s REAL NOT NULL DEFAULT 0,
	prompt_tok_s REAL NOT NULL DEFAULT 0,
	input_tokens INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	cached_input_tokens INTEGER NOT NULL DEFAULT 0,
	context_window INTEGER NOT NULL DEFAULT 0,
	steps INTEGER NOT NULL DEFAULT 0,
	cost_usd REAL NOT NULL DEFAULT 0,
	verifier_note TEXT NOT NULL DEFAULT '',
	error_text TEXT NOT NULL DEFAULT '',
	task_id TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL DEFAULT '',
	finished_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS benchmark_judges (
    dataset TEXT PRIMARY KEY,
    participant TEXT NOT NULL,
    label TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_benchmark_trials_run ON benchmark_trials(run_id);
CREATE INDEX IF NOT EXISTS idx_benchmark_runs_created ON benchmark_runs(created_at DESC);
`
	_, err := db.Exec(ddl)
	if err != nil {
		return fmt.Errorf("benchmarks store: migrate: %w", err)
	}
	// Old clients can continue inserting rows using the v1 default.
	var exists int
	if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('benchmark_runs') WHERE name='grader_version'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		_, err = db.Exec("ALTER TABLE benchmark_runs ADD COLUMN grader_version INTEGER NOT NULL DEFAULT 1")
	}
	if err != nil {
		return err
	}
	// Additive columns leave old history and single-attempt clients intact.
	for _, col := range []struct{ table, name, decl string }{
		{"benchmark_profiles", "repeats", "INTEGER NOT NULL DEFAULT 1"},
		{"benchmark_runs", "repeats", "INTEGER NOT NULL DEFAULT 1"},
		{"benchmark_trials", "attempt", "INTEGER NOT NULL DEFAULT 1"},
		{"benchmark_profiles", "task_limit", "INTEGER NOT NULL DEFAULT 0"},
		{"benchmark_runs", "task_limit", "INTEGER NOT NULL DEFAULT 0"},
		{"benchmark_profiles", "config_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"benchmark_runs", "config_json", "TEXT NOT NULL DEFAULT '{}'"},
		{"benchmark_trials", "case_id", "TEXT NOT NULL DEFAULT ''"},
		{"benchmark_trials", "response", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := db.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name=?", col.table, col.name).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := db.Exec("ALTER TABLE " + col.table + " ADD COLUMN " + col.name + " " + col.decl); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeRepeats(n *int) error {
	if *n == 0 {
		*n = 1
	}
	if *n < 1 || *n > 5 {
		return errors.New("Выберите от 1 до 5 прогонов")
	}
	return nil
}

// SaveProfile inserts or updates a reusable benchmark profile.
func (s *Store) SaveProfile(p Profile) (Profile, error) {
	if !validLimit(p.TaskLimit) {
		return Profile{}, errors.New("некорректный объём проверки")
	}
	if err := normalizeRepeats(&p.Repeats); err != nil {
		return Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(p.ID) == "" {
		p.ID = newID("bprof")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Profile{}, errors.New("profile name is required")
	}
	if p.CreatedAt == "" {
		p.CreatedAt = nowRFC3339()
	}
	pJSON, err := json.Marshal(nonNilStrings(p.Participants))
	if err != nil {
		return Profile{}, err
	}
	bJSON, err := json.Marshal(nonNilStrings(p.Benchmarks))
	if err != nil {
		return Profile{}, err
	}
	_, err = s.db.Exec(`
		INSERT INTO benchmark_profiles (id, name, participants_json, benchmarks_json, created_at, last_run_at, repeats, task_limit, config_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			repeats=excluded.repeats, task_limit=excluded.task_limit, config_json=excluded.config_json,
			participants_json = excluded.participants_json,
			benchmarks_json = excluded.benchmarks_json,
			last_run_at = CASE WHEN excluded.last_run_at <> '' THEN excluded.last_run_at ELSE benchmark_profiles.last_run_at END
	`, p.ID, p.Name, string(pJSON), string(bJSON), p.CreatedAt, p.LastRunAt, p.Repeats, p.TaskLimit, p.Config.encoded())
	return p, err
}

// TouchProfileLastRun records the latest run timestamp for a saved profile.
func (s *Store) TouchProfileLastRun(profileID, at string) error {
	if strings.TrimSpace(profileID) == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE benchmark_profiles SET last_run_at = ? WHERE id = ?`, at, profileID)
	return err
}

// DeleteProfile removes a saved profile by ID.
func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM benchmark_profiles WHERE id = ?`, strings.TrimSpace(id))
	return err
}

// ListProfiles returns all saved profiles newest-first.
func (s *Store) ListProfiles() ([]Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT id, name, participants_json, benchmarks_json, created_at, last_run_at, repeats, task_limit, config_json
		FROM benchmark_profiles
		ORDER BY CASE WHEN last_run_at <> '' THEN last_run_at ELSE created_at END DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var p Profile
		var pJSON, bJSON, cfgJSON string
		if err := rows.Scan(&p.ID, &p.Name, &pJSON, &bJSON, &p.CreatedAt, &p.LastRunAt, &p.Repeats, &p.TaskLimit, &cfgJSON); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(cfgJSON), &p.Config)
		_ = json.Unmarshal([]byte(pJSON), &p.Participants)
		_ = json.Unmarshal([]byte(bJSON), &p.Benchmarks)
		p.Participants = nonNilStrings(p.Participants)
		p.Benchmarks = nonNilStrings(p.Benchmarks)
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateRun inserts a new benchmark run record.
func (s *Store) CreateRun(r Run) (Run, error) {
	if err := normalizeRepeats(&r.Repeats); err != nil {
		return Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(r.ID) == "" {
		r.ID = newID("brun")
	}
	if r.CreatedAt == "" {
		r.CreatedAt = benchmarkTime()
	}
	if r.GraderVersion == 0 {
		r.GraderVersion = GraderVersion
	}
	if r.GraderVersion >= 4 {
		r.Counts = taskCounts(r.Benchmarks, r.TaskLimit)
	}
	if r.Status == "" {
		r.Status = "running"
	}
	pJSON, err := json.Marshal(r.Participants)
	if err != nil {
		return Run{}, err
	}
	bJSON, err := json.Marshal(nonNilStrings(r.Benchmarks))
	if err != nil {
		return Run{}, err
	}
	_, err = s.db.Exec(`
		INSERT INTO benchmark_runs (id, profile_id, profile_name, note, kotel_version, grader_version, status, participants_json, benchmarks_json, created_at, finished_at, repeats, task_limit, config_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, r.ID, r.ProfileID, r.ProfileName, r.Note, r.KotelVersion, r.GraderVersion, r.Status, string(pJSON), string(bJSON), r.CreatedAt, r.FinishedAt, r.Repeats, r.TaskLimit, r.Config.encoded())
	if err != nil {
		return Run{}, err
	}
	return r, nil
}

// UpdateRunStatus updates a run's status and finished_at timestamp.
func (s *Store) UpdateRunStatus(runID, status, finishedAt string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.summaries, runID)
	_, err := s.db.Exec(`UPDATE benchmark_runs SET status = ?, finished_at = ? WHERE id = ?`, status, finishedAt, runID)
	return err
}

// DeleteRun removes a run and its trials (via ON DELETE CASCADE).
func (s *Store) DeleteRun(runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.summaries, strings.TrimSpace(runID))
	_, err := s.db.Exec(`DELETE FROM benchmark_runs WHERE id = ?`, strings.TrimSpace(runID))
	return err
}

// UpsertTrial inserts or updates one trial result.
func (s *Store) UpsertTrial(t Trial) error {
	if t.Attempt == 0 {
		t.Attempt = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.summaries, t.RunID)
	if strings.TrimSpace(t.ID) == "" {
		t.ID = newID("btrial")
	}
	localInt := 0
	if t.Local {
		localInt = 1
	}
	passedInt := 0
	if t.Passed {
		passedInt = 1
	}
	_, err := s.db.Exec(`
		INSERT INTO benchmark_trials (
			id, run_id, participant_id, participant_label, computer, provider, model, engine, effort, is_local,
			benchmark_id, status, score, passed, duration_ms, ttft_ms, gen_tok_s, prompt_tok_s,
			input_tokens, output_tokens, cached_input_tokens, context_window, steps, cost_usd,
			verifier_note, error_text, task_id, started_at, finished_at, attempt, case_id, response
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status = excluded.status,
			score = excluded.score,
			passed = excluded.passed,
			duration_ms = excluded.duration_ms,
			ttft_ms = excluded.ttft_ms,
			gen_tok_s = excluded.gen_tok_s,
			prompt_tok_s = excluded.prompt_tok_s,
			input_tokens = excluded.input_tokens,
			output_tokens = excluded.output_tokens,
			cached_input_tokens = excluded.cached_input_tokens,
			context_window = excluded.context_window,
			steps = excluded.steps,
			cost_usd = excluded.cost_usd,
			verifier_note = excluded.verifier_note,
			error_text = excluded.error_text,
			task_id = excluded.task_id,
			started_at = excluded.started_at,
			finished_at = excluded.finished_at, attempt=excluded.attempt, case_id=excluded.case_id, response=excluded.response
	`,
		t.ID, t.RunID, t.ParticipantID, t.ParticipantLabel, t.Computer, t.Provider, t.Model, t.Engine, t.Effort, localInt,
		t.BenchmarkID, t.Status, t.Score, passedInt, t.DurationMs, t.TTFTMs, t.GenTokS, t.PromptTokS,
		t.InputTokens, t.OutputTokens, t.CachedInputTokens, t.ContextWindow, t.Steps, t.CostUSD,
		t.VerifierNote, t.ErrorText, t.TaskID, t.StartedAt, t.FinishedAt, t.Attempt, t.CaseID, t.Response,
	)
	return err
}

// ListRuns returns recent runs (newest first) with aggregated Scores and Perf summaries.
func (s *Store) ListRuns(limit int, includeTrials bool) ([]Run, error) {
	return s.listRuns(limit, includeTrials, false, "")
}

func (s *Store) listRuns(limit int, includeTrials, terminalOnly bool, before string) ([]Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`
		SELECT id, profile_id, profile_name, note, kotel_version, grader_version, status, participants_json, benchmarks_json, created_at, finished_at, repeats, task_limit, config_json
		FROM benchmark_runs
        WHERE (?=0 OR status<>'running')
        AND (?='' OR (created_at,rowid)<(SELECT created_at,rowid FROM benchmark_runs WHERE id=?))
		ORDER BY created_at DESC, rowid DESC
		LIMIT ?
	`, terminalOnly, before, before, limit)
	if err != nil {
		return nil, err
	}
	var runs []Run
	for rows.Next() {
		var r Run
		var pJSON, bJSON, cfgJSON string
		if err := rows.Scan(&r.ID, &r.ProfileID, &r.ProfileName, &r.Note, &r.KotelVersion, &r.GraderVersion, &r.Status, &pJSON, &bJSON, &r.CreatedAt, &r.FinishedAt, &r.Repeats, &r.TaskLimit, &cfgJSON); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal([]byte(cfgJSON), &r.Config)
		_ = json.Unmarshal([]byte(pJSON), &r.Participants)
		_ = json.Unmarshal([]byte(bJSON), &r.Benchmarks)
		if r.Participants == nil {
			r.Participants = []Participant{}
		}
		r.Benchmarks = nonNilStrings(r.Benchmarks)
		runs = append(runs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !includeTrials && len(runs) > 0 {
		return runs, s.fillSummariesLocked(runs)
	}
	for i := range runs {
		trials, err := s.listTrialsLocked(&runs[i])
		if err != nil {
			return nil, err
		}
		aggregateRunMetrics(&runs[i], trials)
		runs[i].Trials = trials
	}
	if runs == nil {
		runs = []Run{}
	}
	return runs, nil
}

// Window polling needs only score, error and performance fields. Read all
// selected runs in a single indexed query, without loading full trial records.
func (s *Store) fillSummariesLocked(runs []Run) error {
	ids := make([]any, 0, len(runs))
	byID := make(map[string]*Run, len(runs))
	for i := range runs {
		if data, ok := s.summaries[runs[i].ID]; ok && runs[i].Status != "running" {
			if err := json.Unmarshal(data, &runs[i]); err != nil {
				return err
			}
			continue
		}
		ids = append(ids, runs[i].ID)
		byID[runs[i].ID] = &runs[i]
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.db.Query(`SELECT run_id,participant_id,benchmark_id,status,score,duration_ms,ttft_ms,gen_tok_s,prompt_tok_s,input_tokens,output_tokens,context_window,cost_usd,error_text,attempt,case_id,started_at,finished_at FROM benchmark_trials
	WHERE run_id IN (`+strings.Repeat("?,", len(ids)-1)+`?) ORDER BY run_id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var batch []Trial
	var runID string
	for rows.Next() {
		var t Trial
		if err := rows.Scan(&t.RunID, &t.ParticipantID, &t.BenchmarkID, &t.Status, &t.Score, &t.DurationMs, &t.TTFTMs, &t.GenTokS, &t.PromptTokS, &t.InputTokens, &t.OutputTokens, &t.ContextWindow, &t.CostUSD, &t.ErrorText, &t.Attempt, &t.CaseID, &t.StartedAt, &t.FinishedAt); err != nil {
			return err
		}
		if runID != "" && runID != t.RunID {
			aggregateRunMetrics(byID[runID], batch)
			batch = batch[:0]
		}
		runID = t.RunID
		batch = append(batch, t)
	}
	if runID != "" {
		aggregateRunMetrics(byID[runID], batch)
	}
	for i := range runs {
		if runs[i].Scores == nil {
			aggregateRunMetrics(&runs[i], nil)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Memoize terminal reports only. Return independent values on each read.
	for _, r := range byID {
		if r.Status == "running" {
			continue
		}
		if s.summaries == nil || len(s.summaries) >= 100 {
			s.summaries = map[string][]byte{}
		}
		if data, e := json.Marshal(r); e == nil {
			s.summaries[r.ID] = data
		}
	}
	return nil
}

// GetRun returns one run by ID with full trials and aggregated metrics.
func (s *Store) GetRun(runID string) (Run, bool, error) {
	return s.runReport(runID, -1)
}

// ReportPage returns a bounded trial list with metrics for the entire run.
func (s *Store) ReportPage(runID string, offset int) (Run, bool, error) {
	if offset < 0 {
		return Run{}, false, errors.New("invalid offset")
	}
	return s.runReport(runID, offset)
}

func (s *Store) runReport(runID string, offset int) (Run, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r Run
	var pJSON, bJSON, cfgJSON string
	err := s.db.QueryRow(`
		SELECT id, profile_id, profile_name, note, kotel_version, grader_version, status, participants_json, benchmarks_json, created_at, finished_at, repeats, task_limit, config_json
		FROM benchmark_runs WHERE id = ?
	`, strings.TrimSpace(runID)).Scan(&r.ID, &r.ProfileID, &r.ProfileName, &r.Note, &r.KotelVersion, &r.GraderVersion, &r.Status, &pJSON, &bJSON, &r.CreatedAt, &r.FinishedAt, &r.Repeats, &r.TaskLimit, &cfgJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, err
	}
	_ = json.Unmarshal([]byte(cfgJSON), &r.Config)
	_ = json.Unmarshal([]byte(pJSON), &r.Participants)
	_ = json.Unmarshal([]byte(bJSON), &r.Benchmarks)
	if r.Participants == nil {
		r.Participants = []Participant{}
	}
	r.Benchmarks = nonNilStrings(r.Benchmarks)
	if offset >= 0 {
		summaries := []Run{r}
		if err := s.fillSummariesLocked(summaries); err != nil {
			return Run{}, false, err
		}
		r = summaries[0]
		trials, e := s.trialsLocked(&r, 51, offset)
		if e != nil {
			return Run{}, false, e
		}
		if len(trials) > 50 {
			r.NextOffset = offset + 50
			trials = trials[:50]
		}
		for i := range trials {
			t := &trials[i]
			t.measure()
			if set, ok := dataset(t.BenchmarkID); ok {
				for _, row := range set.rows() {
					if row.ID == t.CaseID {
						t.Question = row.question(set.id)
						break
					}
				}
			}
		}
		r.Trials = trials
		return r, true, nil
	}
	trials, err := s.listTrialsLocked(&r)
	if err != nil {
		return Run{}, false, err
	}
	aggregateRunMetrics(&r, trials)
	r.Trials = trials
	return r, true, nil
}

// Version 1 divided the input for all steps by the first step's time to
// first token. The actual prompt processing time cannot be recovered.
func (r *Run) promptRate(rate float64) float64 {
	if r.GraderVersion < 2 {
		return 0
	}
	return rate
}

func (s *Store) listTrialsLocked(run *Run) ([]Trial, error) {
	return s.trialsLocked(run, -1, 0)
}

func (s *Store) trialsLocked(run *Run, limit, offset int) ([]Trial, error) {
	rows, err := s.db.Query(`
		SELECT id, run_id, participant_id, participant_label, computer, provider, model, engine, effort, is_local,
			benchmark_id, status, score, passed, duration_ms, ttft_ms, gen_tok_s, prompt_tok_s,
			input_tokens, output_tokens, cached_input_tokens, context_window, steps, cost_usd,
			verifier_note, error_text, task_id, started_at, finished_at, attempt, case_id, CASE WHEN ? THEN response ELSE '' END
		FROM benchmark_trials
		WHERE run_id = ?
		ORDER BY rowid LIMIT ? OFFSET ?
	`, limit > 0, run.ID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trial{}
	for rows.Next() {
		var t Trial
		var localInt, passedInt int
		if err := rows.Scan(
			&t.ID, &t.RunID, &t.ParticipantID, &t.ParticipantLabel, &t.Computer, &t.Provider, &t.Model, &t.Engine, &t.Effort, &localInt,
			&t.BenchmarkID, &t.Status, &t.Score, &passedInt, &t.DurationMs, &t.TTFTMs, &t.GenTokS, &t.PromptTokS,
			&t.InputTokens, &t.OutputTokens, &t.CachedInputTokens, &t.ContextWindow, &t.Steps, &t.CostUSD,
			&t.VerifierNote, &t.ErrorText, &t.TaskID, &t.StartedAt, &t.FinishedAt, &t.Attempt, &t.CaseID, &t.Response,
		); err != nil {
			return nil, err
		}
		t.Local = localInt != 0
		t.Passed = passedInt != 0
		t.PromptTokS = run.promptRate(t.PromptTokS)
		// Older previews could retain the last of several conflicting keys.
		if t.VerifierNote == "invalid answer.json" {
			t.Response = ""
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TrialSummary rebuilds a list entry from a detailed report. Clients before
// 1.0.39 included execution errors in the average as zero-score answers.
func (r Run) TrialSummary() Run {
	if r.GraderVersion == 0 {
		r.GraderVersion = 1
	}
	if r.NextOffset == 0 && (r.GraderVersion < 4 || r.Scores == nil) {
		aggregateRunMetrics(&r, r.Trials)
	}
	r.NextOffset = 0
	r.Trials = nil
	return r
}

func (r *Run) recordTimeout(suite, participant string, seconds int) {
	if r.Timeouts == nil {
		r.Timeouts = make(map[string]map[string]int)
	}
	if r.Timeouts[suite] == nil {
		r.Timeouts[suite] = make(map[string]int)
	}
	r.Timeouts[suite][participant] = seconds
}

func aggregateRunMetrics(r *Run, trials []Trial) {
	r.aggregateTiming(trials)
	r.Timeouts = nil
	r.Outcomes = nil
	type slot struct{ suite, participant, caseID string }
	seen := map[slot]uint{}
	passes := map[slot]int{}

	if r.GraderVersion >= 4 {
		r.Counts = taskCounts(r.Benchmarks, r.TaskLimit)
		r.Outcomes = map[string]map[string]Outcome{}
		if r.Repeats == 0 {
			r.Repeats = 1
		}
	}
	r.Scores = make(map[string]map[string]float64)
	r.Errors = nil
	scored, failed := 0, 0
	r.Perf = make(map[string]PerfSummary)

	type accum struct {
		count       int
		genSum      float64
		genCount    int
		ttftSum     int64
		ttftCount   int
		promptSum   float64
		promptCount int
		maxCtx      int
		durMsSum    int64
		tokensSum   int64
		costSum     float64
	}
	accMap := make(map[string]*accum)

	for _, t := range trials {
		if r.GraderVersion >= 4 {
			k := slot{t.BenchmarkID, t.ParticipantID, t.CaseID}
			if t.Attempt < 1 || t.Attempt > r.Repeats || t.Attempt > 5 || seen[k]&(1<<t.Attempt) != 0 {
				failed++
				continue
			}
			seen[k] |= 1 << t.Attempt
			if r.Outcomes[k.suite] == nil {
				r.Outcomes[k.suite] = map[string]Outcome{}
			}
			o := r.Outcomes[k.suite][k.participant]
			o.ElapsedMs += t.ElapsedMs
			switch t.Status {
			case "error":
				o.Errors++
			case "passed", "failed":
				o.Scored++
				if t.Status == "passed" && t.Score == 100 {
					o.Solved++
					passes[k]++
					if passes[k] == 1 {
						o.AnyPass++
					}
					if passes[k] == r.Repeats {
						o.Stable++
					}
				}
				if t.Status == "failed" && t.ErrorText == ErrTrialTimeLimit.Error() {
					o.Timeouts++
				}
				o.MeanPoints += t.Score
			}
			r.Outcomes[k.suite][k.participant] = o
		}
		if t.Status == "error" {
			if r.Errors == nil {
				r.Errors = make(map[string]map[string]string)
			}
			if r.Errors[t.BenchmarkID] == nil {
				r.Errors[t.BenchmarkID] = make(map[string]string)
			}
			msg := t.ErrorText
			// Older versions only recorded the deadline error and elapsed time.
			if msg == "context deadline exceeded" && t.DurationMs >= 1000 {
				msg = fmt.Sprintf("context deadline exceeded (%d s)", (t.DurationMs+500)/1000)
			}
			if strings.Contains(msg, "executable file not found in $PATH") {
				msg = "CLI не найден в PATH фонового клиента"
			}
			if msg == "" {
				msg = "Ошибка выполнения"
			}
			if len(msg) > 320 && len([]rune(msg)) > 320 {
				msg = string([]rune(msg)[:320]) + "…"
			}
			r.Errors[t.BenchmarkID][t.ParticipantID] = msg
			failed++
		}
		if t.Status != "passed" && t.Status != "failed" {
			continue
		}
		if t.Status == "failed" && t.ErrorText == ErrTrialTimeLimit.Error() {
			r.recordTimeout(t.BenchmarkID, t.ParticipantID, int(TrialTimeLimit/time.Second))
		}
		scored++
		if r.Scores[t.BenchmarkID] == nil {
			r.Scores[t.BenchmarkID] = make(map[string]float64)
		}
		if r.GraderVersion < 4 {
			r.Scores[t.BenchmarkID][t.ParticipantID] = math.Round(t.Score*10) / 10
		}

		a := accMap[t.ParticipantID]
		if a == nil {
			a = &accum{}
			accMap[t.ParticipantID] = a
		}
		a.count++
		a.durMsSum += t.DurationMs
		a.tokensSum += t.InputTokens + t.OutputTokens
		a.costSum += t.CostUSD
		if t.GenTokS > 0 {
			a.genSum += t.GenTokS
			a.genCount++
		}
		if t.TTFTMs > 0 {
			a.ttftSum += t.TTFTMs
			a.ttftCount++
		}
		if rate := r.promptRate(t.PromptTokS); rate > 0 {
			a.promptSum += rate
			a.promptCount++
		}
		if t.ContextWindow > a.maxCtx {
			a.maxCtx = t.ContextWindow
		}
	}

	if r.GraderVersion >= 4 {
		for suite, group := range r.Outcomes {
			for id, o := range group {
				if o.Scored > 0 {
					o.MeanPoints = math.Round(10*o.MeanPoints/float64(o.Scored)) / 10
				}
				group[id] = o
				if o.Scored > 0 && o.Scored == r.Counts[suite]*r.Repeats && o.Errors == 0 {
					r.Scores[suite][id] = 100 * float64(o.Solved) / float64(o.Scored)
				}
			}
		}
	}
	// Older clients wrote "completed" even when no model ran. Derive
	// the display status without rewriting the owner's history.
	if r.Status == "completed" {
		// Counting rows is insufficient: a repeated slot can hide a missing
		// participant in an old database. Check the requested matrix itself.
		covered, expected := 0, 0
		for _, bid := range r.Benchmarks {
			for _, p := range r.Participants {
				if _, ok := r.Scores[bid][p.ID]; ok {
					covered++
					expected += max(1, r.Counts[bid]) * max(1, r.Repeats)
				}
			}
		}
		if expected != scored || covered == 0 || covered != len(r.Benchmarks)*len(r.Participants) {
			failed++
		}
		r.Status = runStatus(scored, failed)
	}
	for _, p := range r.Participants {
		a := accMap[p.ID]
		if a == nil || a.count == 0 {
			continue
		}
		ps := PerfSummary{
			GenSamples:     a.genCount,
			MaxCtxK:        a.maxCtx / 1000,
			AvgSec:         math.Round((float64(a.durMsSum)/float64(a.count)/1000.0)*10) / 10,
			TokensPerTaskK: math.Round((float64(a.tokensSum)/float64(a.count)/1000.0)*10) / 10,
			CostPerTaskUSD: math.Round((a.costSum/float64(a.count))*10000) / 10000,
			TrialsCount:    a.count,
		}
		if ps.MaxCtxK == 0 && p.ContextCap > 0 {
			ps.MaxCtxK = p.ContextCap / 1000
		}
		if a.genCount > 0 {
			ps.GenTokS = math.Round((a.genSum/float64(a.genCount))*10) / 10
		}
		if a.ttftCount > 0 {
			ps.TTFTMs = a.ttftSum / int64(a.ttftCount)
		}
		if a.promptCount > 0 {
			ps.PromptTokS = math.Round((a.promptSum/float64(a.promptCount))*10) / 10
		}
		r.Perf[p.ID] = ps
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// HLEJudge keeps the selected identity even while its computer is offline.
// Run and profile records separately pin the judge used for that comparison.
func (s *Store) HLEJudge() (id, label string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.db.QueryRow("SELECT participant,label FROM benchmark_judges WHERE dataset='hle'").Scan(&id, &label)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

func (s *Store) SetHLEJudge(id, label string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		_, err := s.db.Exec("DELETE FROM benchmark_judges WHERE dataset='hle'")
		return err
	}
	_, err := s.db.Exec("INSERT OR REPLACE INTO benchmark_judges(dataset,participant,label) VALUES('hle',?,?)", id, label)
	return err
}
