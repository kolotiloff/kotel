package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// LocalEndpointView is the UI-safe projection of a saved model endpoint.
// It never sends the raw API key back to the browser.
type LocalEndpointView struct {
	ID                 string                    `json:"id"`
	Name               string                    `json:"name"`
	Mode               string                    `json:"mode"`
	BaseURL            string                    `json:"base_url"`
	HasAPIKey          bool                      `json:"has_api_key,omitempty"`
	Model              string                    `json:"model"`
	ModelPath          string                    `json:"model_path,omitempty"`
	Engine             string                    `json:"engine"`
	EngineMissing      bool                      `json:"engine_missing,omitempty"`
	EnginePath         string                    `json:"engine_path,omitempty"`
	AllowTextToolCalls bool                      `json:"allow_text_tool_calls,omitempty"`
	ContextWindow      int                       `json:"context_window,omitempty"`
	EffectiveContext   int                       `json:"effective_context_window,omitempty"`
	MemoryMode         string                    `json:"memory_mode,omitempty"`
	ExtraArgs          string                    `json:"extra_args,omitempty"`
	ReasoningLevels    string                    `json:"reasoning_levels,omitempty"`
	EffortPresets      []localagent.EffortPreset `json:"effort_presets,omitempty"`
	SharedWithNetwork  bool                      `json:"shared_with_network,omitempty"`
	ShareScope         string                    `json:"share_scope,omitempty"`
	LoadPolicy         string                    `json:"load_policy,omitempty"`
	IdleMinutes        int                       `json:"idle_minutes,omitempty"`
	AutoLoadBlocked    bool                      `json:"auto_load_blocked,omitempty"`
	Computer           string                    `json:"computer,omitempty"`
	RuntimeState       string                    `json:"runtime_state,omitempty"`
	RuntimeError       string                    `json:"runtime_error,omitempty"`
}

// LocalAgentsStateView returns all saved model endpoints, engines, and named local agents.
type LocalAgentsStateView struct {
	Harnesses     []componentVersion       `json:"harnesses"`
	Engines       []LocalEngineInfo        `json:"engines"`
	Endpoints     []LocalEndpointView      `json:"endpoints"`
	NetworkModels []NetworkLocalModel      `json:"network_models,omitempty"`
	SavedBindings []LocalEndpointView      `json:"saved_bindings,omitempty"`
	Agents        []localagent.AgentConfig `json:"agents"`
}

func (s *Supervisor) endpointToView(ep localagent.EndpointConfig) LocalEndpointView {
	mode := ep.Mode
	if mode == "" {
		if ep.ModelPath != "" {
			mode = localagent.EndpointModeManaged
		} else {
			mode = localagent.EndpointModeRemote
		}
	}
	view := LocalEndpointView{
		ID:                 ep.ID,
		Name:               ep.Name,
		Mode:               mode,
		BaseURL:            ep.BaseURL,
		HasAPIKey:          strings.TrimSpace(ep.APIKey) != "",
		Model:              ep.Model,
		ModelPath:          ep.ModelPath,
		Engine:             ep.Engine,
		EnginePath:         ep.EnginePath,
		AllowTextToolCalls: ep.AllowTextToolCalls,
		ContextWindow:      ep.ContextWindow,
		EffectiveContext:   modelContextWindow(ep),
		MemoryMode:         ep.MemoryMode,
		ExtraArgs:          ep.ExtraArgs,
		ReasoningLevels:    ep.ReasoningLevels,
		EffortPresets:      ep.EffortPresets,
		SharedWithNetwork:  ep.SharedWithNetwork,
		ShareScope:         localagent.NormalizeShareScope(ep.ShareScope, ep.SharedWithNetwork),
		AutoLoadBlocked:    ep.AutoLoadBlocked,
		Computer:           ep.Computer,
	}
	if mode == localagent.EndpointModeManaged {
		view.LoadPolicy = ep.LoadPolicy
		view.IdleMinutes = ep.IdleMinutes
		rt := s.LocalModelRuntime(ep)
		view.RuntimeState = rt.State
		view.RuntimeError = rt.Error
		if rt.BaseURL != "" {
			view.BaseURL = rt.BaseURL
		}
	}
	return view
}

