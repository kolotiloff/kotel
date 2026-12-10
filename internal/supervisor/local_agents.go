package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// LocalEndpointView is the UI-safe projection of a saved model endpoint.
// It never sends the raw API key back to the browser.
type LocalEndpointView struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	BaseURL            string `json:"base_url"`
	HasAPIKey          bool   `json:"has_api_key,omitempty"`
	Model              string `json:"model"`
	Engine             string `json:"engine"`
	AllowTextToolCalls bool   `json:"allow_text_tool_calls,omitempty"`
	ContextWindow      int    `json:"context_window,omitempty"`
	MemoryMode         string `json:"memory_mode,omitempty"`
	SharedWithNetwork  bool   `json:"shared_with_network,omitempty"`
	Computer           string `json:"computer,omitempty"`
}

// LocalAgentsStateView returns all saved model endpoints and named local agents.
type LocalAgentsStateView struct {
	Endpoints []LocalEndpointView      `json:"endpoints"`
	Agents    []localagent.AgentConfig `json:"agents"`
}

func endpointToView(ep localagent.EndpointConfig) LocalEndpointView {
	return LocalEndpointView{
		ID:                 ep.ID,
		Name:               ep.Name,
		BaseURL:            ep.BaseURL,
		HasAPIKey:          strings.TrimSpace(ep.APIKey) != "",
		Model:              ep.Model,
		Engine:             ep.Engine,
		AllowTextToolCalls: ep.AllowTextToolCalls,
		ContextWindow:      ep.ContextWindow,
		MemoryMode:         ep.MemoryMode,
		SharedWithNetwork:  ep.SharedWithNetwork,
		Computer:           ep.Computer,
	}
}

// LocalAgentsState returns the saved local endpoints and named local agents.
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
		Endpoints: make([]LocalEndpointView, 0, len(eps)),
		Agents:    make([]localagent.AgentConfig, 0, len(agents)),
	}
	for _, ep := range eps {
		out.Endpoints = append(out.Endpoints, endpointToView(ep))
	}
	out.Agents = append(out.Agents, agents...)
	return out, nil
}

// SaveLocalEndpoint validates and persists one model server endpoint.
// If updating an existing endpoint with an empty api_key, the previously stored
// API key is preserved unless clear_api_key is explicitly set.
func (s *Supervisor) SaveLocalEndpoint(payload json.RawMessage) (any, error) {
	var in struct {
		localagent.EndpointConfig
		ClearAPIKey bool `json:"clear_api_key,omitempty"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, errors.New("некорректные настройки подключения")
	}
	ep := in.EndpointConfig
	if ep.ID != "" && strings.TrimSpace(ep.APIKey) == "" && !in.ClearAPIKey {
		if prev, ok, err := s.store.LocalEndpoint(ep.ID); err == nil && ok {
			ep.APIKey = prev.APIKey
		}
	}
	if err := s.store.SaveLocalEndpoint(ep); err != nil {
		return nil, err
	}
	return s.LocalAgentsState()
}

// DeleteLocalEndpoint removes a saved model endpoint by ID.
func (s *Supervisor) DeleteLocalEndpoint(id string) (any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("не указан идентификатор подключения")
	}
	if err := s.store.DeleteLocalEndpoint(id); err != nil {
		return nil, err
	}
	return s.LocalAgentsState()
}

// ProbeLocalEndpoint tests connectivity, lists models, and runs a real
// tool-call round-trip against the supplied or saved endpoint.
func (s *Supervisor) ProbeLocalEndpoint(ctx context.Context, payload json.RawMessage) (any, error) {
	var ep localagent.EndpointConfig
	if err := json.Unmarshal(payload, &ep); err != nil {
		return nil, errors.New("некорректные параметры проверки")
	}
	if ep.ID != "" && strings.TrimSpace(ep.APIKey) == "" {
		if prev, ok, err := s.store.LocalEndpoint(ep.ID); err == nil && ok {
			ep.APIKey = prev.APIKey
			if strings.TrimSpace(ep.BaseURL) == "" {
				ep.BaseURL = prev.BaseURL
			}
			if strings.TrimSpace(ep.Model) == "" {
				ep.Model = prev.Model
			}
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return localagent.ProbeEndpoint(probeCtx, ep), nil
}

// BenchmarkLocalEndpoint runs a real speed and tool-use benchmark against the
// supplied or saved endpoint on this computer.
func (s *Supervisor) BenchmarkLocalEndpoint(ctx context.Context, payload json.RawMessage) (any, error) {
	var ep localagent.EndpointConfig
	if err := json.Unmarshal(payload, &ep); err != nil {
		return nil, errors.New("некорректные параметры замера")
	}
	if ep.ID != "" && strings.TrimSpace(ep.APIKey) == "" {
		if prev, ok, err := s.store.LocalEndpoint(ep.ID); err == nil && ok {
			ep.APIKey = prev.APIKey
			if strings.TrimSpace(ep.BaseURL) == "" {
				ep.BaseURL = prev.BaseURL
			}
			if strings.TrimSpace(ep.Model) == "" {
				ep.Model = prev.Model
			}
		}
	}
	benchCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return localagent.BenchmarkEndpoint(benchCtx, ep, nil), nil
}

// SaveLocalAgent validates and persists a named local agent and syncs the
// local provider entry in computer_agents so tasks can target it.
func (s *Supervisor) SaveLocalAgent(payload json.RawMessage) (any, error) {
	var ag localagent.AgentConfig
	if err := json.Unmarshal(payload, &ag); err != nil {
		return nil, errors.New("некорректные настройки локального агента")
	}
	if err := s.store.SaveLocalAgent(ag); err != nil {
		return nil, err
	}
	cli, _ := workerProgram()
	if err := s.store.SyncLocalProvider(cli); err != nil {
		return nil, err
	}
	s.notifyWindowChanges()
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
	s.notifyWindowChanges()
	return s.LocalAgentsState()
}
