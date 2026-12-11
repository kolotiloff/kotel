package benchmarks

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TrialInput is passed to the supervisor's executor for one (participant, benchmark) trial.
type TrialInput struct {
	RunID       string
	TrialID     string
	Participant Participant
	BenchmarkID string
	SuiteName   string
	Workspace   string
	Prompt      string
}

// TrialOutput captures the raw execution result and telemetry from the executor.
type TrialOutput struct {
	TaskID            string
	Reply             string
	DurationMs        int64
	TTFTMs            int64
	GenTokS           float64
	PromptTokS        float64
	InputTokens       int64
	OutputTokens      int64
	CachedInputTokens int64
	ContextWindow     int
	Steps             int
	ReportedCostUSD   float64
	Err               error
}

// Executor runs a single benchmark trial on a target participant.
type Executor func(ctx context.Context, in TrialInput) TrialOutput

// Runner coordinates background benchmark runs, persists trials to benchmarks.sqlite,
// and exposes live progress and cancellation.
type Runner struct {
	store    *Store
	workRoot string
	exec     Executor

	mu     sync.Mutex
	active *ActiveRunProgress
	cancel context.CancelFunc
	doneCh chan struct{}
}

// NewRunner creates a Runner backed by store and executor.
func NewRunner(store *Store, workRoot string, exec Executor) *Runner {
	return &Runner{
		store:    store,
		workRoot: workRoot,
		exec:     exec,
	}
}

// Active returns a copy of the currently running benchmark progress, or nil if idle.
func (r *Runner) Active() *ActiveRunProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == nil {
		return nil
	}
	cp := *r.active
	return &cp
}

