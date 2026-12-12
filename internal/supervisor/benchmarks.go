package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func (s *Supervisor) ensureBenchmarks() (*benchmarks.Store, *benchmarks.Runner, error) {
	s.benchMu.Lock()
	defer s.benchMu.Unlock()
	if s.benchStore != nil && s.benchRunner != nil {
		return s.benchStore, s.benchRunner, nil
	}
	store, err := benchmarks.OpenStore(s.root)
	if err != nil {
		return nil, nil, err
	}
	workRoot := filepath.Join(s.root, "benchmarks-work")
	runner := benchmarks.NewRunner(store, workRoot, s.executeBenchmarkTrial)
	s.benchStore = store
	s.benchRunner = runner
	return store, runner, nil
}

func (s *Supervisor) closeBenchmarks() {
	s.benchMu.Lock()
	runner := s.benchRunner
	store := s.benchStore
	s.benchRunner = nil
	s.benchStore = nil
	s.benchMu.Unlock()
	if runner != nil {
		runner.Cancel()
	}
	if store != nil {
		_ = store.Close()
	}
}

// BenchmarksState returns the benchmark catalog, live discovered participants,
// saved profiles, past runs, and any currently running benchmark progress.
func (s *Supervisor) BenchmarksState() (any, error) {
	store, runner, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	profiles, err := store.ListProfiles()
	if err != nil {
		return nil, err
	}
	runs, err := store.ListRuns(50, false)
	if err != nil {
		return nil, err
	}
	return benchmarks.StateView{
		Categories:   benchmarks.Categories(),
		Catalog:      benchmarks.Catalog(),
		Participants: s.discoverBenchmarkParticipants(),
		Profiles:     profiles,
		Runs:         runs,
		Active:       runner.Active(),
	}, nil
}

// BenchmarksStart validates and launches a real benchmark run in the background.
func (s *Supervisor) BenchmarksStart(payload json.RawMessage) (any, error) {
	_, runner, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	var req benchmarks.StartRunRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid benchmark start request: %w", err)
	}
	allParts := s.discoverBenchmarkParticipants()
	partByID := make(map[string]benchmarks.Participant, len(allParts))
	for _, p := range allParts {
		partByID[p.ID] = p
	}
	for _, pid := range req.ParticipantIDs {
		if p, ok := partByID[strings.TrimSpace(pid)]; ok {
			req.Participants = append(req.Participants, p)
		}
	}
	if len(req.Participants) == 0 {
		return nil, errors.New("выберите хотя бы одну доступную модель или агента")
	}
	req.KotelVersion = buildinfo.Version
	run, err := runner.Start(req)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"run":    run,
		"active": runner.Active(),
	}, nil
}

// BenchmarksCancel cancels the currently running benchmark run, if any.
func (s *Supervisor) BenchmarksCancel() (any, error) {
	_, runner, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	return map[string]any{"cancelled": runner.Cancel()}, nil
}

// BenchmarksSaveProfile creates or updates a reusable benchmark profile.
func (s *Supervisor) BenchmarksSaveProfile(payload json.RawMessage) (any, error) {
	store, _, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	var p benchmarks.Profile
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, fmt.Errorf("invalid profile: %w", err)
	}
	saved, err := store.SaveProfile(p)
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// BenchmarksDeleteProfile deletes a saved profile by ID.
func (s *Supervisor) BenchmarksDeleteProfile(id string) (any, error) {
	store, _, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	if err := store.DeleteProfile(id); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": id}, nil
}

// BenchmarksDeleteRun deletes a past benchmark run and its trials.
func (s *Supervisor) BenchmarksDeleteRun(id string) (any, error) {
	store, _, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	if err := store.DeleteRun(id); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": id}, nil
}

// BenchmarksRunReport returns full details (including trials) for one run.
func (s *Supervisor) BenchmarksRunReport(id string) (any, error) {
	store, _, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	run, ok, err := store.GetRun(id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("benchmark run %q not found", id)
	}
	return run, nil
}

