package benchmarks

import (
	"encoding/json"
	"time"
)

// Category groups related benchmark suites in the UI and MCP reports.
type Category struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SuiteDef describes a selectable benchmark suite in the built-in catalog.
type SuiteDef struct {
	Version  string `json:"version,omitempty"`
	Images   bool   `json:"images,omitempty"`
	Judge    bool   `json:"judge,omitempty"`
	Count    int    `json:"count,omitempty"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Desc     string `json:"desc"`
	Category string `json:"category"`
}

// PickerChoice is transient. Comparisons, saved profiles and launches keep
// the exact participant ID for each selectable model and effort level.
type PickerChoice struct {
	Peer       string `json:"peer,omitempty"`
	Group      string `json:"group"`
	Name       string `json:"name"`
	Level      string `json:"level,omitempty"`
	Runner     string `json:"runner,omitempty"`
	Additional bool   `json:"additional,omitempty"`
}

// WorkLimits freezes only the built-in runner settings for one comparison.
// Instructions, endpoint credentials and account data stay out of results.
type WorkLimits struct {
	MaxSteps     int    `json:"max_steps"`
	StepTimeoutS int    `json:"step_timeout_s"`
	Checks       string `json:"checks"`
}

// Participant identifies one concrete testable configuration:
// (computer + provider + model + effort + engine + harness).
type Participant struct {
	Work              *WorkLimits   `json:"work,omitempty"`
	Choice            *PickerChoice `json:"choice,omitempty"`
	Harness           string        `json:"harness,omitempty"`
	HarnessVersion    string        `json:"harness_version,omitempty"`
	ID                string        `json:"id"`
	Computer          string        `json:"computer"`
	Provider          string        `json:"provider"` // local | codex | claude | grok | antigravity | cursor
	Model             string        `json:"model"`    // model selector passed to StartTask
	Engine            string        `json:"engine,omitempty"`
	Effort            string        `json:"effort,omitempty"`
	Label             string        `json:"label"`
	Sub               string        `json:"sub"`
	Local             bool          `json:"local"`
	UnavailableReason string        `json:"unavailable_reason,omitempty"`
	LegacyIDs         []string      `json:"-"`
	RemotePeer        string        `json:"-"`
	RemoteModel       string        `json:"-"`
	Available         bool          `json:"available"`
	ContextCap        int           `json:"context_cap,omitempty"`
}

// Profile is a reusable preset of participants and benchmark suites.
type Config struct {
	JudgeID    string            `json:"judge_id,omitempty"`
	JudgeLabel string            `json:"judge_label,omitempty"`
	Steps      int               `json:"max_steps,omitempty"`
	Versions   map[string]string `json:"versions,omitempty"`
}

func (c Config) encoded() string { b, _ := json.Marshal(c); return string(b) }

type Profile struct {
	Config
	TaskLimit    int      `json:"task_limit,omitempty"`
	Repeats      int      `json:"repeats,omitempty"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Participants []string `json:"participants"`
	Benchmarks   []string `json:"benchmarks"`
	CreatedAt    string   `json:"created_at"`
	LastRunAt    string   `json:"last_run_at,omitempty"`
}

