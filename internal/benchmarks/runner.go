package benchmarks

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Only the executor's own time budget can produce this outcome. A provider
// timeout or a cancelled run does not tell us whether the model could solve it.
const TrialTimeLimit = 4 * time.Minute

var ErrTrialTimeLimit = fmt.Errorf("benchmark trial time limit (%d s)", TrialTimeLimit/time.Second)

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
	closed bool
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

// Close prevents a pending start from racing store shutdown.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	if r.cancel != nil {
		r.cancel()
	}
	r.mu.Unlock()
	r.Wait()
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
	seen := make(map[string]bool)
	for _, p := range req.Participants {
		if p.ID == "" || seen[p.ID] {
			return Run{}, errors.New("модель не указана или выбрана дважды")
		}
		seen[p.ID] = true
	}
	seen = make(map[string]bool)
	var validSuites []suiteSpec
	for _, id := range req.BenchmarkIDs {
		sp, ok := lookupSuite(strings.TrimSpace(id))
		if !ok || seen[sp.def.ID] {
			return Run{}, fmt.Errorf("неизвестное или повторное задание %q", id)
		}
		seen[sp.def.ID] = true
		validSuites = append(validSuites, sp)
	}
	if len(validSuites) == 0 {
		return Run{}, errors.New("select at least one benchmark")
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return Run{}, errors.New("Котёл завершает работу")
	}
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
		if err != nil {
			r.mu.Unlock()
			return Run{}, err
		}
		profileID = prof.ID
	} else if profileID != "" {
		if err := r.store.TouchProfileLastRun(profileID, startedAt); err != nil {
			r.mu.Unlock()
			return Run{}, err
		}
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
		r.cancel()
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
	var resultMu sync.Mutex
	var scored, failed int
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
					trial := r.runOneTrial(ctx, run.ID, p, sp)
					err := r.store.UpsertTrial(trial)
					resultMu.Lock()
					if err != nil || trial.Status == "error" {
						failed++
					} else if trial.Status != "cancelled" {
						scored++
					}
					resultMu.Unlock()
					if err != nil {
						return
					}
					r.incDone()
				}
			}
		}(compParts)
	}
	wg.Wait()

	finalStatus := runStatus(scored, failed)
	if ctx.Err() != nil {
		finalStatus = "cancelled"
	}
	if err := r.store.UpdateRunStatus(run.ID, finalStatus, nowRFC3339()); err != nil {
		log.Print("benchmark final status could not be saved")
	}
	_ = os.RemoveAll(filepath.Join(r.workRoot, run.ID))
}

func runStatus(scored, failed int) string {
	if failed == 0 {
		return "completed"
	}
	if scored == 0 {
		return "failed"
	}
	return "partial"
}

func (r *Runner) runOneTrial(ctx context.Context, runID string, p Participant, sp suiteSpec) Trial {
	trialID := newID("btrial")
	r.mu.Lock()
	if r.active != nil {
		r.active.CurrentLabel = p.Label
		r.active.CurrentModel = ""
		if !p.Local {
			r.active.CurrentModel = p.Model
		}
		r.active.CurrentSuite = sp.def.Name
	}
	r.mu.Unlock()

	workDir := filepath.Join(r.workRoot, runID, trialID)
	trial := Trial{
		ID: trialID, RunID: runID, ParticipantID: p.ID, ParticipantLabel: p.Label,
		Computer: p.Computer, Provider: p.Provider, Model: p.Model, Engine: p.Engine, Effort: p.Effort, Local: p.Local,
		BenchmarkID: sp.def.ID, StartedAt: nowRFC3339(),
	}
	fail := func(err error) Trial {
		trial.Status, trial.ErrorText, trial.FinishedAt = "error", err.Error(), nowRFC3339()
		return trial
	}
	if err := os.MkdirAll(workDir, 0700); err != nil {
		return fail(err)
	}
	defer os.RemoveAll(workDir)
	prompt, err := sp.prepare(workDir)
	if err != nil {
		return fail(err)
	}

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

	trial.DurationMs, trial.TTFTMs = durMs, out.TTFTMs
	trial.GenTokS, trial.PromptTokS = out.GenTokS, out.PromptTokS
	trial.InputTokens, trial.OutputTokens, trial.CachedInputTokens = out.InputTokens, out.OutputTokens, out.CachedInputTokens
	trial.ContextWindow, trial.Steps, trial.TaskID = out.ContextWindow, out.Steps, out.TaskID
	trial.FinishedAt = nowRFC3339()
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
	} else if errors.Is(out.Err, ErrTrialTimeLimit) {
		trial.Status = "failed"
		trial.ErrorText = ErrTrialTimeLimit.Error()
	} else if out.Err != nil {
		trial.Status = "error"
		trial.ErrorText = out.Err.Error()
	} else {
		score, passed, note := sp.verify(workDir, out.Reply)
		if score == unsupportedScore {
			return fail(errors.New(note))
		}
		trial.Score = score
		trial.Passed = passed
		trial.VerifierNote = note
		if passed {
			trial.Status = "passed"
		} else {
			trial.Status = "failed"
		}
	}

	return trial
}

func (r *Runner) incDone() {
	r.mu.Lock()
	if r.active != nil {
		r.active.DoneTrials++
	}
	r.mu.Unlock()
}