func (s *Supervisor) discoverBenchmarkParticipants() []benchmarks.Participant {
	var out []benchmarks.Participant
	// Keep saved participant IDs stable when the owner renames the computer.
	selfID, _ := s.store.LocalComputer()
	selfName := "Этот компьютер"
	if name, err := s.store.ComputerName(); err == nil && strings.TrimSpace(name) != "" {
		selfName = strings.TrimSpace(name)
	}

	harnesses := s.harnesses(nil)
	// 1. Local models configured on this computer (with effort variants).
	if eps, err := s.store.ListLocalEndpoints(); err == nil {
		for _, ep := range eps {
			if ep.Mode == localagent.EndpointModeNetworkProxy {
				continue
			}
			eng := ep.Engine
			if eng == "" {
				eng = "openai"
			}
			presets := ep.EffortPresets
			if len(presets) == 0 {
				presets = localagent.DefaultEffortPresets()
			}
			baseName := strings.TrimSpace(ep.Name)
			if baseName == "" {
				baseName = strings.TrimSpace(ep.Model)
			}
			if baseName == "" {
				baseName = ep.ID
			}
			for _, pr := range presets {
				effID := strings.TrimSpace(pr.ID)
				if effID == "" {
					continue
				}
				effName := strings.TrimSpace(pr.Name)
				if effName == "" {
					effName = effID
				}
				out = append(out, benchmarks.Participant{
					ID:         fmt.Sprintf("local:%s:%s:%s", selfID, ep.ID, effID),
					Computer:   selfName,
					Provider:   "local",
					Model:      fmt.Sprintf("%s[effort=%s]", ep.ID, effID),
					Engine:     eng,
					Effort:     effName,
					Label:      fmt.Sprintf("%s %s (%s)", baseName, effName, eng),
					Sub:        fmt.Sprintf("%s, %s", selfName, eng),
					Local:      true,
					Available:  true,
					ContextCap: ep.ContextWindow,
				})
				base := out[len(out)-1]
				for _, h := range harnesses {
					if h.ID == "kotel" || h.Version == "" {
						continue
					}
					entry := base
					entry.ID += ":" + h.ID
					entry.Harness, entry.HarnessVersion = h.ID, h.Version
					entry.Label += " · " + h.Name
					entry.Sub += " · " + h.Name + " " + h.Version
					out = append(out, entry)
				}
			}
		}
	}

	// 2. Shared local models on paired network computers.
	if netModels, err := s.ListNetworkLocalModels(""); err == nil {
		for _, nm := range netModels {
			if nm.IsSelf {
				continue
			}
			eng := nm.Engine
			if eng == "" {
				eng = "local"
			}
			name := strings.TrimSpace(nm.Name)
			if name == "" {
				name = nm.ID
			}
			compLabel := strings.TrimSpace(nm.ComputerName)
			if compLabel == "" {
				compLabel = nm.Computer
			}
			for _, eff := range []struct{ id, label string }{{"medium", "Medium"}, {"high", "High"}} {
				out = append(out, benchmarks.Participant{
					ID:        fmt.Sprintf("netlocal:%s:%s:%s", nm.Computer, nm.ID, eff.id),
					Computer:  compLabel,
					Provider:  "local",
					Model:     fmt.Sprintf("%s[effort=%s]", nm.ID, eff.id),
					Engine:    eng,
					Effort:    eff.label,
					Label:     fmt.Sprintf("%s %s (%s)", name, eff.label, eng),
					Sub:       fmt.Sprintf("%s, %s", compLabel, eng),
					Local:     true,
					Available: nm.Online,
				})
			}
		}
	}

	// 3. Enabled cloud agents on this computer.
	if agents, err := s.store.ComputerAgents(); err == nil {
		for _, a := range agents {
			if a.Paused || a.Provider == "local" {
				continue
			}
			models := a.Models
			if len(models) == 0 {
				models = []string{""}
			}
			// Include up to 2 top models per cloud provider to keep picker compact.
			if len(models) > 2 {
				models = models[:2]
			}
			for _, m := range models {
				modelLabel := m
				if modelLabel == "" {
					modelLabel = "default"
				}
				out = append(out, benchmarks.Participant{
					ID:         fmt.Sprintf("cloud:%s:%s:%s", selfID, a.Provider, modelLabel),
					Computer:   selfName,
					Provider:   a.Provider,
					Model:      m,
					Label:      fmt.Sprintf("%s %s", providerTitle(a.Provider), modelLabel),
					Sub:        fmt.Sprintf("%s, Облако", selfName),
					Local:      false,
					Available:  true,
					ContextCap: 200000,
				})
			}
		}
	}
	return out
}

