package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func (s *Supervisor) ensureBenchmarks() (*benchmarks.Store, *benchmarks.Runner, error) {
	s.benchMu.Lock()
	defer s.benchMu.Unlock()
	if s.stopping.Load() {
		return nil, nil, errors.New("Котёл завершает работу")
	}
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
		runner.Close()
	}
	if store != nil {
		_ = store.Close()
	}
}

func (s *Supervisor) activeBenchmark() *benchmarks.ActiveRunProgress {
	s.benchMu.Lock()
	runner := s.benchRunner
	s.benchMu.Unlock()
	if runner == nil {
		return nil
	}
	return runner.Active()
}

// BenchmarksProgress never opens the store, enumerates providers or loads history.
func (s *Supervisor) BenchmarksProgress() (any, error) {
	return map[string]any{"active": s.activeBenchmark()}, nil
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
	active := runner.Active()
	for i := range runs {
		if runs[i].Status == "running" && (active == nil || runs[i].ID != active.RunID) {
			// Read the final status again if the runner finished during the list query.
			if last, ok, e := store.ReportPage(runs[i].ID, 0); e == nil && ok && last.Status != "running" {
				last.Trials = nil
				last.NextOffset = 0
				runs[i] = last
			} else {
				runs[i].Status = "interrupted"
			}
		}
	}
	participants := s.discoverBenchmarkParticipants()
	byID := indexBenchmarkParticipants(participants)
	for i := range profiles {
		for j, id := range profiles[i].Participants {
			if p, ok := byID[id]; ok {
				profiles[i].Participants[j] = p.ID
			}
		}
	}
	computers, sources := s.benchmarkSources()
	judgeID, judgeLabel, err := store.HLEJudge()
	if err != nil {
		return nil, err
	}
	return benchmarks.StateView{
		JudgeID: judgeID, JudgeLabel: judgeLabel,
		Computers:    computers,
		Sources:      sources,
		Categories:   benchmarks.Categories(),
		Catalog:      store.Catalog(),
		Participants: participants,
		Profiles:     profiles,
		Runs:         runs,
		Active:       active,
	}, nil
}

// Previously each external runner appeared once per local effort preset.
// Resolve exact legacy IDs for saved profiles without rewriting history.
// Runner.Start rejects two aliases of the same configuration.
func indexBenchmarkParticipants(parts []benchmarks.Participant) map[string]benchmarks.Participant {
	byID := make(map[string]benchmarks.Participant, len(parts))
	for _, p := range parts {
		for _, id := range p.LegacyIDs {
			byID[id] = p
		}
	}
	for _, p := range parts {
		byID[p.ID] = p
	}
	return byID
}

// BenchmarksSetJudge accepts only participants discovered on this client.
func (s *Supervisor) BenchmarksSetJudge(id string) (any, error) {
	store, _, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	var label string
	if id != "" {
		p, ok := indexBenchmarkParticipants(s.discoverBenchmarkParticipants())[id]
		if !ok || p.ID != id || !p.Available || !p.CanJudge() {
			return nil, errors.New("модель-судья недоступна")
		}
		label = p.Label
		if p.Computer != "" {
			label += " (" + p.Computer + ")"
		}
	}
	return true, store.SetHLEJudge(id, label)
}