// LocalAgentsState returns the discovered engines, saved local endpoints and named local agents.
func (s *Supervisor) LocalAgentsState() (any, error) {
	eps, err := s.store.ListLocalEndpoints()
	if err != nil {
		return nil, err
	}
	agents, err := s.store.ListLocalAgents()
	if err != nil {
		return nil, err
	}
	out := LocalAgentsStateView{
		Harnesses: s.harnesses(nil),
		Engines:   s.DiscoverLocalEngines(),
		Endpoints: make([]LocalEndpointView, 0, len(eps)),
		Agents:    make([]localagent.AgentConfig, 0, len(agents)),
	}
	resolve := s.engineResolver(out.Engines)
	for _, ep := range eps {
		if ep.Mode == localagent.EndpointModeNetworkProxy {
			// Keep existing assignments readable when the peer stops advertising.
			// A saved binding must never appear as another selectable endpoint.
			out.SavedBindings = append(out.SavedBindings, LocalEndpointView{ID: ep.ID, Name: ep.Name, ReasoningLevels: ep.ReasoningLevels})
			continue
		}
		view := s.endpointToView(ep)
		view.EngineMissing = view.Mode == localagent.EndpointModeManaged && resolve(ep) == ""
		out.Endpoints = append(out.Endpoints, view)
	}
	if netModels, nErr := s.networkLocalModels("", false); nErr == nil {
		out.NetworkModels = netModels
	}
	out.Agents = append(out.Agents, agents...)
	return out, nil
}

// SaveLocalEndpoint validates and persists one model server endpoint.
// An empty key preserves the existing credential only for the same address.
// Never send a saved credential to a replacement server.
func (s *Supervisor) SaveLocalEndpoint(payload json.RawMessage) (any, error) {
	var in struct {
		localagent.EndpointConfig
		ClearAPIKey bool `json:"clear_api_key,omitempty"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, errors.New("некорректные настройки подключения")
	}
	ep := in.EndpointConfig
	if ep.ID != "" {
		prev, ok, err := s.store.LocalEndpoint(ep.ID)
		if err != nil {
			return nil, err
		}
		if ok && (ep.Mode == "" || ep.Mode == prev.Mode) {
			// The window edits a projection. Keep omitted configuration,
			// but let explicit zero and false values clear an option.
			ep = prev
			if in.EffortPresets != nil {
				ep.EffortPresets = nil
			}
			if in.Engine != "" && in.Engine != prev.Engine {
				ep.EnginePath = ""
			}
			if err := json.Unmarshal(payload, &ep); err != nil {
				return nil, err
			}
			if ep.Mode == localagent.EndpointModeManaged {
				ep.BaseURL = prev.BaseURL
			}
			ep.APIKey = in.APIKey
			if strings.TrimSpace(in.APIKey) == "" && !in.ClearAPIKey && sameEndpointAddress(ep.BaseURL, prev.BaseURL) {
				ep.APIKey = prev.APIKey
			}
		}
	}
	if err := s.store.SaveLocalEndpoint(ep); err != nil {
		return nil, err
	}
	s.localRT.mu.Lock()
	if proc := s.localRT.procs[ep.ID]; proc != nil && proc.idleTimeout != ep.IdleTimeout() {
		proc.idleTimeout = ep.IdleTimeout()
		proc.idleSince = time.Now()
	}
	s.localRT.mu.Unlock()
	s.notifyEndpointChange()
	return s.LocalAgentsState()
}

func (s *Supervisor) notifyEndpointChange() {
	s.notifyLocalSettings()
	s.wakeModelProxy()
}

// Invalidate model details in other open windows even when runtime state
// stays the same. Keep harnesses and endpoint settings out of the watch query.
func (s *Supervisor) notifyLocalSettings() {
	s.localSettingsVersion.Add(1)
	s.notifyWindowChanges()
	if s.server != nil {
		s.server.NotifyPresence()
	}
}

// OrderLocalModels accepts a permutation of one inventory. Reject stale
// views instead of losing rows or applying a drag to a different source.
func (s *Supervisor) OrderLocalModels(payload json.RawMessage) (any, error) {
	var in struct {
		Computer string   `json:"computer"`
		IDs      []string `json:"ids"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	available := map[string]bool{}
	if in.Computer == "" {
		endpoints, err := s.store.ListLocalEndpoints()
		if err != nil {
			return nil, err
		}
		for _, ep := range endpoints {
			if ep.Mode != localagent.EndpointModeNetworkProxy {
				available[ep.ID] = true
			}
		}
	} else {
		models, err := s.networkLocalModels(in.Computer, false)
		if err != nil {
			return nil, err
		}
		for _, ep := range models {
			if ep.Computer == in.Computer {
				available[ep.ID] = true
			}
		}
	}
	stale := errors.New("Список моделей изменился. Обновите список и повторите.")
	if len(in.IDs) < 2 || len(available) != len(in.IDs) {
		return nil, stale
	}
	for _, id := range in.IDs {
		if !available[id] {
			return nil, stale
		}
		delete(available, id)
	}
	if err := s.store.SaveModelOrder(in.Computer, in.IDs); err != nil {
		return nil, err
	}
	s.notifyLocalSettings()
	return s.LocalAgentsState()
}

// DeleteLocalEndpoint removes a saved model endpoint by ID.
func (s *Supervisor) DeleteLocalEndpoint(id string) (any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("не указан идентификатор подключения")
	}
	s.localRT.mu.Lock()
	proc := s.localRT.procs[id]
	if proc != nil {
		proc.state = "unloading"
	}
	s.localRT.mu.Unlock()
	if proc != nil {
		_ = stopManagedProc(proc)
	}
	if err := s.store.DeleteLocalEndpoint(id); err != nil {
		return nil, err
	}
	s.notifyEndpointChange()
	return s.LocalAgentsState()
}