func (s *Supervisor) executeBenchmarkTrial(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
	trialCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()

	if in.Participant.Provider == "local" {
		return s.executeLocalBenchmarkTrial(trialCtx, in)
	}
	return s.executeCloudBenchmarkTrial(trialCtx, in)
}

func (s *Supervisor) executeLocalBenchmarkTrial(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
	epID, effort := localagent.ParseAgentEffortSelector(in.Participant.Model)
	eps, err := s.store.ListLocalEndpoints()
	if err != nil {
		return benchmarks.TrialOutput{Err: err}
	}
	var ep localagent.EndpointConfig
	found := false
	for _, item := range eps {
		if item.ID == epID {
			ep = item
			found = true
			break
		}
	}
	if !found {
		return benchmarks.TrialOutput{Err: fmt.Errorf("локальная модель %q не найдена на этом компьютере", epID)}
	}
	if ep.Mode == localagent.EndpointModeManaged {
		rt := s.LocalModelRuntime(ep)
		if rt.State != "loaded" || strings.TrimSpace(rt.BaseURL) == "" {
			if ep.AutoLoadBlocked {
				return benchmarks.TrialOutput{Err: errors.New("модель выгружена — включите её в Настройках → Модели")}
			}
			if _, lErr := s.LoadLocalModel(ctx, ep.ID); lErr != nil {
				return benchmarks.TrialOutput{Err: lErr}
			}
			if rtAfter := s.LocalModelRuntime(ep); rtAfter.BaseURL != "" {
				ep.BaseURL = rtAfter.BaseURL
			}
		} else {
			ep.BaseURL = rt.BaseURL
		}
	}

	snap := localagent.TaskSnapshot{
		Endpoint: ep,
		Agent: localagent.AgentConfig{
			Harness:    in.Participant.Harness,
			ID:         ep.ID,
			Name:       ep.Name,
			EndpointID: ep.ID,
			Model:      ep.Model,
			Effort:     effort,
		},
	}

	var (
		firstTTFT int64
		genTokSum float64
		genTokCnt int
	)
	started := time.Now()
	res, err := localagent.Run(ctx, localagent.RunOptions{
		Workspace:      in.Workspace,
		HarnessRoot:    filepath.Join(s.root, "harnesses"),
		HarnessVersion: in.Participant.HarnessVersion,
		SessionID:      "bench-" + in.TrialID,
		InitialUser:    in.Prompt,
		Snapshot:       snap,
		FullAccess:     true,
		Emit: func(ev localagent.Event) {
			if ev.Telemetry != nil {
				for _, st := range ev.Telemetry.Steps {
					if firstTTFT == 0 && st.TTFTMs > 0 {
						firstTTFT = st.TTFTMs
					}
					if st.TokensPerSec > 0 {
						genTokSum += st.TokensPerSec
						genTokCnt++
					}
				}
			}
		},
	})
	durMs := time.Since(started).Milliseconds()
	out := benchmarks.TrialOutput{
		Reply:             res.FinalText,
		DurationMs:        durMs,
		TTFTMs:            firstTTFT,
		InputTokens:       res.Usage.PromptTokens,
		OutputTokens:      res.Usage.CompletionTokens,
		CachedInputTokens: res.Usage.CachedTokens,
		ContextWindow:     ep.ContextWindow,
		Steps:             res.Steps,
		Err:               err,
	}
	if genTokCnt > 0 {
		out.GenTokS = genTokSum / float64(genTokCnt)
	}
	if out.InputTokens > 0 && firstTTFT > 0 {
		out.PromptTokS = float64(out.InputTokens) / (float64(firstTTFT) / 1000.0)
	}
	return out
}