// Cancel stops the currently active benchmark run, if any.
func (r *Runner) Cancel() bool {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

// Wait blocks until the current run finishes (useful in tests).
func (r *Runner) Wait() {
	r.mu.Lock()
	ch := r.doneCh
	r.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

// Start validates req, creates the run (and optional profile) in benchmarks.sqlite,
// and launches execution in the background.
func (r *Runner) Start(req StartRunRequest) (Run, error) {
	if r.store == nil || r.exec == nil {
		return Run{}, errors.New("benchmarks runner is not configured")
	}
	if len(req.Participants) == 0 {
		return Run{}, errors.New("select at least one model/agent")
	}
	var validSuites []suiteSpec
	for _, id := range req.BenchmarkIDs {
		if sp, ok := lookupSuite(strings.TrimSpace(id)); ok {
			validSuites = append(validSuites, sp)
		}
	}
	if len(validSuites) == 0 {
		return Run{}, errors.New("select at least one benchmark")
	}

	r.mu.Lock()
	if r.active != nil {
		r.mu.Unlock()
		return Run{}, errors.New("a benchmark run is already in progress")
	}

	startedAt := nowRFC3339()
	profileID := strings.TrimSpace(req.ProfileID)
	profileName := strings.TrimSpace(req.ProfileName)
	if profileName == "" {
		profileName = strings.TrimSpace(req.Note)
	}
	if profileName == "" {
		profileName = fmt.Sprintf("%d × %d", len(req.Participants), len(validSuites))
	}

	benchIDs := make([]string, 0, len(validSuites))
	for _, s := range validSuites {
		benchIDs = append(benchIDs, s.def.ID)
	}
	partIDs := make([]string, 0, len(req.Participants))
	for _, p := range req.Participants {
		partIDs = append(partIDs, p.ID)
	}

	if req.SaveProfile {
		prof, err := r.store.SaveProfile(Profile{
			ID:           profileID,
			Name:         profileName,
			Participants: partIDs,
			Benchmarks:   benchIDs,
			CreatedAt:    startedAt,
			LastRunAt:    startedAt,
		})
		if err == nil {
			profileID = prof.ID
		}
	} else if profileID != "" {
		_ = r.store.TouchProfileLastRun(profileID, startedAt)
	}

	run, err := r.store.CreateRun(Run{
		ProfileID:    profileID,
		ProfileName:  profileName,
		Note:         strings.TrimSpace(req.Note),
		KotelVersion: strings.TrimSpace(req.KotelVersion),
		Status:       "running",
		CreatedAt:    startedAt,
		Participants: req.Participants,
		Benchmarks:   benchIDs,
	})
	if err != nil {
		r.mu.Unlock()
		return Run{}, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan struct{})
	r.cancel = cancel
	r.doneCh = doneCh
	r.active = &ActiveRunProgress{
		RunID:       run.ID,
		ProfileName: run.ProfileName,
		TotalTrials: len(req.Participants) * len(validSuites),
		DoneTrials:  0,
		StartedAt:   startedAt,
	}
	r.mu.Unlock()

	go r.executeRun(ctx, run, req.Participants, validSuites, doneCh)
	return run, nil
}

func (r *Runner) executeRun(ctx context.Context, run Run, participants []Participant, suites []suiteSpec, doneCh chan struct{}) {
	defer close(doneCh)
	defer func() {
		r.mu.Lock()
		r.active = nil
		r.cancel = nil
		r.mu.Unlock()
	}()

	// Group participants by computer so different computers run in parallel,
	// while trials on the same computer run sequentially (avoiding GPU contention).
	byComputer := make(map[string][]Participant)
	var computerOrder []string
	for _, p := range participants {
		key := strings.TrimSpace(p.Computer)
		if _, ok := byComputer[key]; !ok {
			computerOrder = append(computerOrder, key)
		}
		byComputer[key] = append(byComputer[key], p)
	}

	var wg sync.WaitGroup
	for _, comp := range computerOrder {
		compParts := byComputer[comp]
		wg.Add(1)
		go func(parts []Participant) {
			defer wg.Done()
			for _, p := range parts {
				for _, sp := range suites {
					if ctx.Err() != nil {
						return
					}
					r.runOneTrial(ctx, run.ID, p, sp)
				}
			}
		}(compParts)
	}
	wg.Wait()

	finalStatus := "completed"
	if ctx.Err() != nil {
		finalStatus = "cancelled"
	}
	_ = r.store.UpdateRunStatus(run.ID, finalStatus, nowRFC3339())
	_ = os.RemoveAll(filepath.Join(r.workRoot, run.ID))
}

func (r *Runner) runOneTrial(ctx context.Context, runID string, p Participant, sp suiteSpec) {
	trialID := newID("btrial")
	r.mu.Lock()
	if r.active != nil {
		r.active.CurrentLabel = p.Label
		r.active.CurrentSuite = sp.def.Name
	}
	r.mu.Unlock()

	workDir := filepath.Join(r.workRoot, runID, trialID)
	_ = os.RemoveAll(workDir)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		_ = r.store.UpsertTrial(Trial{
			ID: trialID, RunID: runID, ParticipantID: p.ID, ParticipantLabel: p.Label,
			Computer: p.Computer, Provider: p.Provider, Model: p.Model, Engine: p.Engine, Effort: p.Effort, Local: p.Local,
			BenchmarkID: sp.def.ID, Status: "error", ErrorText: err.Error(), StartedAt: nowRFC3339(), FinishedAt: nowRFC3339(),
		})
		r.incDone()
		return
	}
	defer os.RemoveAll(workDir)

	prompt, err := sp.prepare(workDir)
	if err != nil {
		_ = r.store.UpsertTrial(Trial{
			ID: trialID, RunID: runID, ParticipantID: p.ID, ParticipantLabel: p.Label,
			Computer: p.Computer, Provider: p.Provider, Model: p.Model, Engine: p.Engine, Effort: p.Effort, Local: p.Local,
			BenchmarkID: sp.def.ID, Status: "error", ErrorText: err.Error(), StartedAt: nowRFC3339(), FinishedAt: nowRFC3339(),
		})
		r.incDone()
		return
	}

	startedAt := nowRFC3339()
	t0 := time.Now()
	out := r.exec(ctx, TrialInput{
		RunID:       runID,
		TrialID:     trialID,
		Participant: p,
		BenchmarkID: sp.def.ID,
		SuiteName:   sp.def.Name,
		Workspace:   workDir,
		Prompt:      prompt,
	})
	durMs := out.DurationMs
	if durMs <= 0 {
		durMs = time.Since(t0).Milliseconds()
	}

	trial := Trial{
		ID:                trialID,
		RunID:             runID,
		ParticipantID:     p.ID,
		ParticipantLabel:  p.Label,
		Computer:          p.Computer,
		Provider:          p.Provider,
		Model:             p.Model,
		Engine:            p.Engine,
		Effort:            p.Effort,
		Local:             p.Local,
		BenchmarkID:       sp.def.ID,
		DurationMs:        durMs,
		TTFTMs:            out.TTFTMs,
		GenTokS:           out.GenTokS,
		PromptTokS:        out.PromptTokS,
		InputTokens:       out.InputTokens,
		OutputTokens:      out.OutputTokens,
		CachedInputTokens: out.CachedInputTokens,
		ContextWindow:     out.ContextWindow,
		Steps:             out.Steps,
		TaskID:            out.TaskID,
		StartedAt:         startedAt,
		FinishedAt:        nowRFC3339(),
	}
	if trial.ContextWindow <= 0 {
		trial.ContextWindow = p.ContextCap
	}
	// Compute effective generation speed when the provider CLI did not report tok/s directly.
	if trial.GenTokS <= 0 && trial.OutputTokens > 0 && trial.DurationMs > 0 {
		genSec := float64(trial.DurationMs-trial.TTFTMs) / 1000.0
		if genSec <= 0.05 {
			genSec = float64(trial.DurationMs) / 1000.0
		}
		if genSec > 0 {
			trial.GenTokS = math.Round((float64(trial.OutputTokens)/genSec)*10) / 10
		}
	}
	trial.CostUSD = EstimateCostUSD(p.Provider, p.Model, p.Local, trial.InputTokens, trial.CachedInputTokens, trial.OutputTokens, out.ReportedCostUSD)

	if ctx.Err() != nil {
		trial.Status = "cancelled"
		trial.ErrorText = "cancelled"
	} else if out.Err != nil {
		trial.Status = "error"
		trial.ErrorText = out.Err.Error()
	} else {
		score, passed, note := sp.verify(workDir, out.Reply)
		trial.Score = score
		trial.Passed = passed
		trial.VerifierNote = note
		if passed {
			trial.Status = "passed"
		} else {
			trial.Status = "failed"
		}
	}

	_ = r.store.UpsertTrial(trial)
	r.incDone()
}

func (r *Runner) incDone() {
	r.mu.Lock()
	if r.active != nil {
		r.active.DoneTrials++
	}
	r.mu.Unlock()
}