// Trial records the outcome of running one benchmark suite on one participant.
type Trial struct {
	Response          string  `json:"response,omitempty"`
	Question          string  `json:"question,omitempty"`
	CaseID            string  `json:"case_id,omitempty"`
	Attempt           int     `json:"attempt"`
	ID                string  `json:"id"`
	RunID             string  `json:"run_id"`
	ParticipantID     string  `json:"participant_id"`
	ParticipantLabel  string  `json:"participant_label"`
	Computer          string  `json:"computer"`
	Provider          string  `json:"provider"`
	Model             string  `json:"model"`
	Engine            string  `json:"engine,omitempty"`
	Effort            string  `json:"effort,omitempty"`
	Local             bool    `json:"local"`
	BenchmarkID       string  `json:"benchmark_id"`
	Status            string  `json:"status"` // queued | running | passed | failed | error | cancelled
	Score             float64 `json:"score"`  // 0..100
	Passed            bool    `json:"passed"`
	DurationMs        int64   `json:"duration_ms"`          // worker time for throughput
	ElapsedMs         int64   `json:"elapsed_ms,omitempty"` // complete trial including verification
	TTFTMs            int64   `json:"ttft_ms"`
	GenTokS           float64 `json:"gen_tok_s"`
	PromptTokS        float64 `json:"prompt_tok_s"`
	InputTokens       int64   `json:"input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	CachedInputTokens int64   `json:"cached_input_tokens"`
	ContextWindow     int     `json:"context_window"`
	Steps             int     `json:"steps"`
	CostUSD           float64 `json:"cost_usd"`
	VerifierNote      string  `json:"verifier_note,omitempty"`
	ErrorText         string  `json:"error_text,omitempty"`
	TaskID            string  `json:"task_id,omitempty"`
	StartedAt         string  `json:"started_at,omitempty"`
	FinishedAt        string  `json:"finished_at,omitempty"`
}

// PerfSummary aggregates speed, token, and cost metrics for one participant in a run.
type PerfSummary struct {
	GenSamples     int     `json:"gen_samples"`
	GenTokS        float64 `json:"gen_tok_s"`
	TTFTMs         int64   `json:"ttft_ms"`
	PromptTokS     float64 `json:"prompt_tok_s"`
	MaxCtxK        int     `json:"max_ctx_k"`
	AvgSec         float64 `json:"avg_sec"`
	TokensPerTaskK float64 `json:"tokens_per_task_k"`
	CostPerTaskUSD float64 `json:"cost_per_task_usd"`
	TrialsCount    int     `json:"trials_count"`
}

// Outcome separates achieved points from the number of full solutions.
// Only fully scored sets receive a pass rate.
type Outcome struct {
	ElapsedMs  int64   `json:"elapsed_ms,omitempty"`
	AnyPass    int     `json:"any_pass"`
	Stable     int     `json:"stable"`
	Solved     int     `json:"solved"`
	Scored     int     `json:"scored"`
	Errors     int     `json:"errors,omitempty"`
	Timeouts   int     `json:"timeouts,omitempty"`
	MeanPoints float64 `json:"mean_points"`
}

type SuiteTiming struct {
	Trials    int   `json:"trials"`
	ElapsedMs int64 `json:"elapsed_ms,omitempty"`
	Estimated bool  `json:"estimated,omitempty"`
}

// Run is one timestamped benchmark execution across a set of participants and suites.
type Run struct {
	Config
	ElapsedMs     int64                         `json:"elapsed_ms,omitempty"`
	SuiteTimings  map[string]SuiteTiming        `json:"suite_timings,omitempty"`
	NextOffset    int                           `json:"next_offset,omitempty"`
	Counts        map[string]int                `json:"counts,omitempty"`
	TaskLimit     int                           `json:"task_limit,omitempty"`
	Repeats       int                           `json:"repeats,omitempty"`
	GraderVersion int                           `json:"grader_version"`
	ID            string                        `json:"id"`
	ProfileID     string                        `json:"profile_id,omitempty"`
	ProfileName   string                        `json:"profile_name"`
	Note          string                        `json:"note,omitempty"`
	KotelVersion  string                        `json:"kotel_version"`
	Status        string                        `json:"status"` // running | completed | partial | failed | cancelled | interrupted
	CreatedAt     string                        `json:"created_at"`
	FinishedAt    string                        `json:"finished_at,omitempty"`
	Participants  []Participant                 `json:"participants"`
	Benchmarks    []string                      `json:"benchmarks"`
	Outcomes      map[string]map[string]Outcome `json:"outcomes,omitempty"`
	Scores        map[string]map[string]float64 `json:"scores"`             // benchmark_id -> participant_id -> score (0..100)
	Timeouts      map[string]map[string]int     `json:"timeouts,omitempty"` // scored failures by suite and participant, in seconds
	Errors        map[string]map[string]string  `json:"errors,omitempty"`   // unscored execution errors by suite and participant
	Perf          map[string]PerfSummary        `json:"perf"`               // participant_id -> aggregated perf
	Trials        []Trial                       `json:"trials,omitempty"`
}

// ActiveTrial is a live task on one computer. Only display fields leave the runner.
type ActiveTrial struct {
	Computer  string `json:"computer,omitempty"`
	Label     string `json:"label"`
	Model     string `json:"model,omitempty"`
	Suite     string `json:"suite"`
	StartedAt string `json:"started_at"`
}

// ActiveRunProgress reports live progress for an in-flight benchmark run.
type ActiveRunProgress struct {
	CurrentTrials []ActiveTrial `json:"current_trials,omitempty"`
	RunID         string        `json:"run_id"`
	ProfileName   string        `json:"profile_name"`
	TotalTrials   int           `json:"total_trials"`
	DoneTrials    int           `json:"done_trials"`
	CurrentLabel  string        `json:"current_label,omitempty"`
	CurrentModel  string        `json:"current_model,omitempty"`
	CurrentSuite  string        `json:"current_suite,omitempty"`
	StartedAt     string        `json:"started_at"`
}

// StartRunRequest starts a new benchmark run.
type StartRunRequest struct {
	Config
	Judge          *Participant  `json:"-"`
	TaskLimit      int           `json:"task_limit,omitempty"`
	Repeats        int           `json:"repeats,omitempty"`
	ProfileID      string        `json:"profile_id,omitempty"`
	ProfileName    string        `json:"profile_name,omitempty"`
	Note           string        `json:"note,omitempty"`
	SaveProfile    bool          `json:"save_profile,omitempty"`
	ParticipantIDs []string      `json:"participant_ids"`
	BenchmarkIDs   []string      `json:"benchmark_ids"`
	Participants   []Participant `json:"-"` // resolved by supervisor before runner starts
	KotelVersion   string        `json:"-"`
}

type ReportSource struct {
	Peer string `json:"peer"`
	Name string `json:"name"`
}

// StateView is the full payload returned to the Benchmarks UI and MCP tools.
type StateView struct {
	JudgeID      string             `json:"judge_id,omitempty"`
	JudgeLabel   string             `json:"judge_label,omitempty"`
	Computers    []ReportSource     `json:"computers,omitempty"`
	Sources      []ReportSource     `json:"sources,omitempty"`
	Categories   []Category         `json:"categories"`
	Catalog      []SuiteDef         `json:"catalog"`
	Participants []Participant      `json:"participants"`
	Profiles     []Profile          `json:"profiles"`
	Runs         []Run              `json:"runs"`
	Active       *ActiveRunProgress `json:"active,omitempty"`
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}