func (s *Supervisor) executeCloudBenchmarkTrial(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
	provider := in.Participant.Provider
	if provider == "grok" {
		provider = "cursor"
	}
	if gate := cliGates[provider]; gate != nil {
		gate.RLock()
		defer gate.RUnlock()
	}
	started := time.Now()
	var cmd *exec.Cmd
	switch in.Participant.Provider {
	case "claude":
		args := []string{"-p", in.Prompt, "--output-format", "stream-json", "--verbose", "--permission-mode", "bypassPermissions"}
		if strings.TrimSpace(in.Participant.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(in.Participant.Model))
		}
		cmd = exec.CommandContext(ctx, "claude", args...)
	case "codex":
		args := []string{"exec", "--json", "--full-auto", "-C", in.Workspace}
		if strings.TrimSpace(in.Participant.Model) != "" {
			args = append(args, "-m", strings.TrimSpace(in.Participant.Model))
		}
		args = append(args, in.Prompt)
		cmd = exec.CommandContext(ctx, "codex", args...)
	case "grok":
		args := []string{"-p", in.Prompt}
		if strings.TrimSpace(in.Participant.Model) != "" {
			args = append(args, "--model", strings.TrimSpace(in.Participant.Model))
		}
		cmd = exec.CommandContext(ctx, "grok", args...)
	default:
		return benchmarks.TrialOutput{Err: fmt.Errorf("provider %q benchmark runner is not supported yet", in.Participant.Provider)}
	}
	cmd.Dir = in.Workspace
	platform.HideConsole(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return benchmarks.TrialOutput{Err: err}
	}
	if err := cmd.Start(); err != nil {
		return benchmarks.TrialOutput{Err: err}
	}

	var (
		replyParts []string
		ttftMs     int64
		inTok      int64
		outTok     int64
		cachedTok  int64
		costUSD    float64
		steps      int
	)
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if ttftMs == 0 {
			ttftMs = time.Since(started).Milliseconds()
		}
		var ev map[string]any
		if json.Unmarshal([]byte(line), &ev) == nil {
			steps++
			if r, ok := ev["result"].(string); ok && r != "" {
				replyParts = append(replyParts, r)
			}
			if u, ok := ev["usage"].(map[string]any); ok {
				if v, ok := u["input_tokens"].(float64); ok {
					inTok = int64(v)
				}
				if v, ok := u["output_tokens"].(float64); ok {
					outTok = int64(v)
				}
				if v, ok := u["cached_input_tokens"].(float64); ok {
					cachedTok = int64(v)
				}
				if v, ok := u["cache_read_input_tokens"].(float64); ok && v > 0 {
					cachedTok = int64(v)
				}
			}
			if c, ok := ev["total_cost_usd"].(float64); ok && c > 0 {
				costUSD = c
			}
		} else {
			replyParts = append(replyParts, line)
		}
	}
	waitErr := cmd.Wait()
	return benchmarks.TrialOutput{
		Reply:             strings.Join(replyParts, "\n"),
		DurationMs:        time.Since(started).Milliseconds(),
		TTFTMs:            ttftMs,
		InputTokens:       inTok,
		OutputTokens:      outTok,
		CachedInputTokens: cachedTok,
		Steps:             steps,
		ReportedCostUSD:   costUSD,
		Err:               waitErr,
	}
}

func splitNonEmptyLines(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func providerTitle(p string) string {
	switch p {
	case "claude":
		return "Claude"
	case "codex":
		return "Codex"
	case "grok":
		return "Grok"
	case "antigravity":
		return "Antigravity"
	case "cursor":
		return "Cursor"
	default:
		return p
	}
}