// BenchmarksStart validates and launches a real benchmark run in the background.
func (s *Supervisor) BenchmarksStart(payload json.RawMessage) (any, error) {
	store, runner, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	var req benchmarks.StartRunRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, fmt.Errorf("invalid benchmark start request: %w", err)
	}
	if l, ok := s.currentLauncher().(TaskLauncher); !ok || !l.TasksEnabled() {
		return nil, errors.New("запуск агентов отключён")
	}
	if paused, e := s.store.Paused(); e != nil || paused {
		return nil, errors.New("запуск агентов приостановлен")
	}
	// Only explicit replays can address pre-split model/preset pairs.
	legacy := false
	for _, id := range req.ParticipantIDs {
		id = strings.TrimSpace(id)
		if strings.HasPrefix(id, "local:") || strings.HasPrefix(id, "netlocal:") {
			legacy = true
			break
		}
	}
	partByID := indexBenchmarkParticipants(s.benchmarkParticipants(legacy))
	if req.JudgeID == "" {
		// Coordinator starts use the same per-dataset setting as the desktop.
		for _, id := range req.BenchmarkIDs {
			if strings.HasPrefix(id, "hle-text~") || strings.HasPrefix(id, "hle-full~") {
				req.JudgeID, _, err = store.HLEJudge()
				if err != nil {
					return nil, err
				}
				break
			}
		}
	}
	if req.JudgeID != "" {
		judge, ok := partByID[req.JudgeID]
		if !ok || !judge.Available || !judge.CanJudge() {
			return nil, errors.New("модель-судья недоступна")
		}
		req.Judge = &judge
	}
	for _, pid := range req.ParticipantIDs {
		p, ok := partByID[strings.TrimSpace(pid)]
		if !ok {
			return nil, errors.New("состав участников изменился, проверьте выбор моделей")
		}
		if !p.Available {
			return nil, fmt.Errorf("%s — %s", p.Label, p.UnavailableReason)
		}
		p.Choice = nil
		req.Participants = append(req.Participants, p)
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
	store, runner, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	if active := runner.Active(); active != nil && active.RunID == id {
		return nil, errors.New("сначала остановите бенчмарк")
	}
	if err := store.DeleteRun(id); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": id}, nil
}

// BenchmarksRunReport returns metrics with the first page of trials.
func (s *Supervisor) BenchmarksRunReport(id string) (any, error) {
	return s.BenchmarksReportPage(id, 0)
}

func (s *Supervisor) BenchmarksReportPage(id string, offset int) (any, error) {
	store, runner, err := s.ensureBenchmarks()
	if err != nil {
		return nil, err
	}
	run, ok, err := store.ReportPage(id, offset)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("benchmark run %q not found", id)
	}
	if active := runner.Active(); run.Status == "running" && (active == nil || active.RunID != run.ID) {
		// Completion may have committed while reading the trials.
		if latest, found, e := store.ReportPage(run.ID, offset); e != nil {
			return nil, e
		} else if found {
			run = latest
		}
		if run.Status == "running" {
			run.Status = "interrupted"
		}
	}
	return run, nil
}

func (s *Supervisor) discoverBenchmarkParticipants() []benchmarks.Participant {
	return s.benchmarkParticipants(false)
}

