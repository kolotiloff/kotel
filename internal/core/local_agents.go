package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const localAgentsSchema = `
CREATE TABLE IF NOT EXISTS local_endpoints (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 base_url TEXT NOT NULL,
 api_key TEXT NOT NULL DEFAULT '',
 model TEXT NOT NULL DEFAULT '',
 engine TEXT NOT NULL DEFAULT 'custom',
 allow_text_tool_calls INTEGER NOT NULL DEFAULT 0,
 context_window INTEGER NOT NULL DEFAULT 0,
 memory_mode TEXT NOT NULL DEFAULT '',
 shared_with_network INTEGER NOT NULL DEFAULT 0,
 computer TEXT NOT NULL DEFAULT '',
 updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS local_agents (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 endpoint_id TEXT NOT NULL REFERENCES local_endpoints(id),
 model TEXT NOT NULL DEFAULT '',
 read_only INTEGER NOT NULL DEFAULT 0,
 effort TEXT NOT NULL DEFAULT 'medium',
 instructions TEXT NOT NULL DEFAULT '',
 max_steps INTEGER NOT NULL DEFAULT 0,
 step_timeout_s INTEGER NOT NULL DEFAULT 0,
 updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS task_local_snapshots (
 task_id TEXT PRIMARY KEY REFERENCES tasks(id),
 agent_id TEXT NOT NULL,
 snapshot_json TEXT NOT NULL,
 created_at TEXT NOT NULL
);
`

// SaveLocalEndpoint inserts or updates a local or remote OpenAI-compatible model endpoint.
func (s *Store) SaveLocalEndpoint(ep localagent.EndpointConfig) error {
	ep.ID = strings.TrimSpace(ep.ID)
	ep.Name = strings.TrimSpace(ep.Name)
	ep.BaseURL = strings.TrimRight(strings.TrimSpace(ep.BaseURL), "/")
	if ep.ID == "" || ep.Name == "" || ep.BaseURL == "" {
		return errors.New("local endpoint requires id, name and base_url")
	}
	if strings.TrimSpace(ep.Engine) == "" {
		ep.Engine = localagent.EngineCustom
	}
	_, err := s.db.Exec(`
		INSERT INTO local_endpoints (
			id, name, base_url, api_key, model, engine,
			allow_text_tool_calls, context_window, memory_mode,
			shared_with_network, computer, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			base_url = excluded.base_url,
			api_key = excluded.api_key,
			model = excluded.model,
			engine = excluded.engine,
			allow_text_tool_calls = excluded.allow_text_tool_calls,
			context_window = excluded.context_window,
			memory_mode = excluded.memory_mode,
			shared_with_network = excluded.shared_with_network,
			computer = excluded.computer,
			updated_at = excluded.updated_at
	`, ep.ID, ep.Name, ep.BaseURL, ep.APIKey, strings.TrimSpace(ep.Model), ep.Engine,
		boolInt(ep.AllowTextToolCalls), ep.ContextWindow, ep.MemoryMode,
		boolInt(ep.SharedWithNetwork), strings.TrimSpace(ep.Computer), now())
	return err
}

// LocalEndpoint loads one endpoint by ID.
func (s *Store) LocalEndpoint(id string) (localagent.EndpointConfig, bool, error) {
	var ep localagent.EndpointConfig
	var allowText, shared int
	err := s.db.QueryRow(`
		SELECT id, name, base_url, api_key, model, engine,
		       allow_text_tool_calls, context_window, memory_mode,
		       shared_with_network, computer
		FROM local_endpoints WHERE id = ?
	`, strings.TrimSpace(id)).Scan(
		&ep.ID, &ep.Name, &ep.BaseURL, &ep.APIKey, &ep.Model, &ep.Engine,
		&allowText, &ep.ContextWindow, &ep.MemoryMode, &shared, &ep.Computer,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.EndpointConfig{}, false, nil
	}
	if err != nil {
		return localagent.EndpointConfig{}, false, err
	}
	ep.AllowTextToolCalls = allowText != 0
	ep.SharedWithNetwork = shared != 0
	return ep, true, nil
}

