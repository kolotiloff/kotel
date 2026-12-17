package benchmarks

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Only the executor's own time budget can produce this outcome. A provider
// timeout or a cancelled run does not tell us whether the model could solve it.
const TrialTimeLimit = 4 * time.Minute

var ErrVision = errors.New("не удалось подтвердить поддержку изображений. Выберите текстовый режим HLE")
var ErrTrialTimeLimit = fmt.Errorf("benchmark trial time limit (%d s)", TrialTimeLimit/time.Second)

// TrialInput is passed to the supervisor's executor for one (participant, benchmark) trial.
type TrialInput struct {
	Judge        bool
	Image        string
	VerifyVision bool
	RunID        string
	TrialID      string
	Participant  Participant
	BenchmarkID  string
	SuiteName    string
	Workspace    string
	Prompt       string
}

// TrialOutput captures the raw execution result and telemetry from the executor.
type TrialOutput struct {
	StreamTimedOut    bool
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
	cp.CurrentTrials = slices.Clone(cp.CurrentTrials)
	if n := len(cp.CurrentTrials); n > 0 {
		latest := cp.CurrentTrials[n-1]
		cp.CurrentLabel, cp.CurrentModel, cp.CurrentSuite = latest.Label, latest.Model, latest.Suite
	}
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

func validLimit(n int) bool { return n >= -1 && n <= MaximumTaskLimit() }

// Start validates req, creates the run (and optional profile) in benchmarks.sqlite,
// and launches execution in the background.
func (r *Runner) Start(req StartRunRequest) (Run, error) {
	if !validLimit(req.TaskLimit) {
		return Run{}, errors.New("некорректный объём проверки")
	}
	if err := normalizeRepeats(&req.Repeats); err != nil {
		return Run{}, err
	}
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
	var sets []sampleSet
	for _, id := range req.BenchmarkIDs {
		sp, ok := r.store.dataset(strings.TrimSpace(id))
		if !ok || seen[sp.id] {
			return Run{}, fmt.Errorf("неизвестное или повторное задание %q", id)
		}
		seen[sp.id] = true
		sets = append(sets, sp)
	}
	if err := configure(&req, sets); err != nil {
		return Run{}, err
	}
	if len(sets) == 0 {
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

	startedAt := benchmarkTime()
	profileID := strings.TrimSpace(req.ProfileID)
	profileName := strings.TrimSpace(req.ProfileName)
	if profileName == "" {
		profileName = strings.TrimSpace(req.Note)
	}
	if profileName == "" {
		profileName = fmt.Sprintf("%d × %d", len(req.Participants), len(sets))
	}

	benchIDs := make([]string, 0, len(sets))
	for _, s := range sets {
		benchIDs = append(benchIDs, s.id)
	}
	partIDs := make([]string, 0, len(req.Participants))
	for _, p := range req.Participants {
		partIDs = append(partIDs, p.ID)
	}

	if req.SaveProfile {
		prof, err := r.store.SaveProfile(Profile{Config: req.Config,
			Repeats: req.Repeats, TaskLimit: req.TaskLimit,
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

	run, err := r.store.CreateRun(Run{Config: req.Config,
		Repeats: req.Repeats, TaskLimit: req.TaskLimit,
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

	jobs := expandSuites(sets, run.Counts)
	for i := range jobs {
		if jobs[i].item != nil && jobs[i].item.Free {
			jobs[i].judge = req.Judge
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan struct{})
	r.cancel = cancel
	r.doneCh = doneCh
	r.active = &ActiveRunProgress{
		RunID:       run.ID,
		ProfileName: run.ProfileName,
		TotalTrials: len(req.Participants) * len(jobs) * req.Repeats,
		DoneTrials:  0,
		StartedAt:   startedAt,
	}
	r.mu.Unlock()

	go r.executeRun(ctx, run, req.Participants, jobs, doneCh)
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
				visionChecked := false
				visionFailed := false
				for attempt := 1; attempt <= run.Repeats; attempt++ {
					for _, sp := range suites {
						if ctx.Err() != nil {
							return
						}
						if sp.item != nil && sp.item.Image != "" && p.Local && visionFailed {
							sp.rejectVision = true
						}
						if sp.item != nil && sp.item.Image != "" && !visionChecked && p.Local {
							sp.verifyVision = true
							visionChecked = true
						}
						trial := r.runOneTrial(ctx, run.ID, p, sp, attempt)
						if trial.ErrorText == ErrVision.Error() {
							visionFailed = true
						}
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
			}
		}(compParts)
	}
	wg.Wait()

	finalStatus := runStatus(scored, failed)
	if ctx.Err() != nil {
		finalStatus = "cancelled"
	}
	if err := r.store.UpdateRunStatus(run.ID, finalStatus, benchmarkTime()); err != nil {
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

func (r *Runner) runOneTrial(ctx context.Context, runID string, p Participant, sp suiteSpec, attempt int) (trial Trial) {
	trialID := newID("btrial")
	current := ActiveTrial{Computer: p.Computer, Label: p.Label, Suite: sp.def.Name, StartedAt: benchmarkTime()}
	if !p.Local {
		current.Model = p.Model
	}
	if attempt > 1 {
		current.Suite += fmt.Sprintf(" (%d)", attempt)
	}
	r.mu.Lock()
	if r.active != nil {
		r.active.CurrentTrials = append(r.active.CurrentTrials, current)
	}
	r.mu.Unlock()
	defer func() {
		trial.FinishedAt = benchmarkTime()
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.active != nil {
			r.active.CurrentTrials = slices.DeleteFunc(r.active.CurrentTrials, func(a ActiveTrial) bool { return a.Computer == p.Computer })
		}
	}()

	workDir := filepath.Join(r.workRoot, runID, trialID)
	trial = Trial{Attempt: attempt, CaseID: sp.caseID,
		ID: trialID, RunID: runID, ParticipantID: p.ID, ParticipantLabel: p.Label,
		Computer: p.Computer, Provider: p.Provider, Model: p.Model, Engine: p.Engine, Effort: p.Effort, Local: p.Local,
		BenchmarkID: sp.def.ID, StartedAt: current.StartedAt,
	}

	fail := func(err error) Trial {
		trial.Status, trial.ErrorText = "error", err.Error()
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

	if sp.rejectVision {
		return fail(ErrVision)
	}
	var image string
	if sp.item != nil && sp.item.Image != "" {
		image, err = attachHLE(*sp.item, workDir)
		if err != nil {
			return fail(errors.New("не удалось прочитать изображение HLE"))
		}
		prompt += "\nUse the attached image " + image + " for this question."
	}
	t0 := time.Now()
	out := r.exec(ctx, TrialInput{
		RunID:       runID,
		TrialID:     trialID,
		Participant: p,
		BenchmarkID: sp.def.ID,
		SuiteName:   sp.def.Name,
		Workspace:   workDir,
		Prompt:      prompt, Image: image, VerifyVision: sp.verifyVision,
	})
	durMs := out.DurationMs
	if durMs <= 0 {
		durMs = time.Since(t0).Milliseconds()
	}

	trial.DurationMs, trial.TTFTMs = durMs, out.TTFTMs
	trial.GenTokS, trial.PromptTokS = out.GenTokS, out.PromptTokS
	trial.InputTokens, trial.OutputTokens, trial.CachedInputTokens = out.InputTokens, out.OutputTokens, out.CachedInputTokens
	trial.ContextWindow, trial.Steps, trial.TaskID = out.ContextWindow, out.Steps, out.TaskID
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
		// Observe the workspace after the executor stops. A late or partial
		// file cannot establish a timely submission. Never read or grade it.
		if sp.item != nil {
			info, err := os.Lstat(filepath.Join(workDir, "answer.json"))
			switch {
			case errors.Is(err, os.ErrNotExist):
				trial.VerifierNote = "timeout without result file"
				if out.StreamTimedOut {
					trial.VerifierNote = "timeout during model stream without result file"
				}
			case err == nil && info.Mode().IsRegular():
				trial.VerifierNote = "timeout with result file"
			case err == nil:
				trial.VerifierNote = artifactNote(errAnswerType)
			default:
				trial.VerifierNote = "timeout result unknown"
			}
		}
	} else if errors.Is(out.Err, ErrVision) {
		trial.Status = "error"
		trial.ErrorText = ErrVision.Error()
	} else if out.Err != nil {
		trial.Status = "error"
		trial.ErrorText = out.Err.Error()
		if strings.HasPrefix(sp.def.ID, "hle-") || strings.HasPrefix(sp.def.ID, "gpqa-") {
			trial.ErrorText = "Не удалось выполнить задание " + sp.def.Name
		}
	} else if sp.item != nil && sp.item.Free {
		r.judgeHLE(ctx, &trial, workDir, sp)
	} else {
		score, passed, note := sp.verify(workDir, out.Reply)
		if _, public := dataset(trial.BenchmarkID); public && sp.item != nil {
			trial.Response = submittedAnswer(workDir)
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