func sameEndpointAddress(a, b string) bool {
	return strings.TrimRight(strings.TrimSpace(a), "/") == strings.TrimRight(strings.TrimSpace(b), "/")
}

func (s *Supervisor) resolveEndpointForCheck(ep localagent.EndpointConfig) (localagent.EndpointConfig, func(), string) {
	if ep.ID != "" {
		if prev, ok, err := s.store.LocalEndpoint(ep.ID); err == nil && ok {
			if strings.TrimSpace(ep.APIKey) == "" && (ep.BaseURL == "" || sameEndpointAddress(ep.BaseURL, prev.BaseURL)) && (ep.Mode == "" || ep.Mode == prev.Mode) {
				ep.APIKey = prev.APIKey
			}
			if strings.TrimSpace(ep.Engine) == "" {
				ep.Engine = prev.Engine
			}
			if strings.TrimSpace(ep.Mode) == "" {
				ep.Mode = prev.Mode
			}
			if strings.TrimSpace(ep.BaseURL) == "" {
				ep.BaseURL = prev.BaseURL
			}
			if strings.TrimSpace(ep.Model) == "" {
				ep.Model = prev.Model
			}
		}
	}
	if ep.Mode == localagent.EndpointModeManaged && ep.ID != "" {
		url, release := s.pinLoadedModel(ep.ID)
		if release == nil {
			return ep, nil, "Модель не загружена в память — сначала включите её тумблером."
		}
		ep.BaseURL = url
		return ep, release, ""
	}
	return ep, nil, ""
}

func friendlyLocalConnectError(msg string) string {
	low := strings.ToLower(msg)
	if strings.Contains(low, "actively refused it") || strings.Contains(low, "connection refused") {
		return "Не удалось подключиться к серверу модели — проверьте, что модель загружена и сервер запущен."
	}
	return msg
}

// ProbeLocalEndpoint tests connectivity, lists models, and runs a real
// tool-call round-trip against the supplied or saved endpoint.
func (s *Supervisor) ProbeLocalEndpoint(ctx context.Context, payload json.RawMessage) (any, error) {
	var ep localagent.EndpointConfig
	if err := json.Unmarshal(payload, &ep); err != nil {
		return nil, errors.New("некорректные параметры проверки")
	}
	ep, release, notReady := s.resolveEndpointForCheck(ep)
	if notReady != "" {
		return localagent.ProbeResult{OK: false, Error: notReady}, nil
	}
	if release != nil {
		defer release()
	}
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res := localagent.ProbeEndpoint(probeCtx, ep)
	if !res.OK && res.Error != "" {
		res.Error = friendlyLocalConnectError(res.Error)
	}
	return res, nil
}