// ListLocalEndpoints returns all configured local/remote model endpoints.
func (s *Store) ListLocalEndpoints() ([]localagent.EndpointConfig, error) {
	rows, err := s.db.Query(`
		SELECT id, name, base_url, api_key, model, engine,
		       allow_text_tool_calls, context_window, memory_mode,
		       shared_with_network, computer
		FROM local_endpoints ORDER BY name, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []localagent.EndpointConfig
	for rows.Next() {
		var ep localagent.EndpointConfig
		var allowText, shared int
		if err := rows.Scan(
			&ep.ID, &ep.Name, &ep.BaseURL, &ep.APIKey, &ep.Model, &ep.Engine,
			&allowText, &ep.ContextWindow, &ep.MemoryMode, &shared, &ep.Computer,
		); err != nil {
			return nil, err
		}
		ep.AllowTextToolCalls = allowText != 0
		ep.SharedWithNetwork = shared != 0
		out = append(out, ep)
	}
	return out, rows.Err()
}

// DeleteLocalEndpoint removes an endpoint if no local agent references it.
func (s *Store) DeleteLocalEndpoint(id string) error {
	_, err := s.db.Exec(`DELETE FROM local_endpoints WHERE id = ?`, strings.TrimSpace(id))
	return err
}

// SaveLocalAgent inserts or updates a named local agent bound to an endpoint.
func (s *Store) SaveLocalAgent(agent localagent.AgentConfig) error {
	agent.ID = strings.TrimSpace(agent.ID)
	agent.Name = strings.TrimSpace(agent.Name)
	agent.EndpointID = strings.TrimSpace(agent.EndpointID)
	if agent.ID == "" || agent.Name == "" || agent.EndpointID == "" {
		return errors.New("local agent requires id, name and endpoint_id")
	}
	agent.Effort = localagent.NormalizeEffort(agent.Effort)
	_, err := s.db.Exec(`
		INSERT INTO local_agents (
			id, name, endpoint_id, model, read_only, effort,
			instructions, max_steps, step_timeout_s, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			endpoint_id = excluded.endpoint_id,
			model = excluded.model,
			read_only = excluded.read_only,
			effort = excluded.effort,
			instructions = excluded.instructions,
			max_steps = excluded.max_steps,
			step_timeout_s = excluded.step_timeout_s,
			updated_at = excluded.updated_at
	`, agent.ID, agent.Name, agent.EndpointID, strings.TrimSpace(agent.Model),
		boolInt(agent.ReadOnly), agent.Effort, agent.Instructions,
		agent.MaxSteps, agent.StepTimeoutS, now())
	return err
}

// LocalAgent loads one named local agent by its permanent ID.
func (s *Store) LocalAgent(id string) (localagent.AgentConfig, bool, error) {
	var a localagent.AgentConfig
	var readOnly int
	err := s.db.QueryRow(`
		SELECT id, name, endpoint_id, model, read_only, effort,
		       instructions, max_steps, step_timeout_s
		FROM local_agents WHERE id = ?
	`, strings.TrimSpace(id)).Scan(
		&a.ID, &a.Name, &a.EndpointID, &a.Model, &readOnly,
		&a.Effort, &a.Instructions, &a.MaxSteps, &a.StepTimeoutS,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.AgentConfig{}, false, nil
	}
	if err != nil {
		return localagent.AgentConfig{}, false, err
	}
	a.ReadOnly = readOnly != 0
	return a, true, nil
}

// ListLocalAgents returns all named local agents ordered by name.
func (s *Store) ListLocalAgents() ([]localagent.AgentConfig, error) {
	rows, err := s.db.Query(`
		SELECT id, name, endpoint_id, model, read_only, effort,
		       instructions, max_steps, step_timeout_s
		FROM local_agents ORDER BY name, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []localagent.AgentConfig
	for rows.Next() {
		var a localagent.AgentConfig
		var readOnly int
		if err := rows.Scan(
			&a.ID, &a.Name, &a.EndpointID, &a.Model, &readOnly,
			&a.Effort, &a.Instructions, &a.MaxSteps, &a.StepTimeoutS,
		); err != nil {
			return nil, err
		}
		a.ReadOnly = readOnly != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteLocalAgent removes a named local agent by ID.
func (s *Store) DeleteLocalAgent(id string) error {
	_, err := s.db.Exec(`DELETE FROM local_agents WHERE id = ?`, strings.TrimSpace(id))
	return err
}

// BuildLocalSnapshot resolves agentID and its endpoint into an immutable snapshot.
func (s *Store) BuildLocalSnapshot(agentID string) (localagent.TaskSnapshot, error) {
	agent, ok, err := s.LocalAgent(agentID)
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	if !ok {
		return localagent.TaskSnapshot{}, errors.New("local agent not found: " + agentID)
	}
	ep, ok, err := s.LocalEndpoint(agent.EndpointID)
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	if !ok {
		return localagent.TaskSnapshot{}, errors.New("local endpoint not found: " + agent.EndpointID)
	}
	return localagent.TaskSnapshot{Agent: agent, Endpoint: ep}, nil
}

// SaveTaskLocalSnapshot freezes the agent and endpoint snapshot for taskID.
func (s *Store) SaveTaskLocalSnapshot(taskID string, snap localagent.TaskSnapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO task_local_snapshots (task_id, agent_id, snapshot_json, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(task_id) DO NOTHING
	`, strings.TrimSpace(taskID), strings.TrimSpace(snap.Agent.ID), string(raw), now())
	return err
}

// TaskLocalSnapshot returns the frozen local agent snapshot recorded for taskID.
func (s *Store) TaskLocalSnapshot(taskID string) (localagent.TaskSnapshot, bool, error) {
	var raw string
	err := s.db.QueryRow(`SELECT snapshot_json FROM task_local_snapshots WHERE task_id = ?`, strings.TrimSpace(taskID)).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.TaskSnapshot{}, false, nil
	}
	if err != nil {
		return localagent.TaskSnapshot{}, false, err
	}
	var snap localagent.TaskSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return localagent.TaskSnapshot{}, false, err
	}
	return snap, true, nil
}

// TaskRunMeta returns the task ID and project folder for a task run.
func (s *Store) TaskRunMeta(runID string) (taskID, folder string, err error) {
	err = s.db.QueryRow(`
		SELECT t.id, t.folder
		FROM task_runs r
		JOIN tasks t ON t.id = r.task_id
		WHERE r.id = ?
	`, strings.TrimSpace(runID)).Scan(&taskID, &folder)
	return taskID, folder, err
}