func (s *Supervisor) benchmarkParticipants(legacy bool) []benchmarks.Participant {
	var out []benchmarks.Participant
	// Keep saved participant IDs stable when the owner renames the computer.
	selfID, _ := s.store.LocalComputer()
	selfName := "Этот компьютер"
	if name, err := s.store.ComputerName(); err == nil && strings.TrimSpace(name) != "" {
		selfName = strings.TrimSpace(name)
	}

	harnesses := s.harnesses(nil)
	// 1. Local models configured on this computer (with effort variants).
	agents, _ := s.store.ListLocalAgents()
	if eps, err := s.store.ListLocalEndpoints(); err == nil {
		resolve := s.engineResolver(nil)
		for _, ep := range eps {
			if ep.Mode == localagent.EndpointModeNetworkProxy || (ep.Mode == localagent.EndpointModeManaged && resolve(ep) == "") {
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
			reason := ""
			if ep.Mode == localagent.EndpointModeManaged && !ep.CanAutoLoad() && s.LocalModelRuntime(ep).State != "loaded" {
				reason = unloadedManagedModelMsg
			}
			pickerName := localPickerName(ep, agents, baseName)
			out = append(out, builtinComparisons(benchmarks.Participant{
				ID: "builtin:" + selfID + ":" + ep.ID, Computer: selfName, Provider: "local", Model: ep.ID, Engine: eng,
				Label: baseName, Sub: selfName + ", " + engineDisplayName(eng), Local: true, Available: reason == "", UnavailableReason: reason, ContextCap: ep.ContextWindow,
			}, ep, agents)...)
			if legacy {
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
						ID:        fmt.Sprintf("local:%s:%s:%s", selfID, ep.ID, effID),
						Choice:    &benchmarks.PickerChoice{Group: "local:" + ep.ID, Name: pickerName, Level: effName},
						Computer:  selfName,
						Provider:  "local",
						Model:     fmt.Sprintf("%s[effort=%s]", ep.ID, effID),
						Engine:    eng,
						Effort:    effName,
						Label:     fmt.Sprintf("%s %s (%s)", baseName, effName, engineDisplayName(eng)),
						Sub:       fmt.Sprintf("%s, %s", selfName, engineDisplayName(eng)),
						Local:     true,
						Available: reason == "", UnavailableReason: reason,
						ContextCap: ep.ContextWindow,
					})
				}
			}
			// External runners own their budgets and do not consume the
			// built-in effort presets. Expose one actual configuration each.
			for _, h := range harnesses {
				if h.ID == "kotel" || h.Version == "" {
					continue
				}
				entry := benchmarks.Participant{
					ID:       fmt.Sprintf("harness:%s:%s:%s", selfID, ep.ID, h.ID),
					Choice:   &benchmarks.PickerChoice{Group: "local:" + ep.ID, Name: pickerName, Runner: h.Name},
					Computer: selfName, Provider: "local", Model: ep.ID, Engine: eng,
					Label: fmt.Sprintf("%s (%s)", baseName, h.Name),
					Sub:   fmt.Sprintf("%s, %s, %s %s", selfName, engineDisplayName(eng), h.Name, h.Version),
					Local: true, Harness: h.ID, HarnessVersion: h.Version,
					Available: reason == "", UnavailableReason: reason, ContextCap: ep.ContextWindow,
				}
				for _, pr := range presets {
					if effID := strings.TrimSpace(pr.ID); effID != "" {
						entry.LegacyIDs = append(entry.LegacyIDs, fmt.Sprintf("local:%s:%s:%s:%s", selfID, ep.ID, effID, h.ID))
					}
				}
				out = append(out, entry)
			}
		}
	}

	// 2. Shared local models on paired network computers.
	if netModels, err := s.networkLocalModels("", false); err == nil {
		for _, nm := range netModels {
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
			reason := networkBenchmarkReason(nm)
			levels, _ := localagent.NormalizeReasoningLevels(nm.ReasoningLevels)
			ep := localagent.EndpointConfig{ID: localagent.FormatNetworkEndpointID(nm.Computer, nm.ID), Model: nm.Model, ReasoningLevels: levels, EffortPresets: localagent.DefaultEffortPresets()}
			out = append(out, builtinComparisons(benchmarks.Participant{
				ID: "shared-model:" + nm.Computer + ":" + nm.ID, Computer: compLabel, Provider: "local", Model: nm.ID, Engine: eng, Label: name,
				Sub: compLabel + ", " + engineDisplayName(eng), Local: true, RemotePeer: nm.Computer, RemoteModel: nm.Model, ContextCap: nm.ContextWindow, Available: reason == "", UnavailableReason: reason,
			}, ep, agents)...)
			if !legacy {
				continue
			}
			for _, eff := range []struct{ id, label string }{{"medium", "Medium"}, {"high", "High"}} {
				out = append(out, benchmarks.Participant{
					ID:         fmt.Sprintf("netlocal:%s:%s:%s", nm.Computer, nm.ID, eff.id),
					Choice:     &benchmarks.PickerChoice{Peer: nm.Computer, Group: "netlocal:" + nm.Computer + ":" + nm.ID, Name: name, Level: eff.label},
					Computer:   compLabel,
					Provider:   "local",
					Model:      fmt.Sprintf("%s[effort=%s]", nm.ID, eff.id),
					Engine:     eng,
					Effort:     eff.label,
					Label:      fmt.Sprintf("%s %s (%s)", name, eff.label, engineDisplayName(eng)),
					Sub:        fmt.Sprintf("%s, %s", compLabel, engineDisplayName(eng)),
					Local:      true,
					RemotePeer: nm.Computer, RemoteModel: nm.Model, ContextCap: nm.ContextWindow, Available: reason == "", UnavailableReason: reason,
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
			cli := resolveCLIPath(a.CLI)
			for i, m := range benchmarkModels(a.Provider, a.Models) {
				choice := cloudPickerChoice(a.Provider, m)
				if choice != nil {
					choice.Additional = i >= len(a.Models)
				}
				reason := ""
				if cli == "" {
					reason = "не найден исполняемый файл агента"
				} else if _, e := adapters.BenchmarkArgs(a.Provider, cli, m, "", 0); e != nil {
					reason = e.Error()
				}
				modelLabel := m
				if modelLabel == "" {
					modelLabel = "default"
				}
				out = append(out, benchmarks.Participant{
					ID:        fmt.Sprintf("cloud:%s:%s:%s", selfID, a.Provider, modelLabel),
					Choice:    choice,
					Computer:  selfName,
					Provider:  a.Provider,
					Model:     m,
					Label:     fmt.Sprintf("%s %s", adapters.ProviderTitle(a.Provider), modelLabel),
					Sub:       fmt.Sprintf("%s, Облако", selfName),
					Local:     false,
					Available: reason == "", UnavailableReason: reason,
				})
			}
		}
	}
	return out
}

func (s *Supervisor) executeBenchmarkTrial(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
	if in.Participant.Provider == "local" {
		return s.executeLocalBenchmarkTrial(ctx, in)
	}
	return s.executeCloudBenchmarkTrial(ctx, in)
}

func (s *Supervisor) executeLocalBenchmarkTrial(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
	epID, effort := localagent.ParseAgentEffortSelector(in.Participant.Model)
	var ep localagent.EndpointConfig
	if peer := in.Participant.RemotePeer; peer != "" {
		if !validProxyPath(peer) || !validProxyPath(epID) {
			return benchmarks.TrialOutput{Err: errors.New("некорректный адрес модели")}
		}
		base, token, e := s.EnsureModelProxyLoopback()
		if e != nil {
			return benchmarks.TrialOutput{Err: e}
		}
		ep = localagent.EndpointConfig{
			ID: localagent.FormatNetworkEndpointID(peer, epID), Mode: localagent.EndpointModeNetworkProxy,
			BaseURL: base + "/proxy/" + peer + "/" + epID, APIKey: token,
			Model: in.Participant.RemoteModel, Engine: in.Participant.Engine, ContextWindow: in.Participant.ContextCap,
		}
	} else {
		item, found, e := s.store.LocalEndpoint(epID)
		if e != nil {
			return benchmarks.TrialOutput{Err: e}
		}
		if !found || item.Mode == localagent.EndpointModeNetworkProxy {
			return benchmarks.TrialOutput{Err: errors.New("локальная модель не найдена")}
		}
		ep = item
	}
	if ep.Mode == localagent.EndpointModeManaged {
		// Model preparation has its own budget and does not consume trial time.
		url, release, err := s.acquireManagedModel(ctx, ep, benchmarks.TrialTimeLimit)
		if err != nil {
			return benchmarks.TrialOutput{Err: err}
		}
		defer release()
		ep.BaseURL = url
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

	if limits := in.Participant.Work; limits != nil {
		snap.IndependentReasoning = true
		snap.Agent.Effort = ""
		snap.Agent.ReasoningEffort = effort
		snap.Agent.MaxSteps = limits.MaxSteps
		snap.Agent.StepTimeoutS = limits.StepTimeoutS
		snap.Agent.Checks = limits.Checks
	}

	var (
		firstTTFT int64
		genTokS   float64
	)
	var image []byte
	if in.Image != "" {
		if !in.Participant.CanAttach() {
			return benchmarks.TrialOutput{Err: benchmarks.ErrVision}
		}
		if in.VerifyVision {
			probe, cancel := context.WithTimeout(ctx, 45*time.Second)
			ok := localagent.CheckVision(probe, localagent.NewOpenAIClient(ep), ep.Model)
			cancel()
			if !ok {
				return benchmarks.TrialOutput{Err: benchmarks.ErrVision}
			}
		}
		var e error
		image, e = os.ReadFile(filepath.Join(in.Workspace, in.Image))
		if e != nil {
			return benchmarks.TrialOutput{Err: e}
		}
	}
	trialCtx, cancel := context.WithTimeoutCause(ctx, benchmarks.TrialTimeLimit, benchmarks.ErrTrialTimeLimit)
	defer cancel()
	if in.Judge {
		client := localagent.NewOpenAIClient(ep)
		model, err := client.RuntimeModel(trialCtx, ep, ep.Model)
		if err != nil {
			return benchmarks.TrialOutput{Err: err}
		}
		result, err := client.StreamChat(trialCtx, localagent.ChatRequest{Model: model, ReasoningEffort: effort, Messages: []localagent.Message{{Role: "user", Content: in.Prompt}}}, localagent.StreamCallbacks{})
		if err == nil && len(result.ToolCalls) != 0 {
			err = errors.New("модель-судья запросила инструмент")
		}
		reply := localagent.ParseAssistantOutput(result.Text, "", nil, nil, false).Text
		return benchmarks.TrialOutput{Reply: reply, Err: err, InputTokens: result.Usage.PromptTokens, OutputTokens: result.Usage.CompletionTokens}
	}
	started := time.Now()
	res, err := localagent.Run(trialCtx, localagent.RunOptions{
		Workspace:      in.Workspace,
		HarnessRoot:    filepath.Join(s.root, "harnesses"),
		HarnessVersion: in.Participant.HarnessVersion,
		SessionID:      "bench-" + in.TrialID,
		InitialUser:    in.Prompt, BenchmarkImage: image,
		Snapshot:            snap,
		FullAccess:          true,
		Benchmark:           true,
		BenchmarkAnswerFile: true,
		Emit: func(ev localagent.Event) {
			if ev.Telemetry != nil {
				if ev.Telemetry.Calls == 1 {
					firstTTFT = ev.Telemetry.TTFTMs
				}
				genTokS = ev.Telemetry.AvgTokensPerSec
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
	out.GenTokS = genTokS
	if context.Cause(trialCtx) == benchmarks.ErrTrialTimeLimit {
		out.Err = benchmarks.ErrTrialTimeLimit
		out.StreamTimedOut = res.StreamTimedOut
	} else if err == nil && !res.Completed {
		out.Err = errors.New("модель не подтвердила завершение")
	}
	return out
}

func networkBenchmarkReason(nm NetworkLocalModel) string {
	switch {
	case !nm.Online:
		return "компьютер не в сети"
	case !localagent.AllowsMyNetwork(nm.ShareScope):
		switch nm.State {
		case "loaded":
			return "Модель загружена. Нет доступа через «Мою сеть»"
		case "unloaded":
			return "Модель выгружена. Нет доступа через «Мою сеть»"
		}
		return "Нет доступа через «Мою сеть»"
	case strings.TrimSpace(nm.Model) == "":
		return "Компьютер не передал имя модели"
	case !validProxyPath(nm.Computer) || !validProxyPath(nm.ID):
		return "некорректный адрес модели"
	case nm.Mode == localagent.EndpointModeManaged && nm.State != "loaded" && nm.AutoLoadBlocked:
		return "Загрузите модель на выбранном компьютере"
	default:
		return ""
	}
}

func validProxyPath(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/%?#\\")
}

func (s *Supervisor) executeCloudBenchmarkTrial(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
	fail := func(err error) benchmarks.TrialOutput { return benchmarks.TrialOutput{Err: err} }
	provider := in.Participant.Provider
	if gate := cliGates[provider]; gate != nil {
		if !gate.TryRLock() {
			return fail(errors.New("идёт обновление агента"))
		}
		defer gate.RUnlock()
	}
	agents, err := s.store.ComputerAgents()
	if err != nil {
		return fail(err)
	}
	var cli, environment string
	for _, a := range agents {
		if a.Provider == provider && !a.Paused {
			cli, environment = resolveCLIPath(a.CLI), a.Environment
			break
		}
	}
	if cli == "" {
		return fail(errors.New("агент отключён или не найден его исполняемый файл"))
	}
	window := 0
	if provider == "codex" {
		window = s.server.CodexWindow(ctx, in.Participant.Model)
	}
	args, err := adapters.BenchmarkArgs(provider, cli, in.Participant.Model, in.Prompt, window)
	if err != nil {
		return fail(err)
	}
	privateInput := provider == "codex" && (in.Judge || strings.HasPrefix(in.BenchmarkID, "hle-") || strings.HasPrefix(in.BenchmarkID, "gpqa-"))
	if privateInput {
		args = args[:len(args)-1]
		if in.Judge {
			for i, arg := range args {
				if arg == "workspace-write" {
					args[i] = "read-only"
				}
			}
			args = append(args, "-c", "features.shell_tool=false")
		}
		if in.Image != "" {
			args = append(args, "--image="+filepath.Join(in.Workspace, in.Image))
		}
		args = append(args, "-")
	}
	cmd := exec.Command(args[0], args[1:]...)
	if privateInput {
		cmd.Stdin = strings.NewReader(in.Prompt)
	}
	cmd.Dir = in.Workspace
	cmd.Env = append(ProfileEnvironment(os.Environ(), provider, environment), adapters.WorkerRunVariable+"=bench-"+in.TrialID)
	if provider == "cursor" {
		cmd.Env = append(cmd.Env, adapters.CursorProgramEnv(cli)...)
	}
	cmd.WaitDelay = taskOutputGrace
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	var result adapters.TaskEventResult
	scanned := make(chan error, 1)
	go func() {
		defer reader.Close()
		sc := bufio.NewScanner(reader)
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		for sc.Scan() {
			adapters.ParseTaskEvent(provider, sc.Bytes(), &result)
		}
		scanned <- sc.Err()
	}()
	trialCtx, cancel := context.WithTimeoutCause(ctx, benchmarks.TrialTimeLimit, benchmarks.ErrTrialTimeLimit)
	defer cancel()
	started := time.Now()
	err = platform.RunChildGroup(trialCtx, cmd)
	cause := context.Cause(trialCtx)
	writer.Close()
	scanErr := <-scanned
	out := benchmarks.TrialOutput{Reply: result.ReplyText, DurationMs: time.Since(started).Milliseconds(), ContextWindow: int(result.ContextCapacity)}
	if u := result.Usage; u != nil {
		out.InputTokens, out.CachedInputTokens, out.OutputTokens, out.ReportedCostUSD = u.Input, u.Cached, u.Output, u.Cost
	}
	switch {
	case cause != nil:
		out.Err = cause
	case scanErr != nil:
		out.Err = errors.New("не удалось прочитать поток событий агента")
	case err != nil:
		out.Err = fmt.Errorf("%s не завершил задание (%w)", adapters.ProviderTitle(provider), err)
	case !result.Completed || result.Conflicting || result.Failure != "":
		out.Err = errors.New("агент не подтвердил завершение задания")
	}
	return out
}

// Engine IDs remain stable for archived profiles and peers on older builds.
func engineDisplayName(id string) string {
	if id == localagent.EngineQwen4Fast {
		return "NInfer"
	}
	return id
}