// BenchmarkLocalEndpoint runs a real speed and tool-use benchmark against the
// supplied or saved endpoint on this computer.
func (s *Supervisor) BenchmarkLocalEndpoint(ctx context.Context, payload json.RawMessage) (any, error) {
	var ep localagent.EndpointConfig
	if err := json.Unmarshal(payload, &ep); err != nil {
		return nil, errors.New("некорректные параметры замера")
	}
	ep, release, notReady := s.resolveEndpointForCheck(ep)
	if notReady != "" {
		return localagent.BenchmarkResult{OK: false, Error: notReady}, nil
	}
	if release != nil {
		defer release()
	}
	benchCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	res := localagent.BenchmarkEndpoint(benchCtx, ep, nil)
	if !res.OK && res.Error != "" {
		res.Error = friendlyLocalConnectError(res.Error)
	}
	return res, nil
}

// SaveLocalAgent validates and persists a named local agent and syncs the
// local provider entry in computer_agents so tasks can target it.
func (s *Supervisor) SaveLocalAgent(payload json.RawMessage) (any, error) {
	var ag localagent.AgentConfig
	if err := json.Unmarshal(payload, &ag); err != nil {
		return nil, errors.New("некорректные настройки локального агента")
	}
	if ag.ID != "" {
		prev, ok, err := s.store.LocalAgent(ag.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			// A model override belongs to its original endpoint. Keep agent
			// limits and access restrictions when the form omits them.
			if ag.EndpointID != "" && ag.EndpointID != prev.EndpointID {
				prev.Model = ""
				prev.ReasoningEffort = ""
			}
			if err := json.Unmarshal(payload, &prev); err != nil {
				return nil, err
			}
			ag = prev
		}
	}
	if !ag.Disabled && ag.Harness != "" && ag.Harness != "kotel" {
		if ag.ReadOnly {
			return nil, errors.New("для режима только чтения выберите Kotel Harness")
		}
		if _, path := localagent.ResolveHarness(filepath.Join(s.root, "harnesses"), ag.Harness, ""); path == "" {
			return nil, errors.New("сначала установите выбранный harness")
		}
	}
	if peer, remoteEPID, ok := localagent.ParseNetworkEndpointID(ag.EndpointID); ok {
		ref := localagent.EndpointConfig{
			ID:       ag.EndpointID,
			Name:     ag.Name,
			Mode:     localagent.EndpointModeNetworkProxy,
			Computer: peer,
			Model:    ag.Model,
			Engine:   localagent.EngineCustom,
		}
		// A toggle or rename while the peer is offline must not discard
		// its last known model, engine or supported reasoning levels.
		if previous, exists, err := s.store.LocalEndpoint(ag.EndpointID); err != nil {
			return nil, err
		} else if exists && previous.Mode == localagent.EndpointModeNetworkProxy {
			ref = previous
		}
		if netModels, nErr := s.ListNetworkLocalModels(peer); nErr == nil {
			for _, nm := range netModels {
				if nm.ID == remoteEPID && nm.Computer == peer && nm.Online {
					ref.ReasoningLevels = nm.ReasoningLevels
					ref.Name = nm.Name + " (" + nm.ComputerName + ")"
					if nm.Model != "" {
						ref.Model = nm.Model
					}
					if nm.Engine != "" {
						ref.Engine = nm.Engine
					}
					break
				}
			}
		}
		if err := s.store.SaveLocalEndpoint(ref); err != nil {
			return nil, err
		}
	}
	if err := s.store.SaveLocalAgent(ag); err != nil {
		return nil, err
	}
	cli, _ := workerProgram()
	if err := s.store.SyncLocalProvider(cli); err != nil {
		return nil, err
	}
	s.notifyLocalSettings()
	return s.LocalAgentsState()
}

// DeleteLocalAgent deletes a named local agent and updates computer_agents.
func (s *Supervisor) DeleteLocalAgent(id string) (any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("не указан идентификатор агента")
	}
	if err := s.store.DeleteLocalAgent(id); err != nil {
		return nil, err
	}
	cli, _ := workerProgram()
	if err := s.store.SyncLocalProvider(cli); err != nil {
		return nil, err
	}
	s.notifyLocalSettings()
	return s.LocalAgentsState()
}

// Older presence readers only accept these three optional defaults.
// The full selection list travels with the provider.
func advertisedEffort(a localagent.AgentConfig) string {
	if a.Harness == "" {
		switch a.ReasoningEffort {
		case "low", "medium", "high":
			return a.ReasoningEffort
		}
	}
	return ""
}
