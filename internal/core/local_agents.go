package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const taskLocalTelemetrySchema = `
CREATE TABLE IF NOT EXISTS task_local_telemetry (
 task_id TEXT PRIMARY KEY,
 telemetry_json TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
`

const localAgentsComputerSchema = `
CREATE TABLE IF NOT EXISTS local_endpoints (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 mode TEXT NOT NULL DEFAULT 'remote',
 base_url TEXT NOT NULL DEFAULT '',
 api_key TEXT NOT NULL DEFAULT '',
 model TEXT NOT NULL DEFAULT '',
 model_path TEXT NOT NULL DEFAULT '',
 engine TEXT NOT NULL DEFAULT 'custom',
 engine_path TEXT NOT NULL DEFAULT '',
 allow_text_tool_calls INTEGER NOT NULL DEFAULT 0,
 context_window INTEGER NOT NULL DEFAULT 0,
 memory_mode TEXT NOT NULL DEFAULT '',
 extra_args TEXT NOT NULL DEFAULT '',
 effort_presets_json TEXT NOT NULL DEFAULT '',
 reasoning_levels TEXT NOT NULL DEFAULT '',
 shared_with_network INTEGER NOT NULL DEFAULT 0,
 share_scope TEXT NOT NULL DEFAULT '',
 auto_load_blocked INTEGER NOT NULL DEFAULT 0,
 load_policy TEXT NOT NULL DEFAULT 'on_demand',
 idle_minutes INTEGER NOT NULL DEFAULT 5,
 computer TEXT NOT NULL DEFAULT '',
 updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS local_agents (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 endpoint_id TEXT NOT NULL REFERENCES local_endpoints(id),
 harness TEXT NOT NULL DEFAULT '',
 model TEXT NOT NULL DEFAULT '',
 read_only INTEGER NOT NULL DEFAULT 0,
 effort TEXT NOT NULL DEFAULT 'medium',
 reasoning_effort TEXT NOT NULL DEFAULT '',
 checks TEXT NOT NULL DEFAULT '',
 disabled INTEGER NOT NULL DEFAULT 0,
 instructions TEXT NOT NULL DEFAULT '',
 max_steps INTEGER NOT NULL DEFAULT 0,
 step_limit_set INTEGER NOT NULL DEFAULT 0,
 step_timeout_s INTEGER NOT NULL DEFAULT 0,
 updated_at TEXT NOT NULL
);
` + taskSnapshotSchema

const taskSnapshotSchema = `CREATE TABLE IF NOT EXISTS task_local_snapshots (
 task_id TEXT PRIMARY KEY,
 agent_id TEXT NOT NULL,
 snapshot_json TEXT NOT NULL,
 created_at TEXT NOT NULL
);
`

const localAgentsSchema = localAgentsComputerSchema + taskLocalTelemetrySchema

// After a split, tasks live in separate databases. A previous migration
// could leave the copied rows in task_local_snapshots_new before or after
// dropping the original. Reconcile only matching or disjoint rows, in the
// same transaction as the rest of the computer upgrade.
func ensureTaskLocalSnapshotsNoFK(tx *sql.Tx) error {
	var legacy, interrupted bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_foreign_key_list('task_local_snapshots') WHERE lower("table")='tasks'),
 EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='task_local_snapshots_new')`).Scan(&legacy, &interrupted); err != nil {
		return err
	}
	if legacy {
		if _, err := tx.Exec(`ALTER TABLE task_local_snapshots RENAME TO task_local_snapshots_legacy;` + taskSnapshotSchema + `
 INSERT INTO task_local_snapshots SELECT task_id,agent_id,snapshot_json,created_at FROM task_local_snapshots_legacy;
 DROP TABLE task_local_snapshots_legacy;`); err != nil {
			return err
		}
	}
	if !interrupted {
		return nil
	}
	var conflict bool
	if err := tx.QueryRow(`SELECT (SELECT count(*) FROM pragma_table_info('task_local_snapshots_new'))<>4 OR EXISTS(
 SELECT 1 FROM task_local_snapshots_new n JOIN task_local_snapshots s ON s.task_id=n.task_id
 WHERE n.agent_id IS NOT s.agent_id OR n.snapshot_json IS NOT s.snapshot_json OR n.created_at IS NOT s.created_at)`).Scan(&conflict); err != nil {
		return err
	}
	if conflict {
		return fmt.Errorf("%w: inconsistent local task snapshot copies", ErrRejected)
	}
	_, err := tx.Exec(`INSERT INTO task_local_snapshots
 SELECT n.task_id,n.agent_id,n.snapshot_json,n.created_at FROM task_local_snapshots_new n
 WHERE NOT EXISTS(SELECT 1 FROM task_local_snapshots s WHERE s.task_id=n.task_id);
 DROP TABLE task_local_snapshots_new;`)
	return err
}

// SaveLocalEndpoint inserts or updates a local or remote OpenAI-compatible model endpoint.
func (s *Store) SaveLocalEndpoint(ep localagent.EndpointConfig) error {
	ep.ID = strings.TrimSpace(ep.ID)
	ep.Name = strings.TrimSpace(ep.Name)
	ep.BaseURL = strings.TrimRight(strings.TrimSpace(ep.BaseURL), "/")
	ep.ModelPath = strings.TrimSpace(ep.ModelPath)
	ep.EnginePath = strings.TrimSpace(ep.EnginePath)
	ep.Mode = strings.TrimSpace(ep.Mode)
	if ep.Mode == "" {
		if ep.ModelPath != "" {
			ep.Mode = localagent.EndpointModeManaged
		} else {
			ep.Mode = localagent.EndpointModeRemote
		}
	}
	if ep.ID == "" || ep.Name == "" {
		return errors.New("local endpoint requires id and name")
	}
	if ep.Mode == localagent.EndpointModeManaged {
		if ep.ModelPath == "" {
			return errors.New("managed local model requires model_path")
		}
	} else if ep.Mode != localagent.EndpointModeNetworkProxy && ep.BaseURL == "" {
		return errors.New("remote model endpoint requires base_url")
	}
	if ep.Mode != localagent.EndpointModeManaged {
		ep.LoadPolicy, ep.IdleMinutes = "", 0
	}
	switch ep.LoadPolicy {
	case "":
		ep.LoadPolicy = localagent.LoadOnDemand
	case localagent.LoadManual, localagent.LoadOnDemand, localagent.LoadOnDemandIdle:
	default:
		return errors.New("неизвестный режим загрузки модели")
	}
	switch ep.IdleMinutes {
	case 0:
		ep.IdleMinutes = localagent.DefaultIdleMinutes
	case 1, 5, 15, 30:
	default:
		return errors.New("выберите время простоя 1, 5, 15 или 30 минут")
	}
	ep.ShareScope = localagent.NormalizeShareScope(ep.ShareScope, ep.SharedWithNetwork)
	ep.SharedWithNetwork = ep.ShareScope != localagent.ShareScopeLocal
	if strings.TrimSpace(ep.Engine) == "" {
		if ep.Mode == localagent.EndpointModeManaged {
			ep.Engine = localagent.EngineLlamaCpp
		} else {
			ep.Engine = localagent.EngineCustom
		}
	}
	levels, err := localagent.NormalizeReasoningLevels(ep.ReasoningLevels)
	if err != nil {
		return err
	}
	presets := ep.EffortPresets
	if len(presets) == 0 {
		presets = localagent.DefaultEffortPresets()
	}
	presetsRaw, err := json.Marshal(presets)
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`
		INSERT INTO local_endpoints (
			id, name, mode, base_url, api_key, model, model_path, engine, engine_path,
			allow_text_tool_calls, context_window, memory_mode, extra_args, effort_presets_json, reasoning_levels,
			shared_with_network, share_scope, auto_load_blocked, load_policy, idle_minutes, computer, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			mode = excluded.mode,
			base_url = excluded.base_url,
			api_key = excluded.api_key,
			model = excluded.model,
			model_path = excluded.model_path,
			engine = excluded.engine,
			engine_path = excluded.engine_path,
			allow_text_tool_calls = excluded.allow_text_tool_calls,
			context_window = excluded.context_window,
			memory_mode = excluded.memory_mode,
			extra_args = excluded.extra_args,
			effort_presets_json = excluded.effort_presets_json,
			reasoning_levels = excluded.reasoning_levels,
			shared_with_network = excluded.shared_with_network,
			share_scope = excluded.share_scope,
			load_policy = excluded.load_policy,
			idle_minutes = excluded.idle_minutes,
			auto_load_blocked = CASE WHEN local_endpoints.mode = excluded.mode THEN local_endpoints.auto_load_blocked ELSE excluded.auto_load_blocked END,
			computer = excluded.computer,
			updated_at = excluded.updated_at
	`, ep.ID, ep.Name, ep.Mode, ep.BaseURL, ep.APIKey, strings.TrimSpace(ep.Model), ep.ModelPath, ep.Engine, ep.EnginePath,
			boolInt(ep.AllowTextToolCalls), ep.ContextWindow, ep.MemoryMode, strings.TrimSpace(ep.ExtraArgs), string(presetsRaw), levels,
			boolInt(ep.SharedWithNetwork), ep.ShareScope, boolInt(ep.AutoLoadBlocked), ep.LoadPolicy, ep.IdleMinutes, strings.TrimSpace(ep.Computer), now())
		if err != nil {
			return err
		}
		return repairLocalProviderModels(tx)
	})
}

// LocalEndpoint loads one endpoint by ID.
func (s *Store) LocalEndpoint(id string) (localagent.EndpointConfig, bool, error) {
	var ep localagent.EndpointConfig
	var allowText, shared, blocked int
	var presetsRaw string
	err := s.db.QueryRow(`
		SELECT id, name, mode, base_url, api_key, model, model_path, engine, engine_path,
		       allow_text_tool_calls, context_window, memory_mode, extra_args, effort_presets_json, reasoning_levels,
		       shared_with_network, share_scope, auto_load_blocked, load_policy, idle_minutes, computer
		FROM local_endpoints WHERE id = ?
	`, strings.TrimSpace(id)).Scan(
		&ep.ID, &ep.Name, &ep.Mode, &ep.BaseURL, &ep.APIKey, &ep.Model, &ep.ModelPath, &ep.Engine, &ep.EnginePath,
		&allowText, &ep.ContextWindow, &ep.MemoryMode, &ep.ExtraArgs, &presetsRaw, &ep.ReasoningLevels, &shared, &ep.ShareScope, &blocked, &ep.LoadPolicy, &ep.IdleMinutes, &ep.Computer,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.EndpointConfig{}, false, nil
	}
	if err != nil {
		return localagent.EndpointConfig{}, false, err
	}
	ep.AllowTextToolCalls = allowText != 0
	ep.ShareScope = localagent.NormalizeShareScope(ep.ShareScope, shared != 0)
	ep.SharedWithNetwork = ep.ShareScope != localagent.ShareScopeLocal
	ep.AutoLoadBlocked = blocked != 0
	ep.EffortPresets = decodeEffortPresets(presetsRaw)
	return ep, true, nil
}

// LocalEndpointStates is the window watch projection. Polling must not load
// credentials, engine options or decode effort presets several times a second.
func (s *Store) LocalEndpointStates() ([]localagent.EndpointConfig, error) {
	rows, err := s.db.Query(`SELECT id,mode,model_path,auto_load_blocked,load_policy,idle_minutes,share_scope,shared_with_network FROM local_endpoints WHERE mode<>?`, localagent.EndpointModeNetworkProxy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []localagent.EndpointConfig
	for rows.Next() {
		var ep localagent.EndpointConfig
		if err := rows.Scan(&ep.ID, &ep.Mode, &ep.ModelPath, &ep.AutoLoadBlocked, &ep.LoadPolicy, &ep.IdleMinutes, &ep.ShareScope, &ep.SharedWithNetwork); err != nil {
			return nil, err
		}
		states = append(states, ep)
	}
	return states, rows.Err()
}

// SaveModelOrder changes presentation only. The empty computer is this
// machine. A peer override stays here and never changes its configuration.
func (s *Store) SaveModelOrder(computer string, ids []string) error {
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO meta(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, "model_order:"+computer, string(raw))
	return err
}

// PeerModelRanks uses zero-based ranks. New and unlisted models retain
// the order advertised by their owner after all explicitly ordered rows.
func (s *Store) PeerModelRanks() (map[string]map[string]int, error) {
	rows, err := s.db.Query(`SELECT key,value FROM meta WHERE key GLOB 'model_order:?*'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ranks := map[string]map[string]int{}
	for rows.Next() {
		var computer, raw string
		if err := rows.Scan(&computer, &raw); err != nil {
			return nil, err
		}
		var ids []string
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return nil, err
		}
		computer = strings.TrimPrefix(computer, "model_order:")
		ranks[computer] = map[string]int{}
		for index, id := range ids {
			ranks[computer][id] = index
		}
	}
	return ranks, rows.Err()
}

// ListLocalEndpoints returns all configured local/remote model endpoints.
func (s *Store) ListLocalEndpoints() ([]localagent.EndpointConfig, error) {
	rows, err := s.db.Query(`
		SELECT id, name, mode, base_url, api_key, model, model_path, engine, engine_path,
		       allow_text_tool_calls, context_window, memory_mode, extra_args, effort_presets_json, reasoning_levels,
		       shared_with_network, share_scope, auto_load_blocked, load_policy, idle_minutes, computer
		FROM local_endpoints AS e
		LEFT JOIN (SELECT key AS position, value AS endpoint FROM json_each(
		    (SELECT value FROM meta WHERE key='model_order:'))) AS saved ON saved.endpoint=e.id
		ORDER BY saved.position IS NULL, saved.position, e.rowid
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []localagent.EndpointConfig
	for rows.Next() {
		var ep localagent.EndpointConfig
		var allowText, shared, blocked int
		var presetsRaw string
		if err := rows.Scan(
			&ep.ID, &ep.Name, &ep.Mode, &ep.BaseURL, &ep.APIKey, &ep.Model, &ep.ModelPath, &ep.Engine, &ep.EnginePath,
			&allowText, &ep.ContextWindow, &ep.MemoryMode, &ep.ExtraArgs, &presetsRaw, &ep.ReasoningLevels, &shared, &ep.ShareScope, &blocked, &ep.LoadPolicy, &ep.IdleMinutes, &ep.Computer,
		); err != nil {
			return nil, err
		}
		ep.AllowTextToolCalls = allowText != 0
		ep.ShareScope = localagent.NormalizeShareScope(ep.ShareScope, shared != 0)
		ep.SharedWithNetwork = ep.ShareScope != localagent.ShareScopeLocal
		ep.AutoLoadBlocked = blocked != 0
		ep.EffortPresets = decodeEffortPresets(presetsRaw)
		out = append(out, ep)
	}
	return out, rows.Err()
}

// DeleteLocalEndpoint removes an endpoint if no local agent references it.
func (s *Store) DeleteLocalEndpoint(id string) error {
	_, err := s.db.Exec(`DELETE FROM local_endpoints WHERE id = ?`, strings.TrimSpace(id))
	return err
}

// RecordLocalModelReady only publishes the runtime address for the model
// that was launched. A late health check must not restore a deleted endpoint
// or overwrite settings edited while the engine was starting.
func (s *Store) RecordLocalModelReady(ep localagent.EndpointConfig, baseURL, defaultModel string) error {
	result, err := s.db.Exec(`UPDATE local_endpoints SET
		base_url=?,auto_load_blocked=0,updated_at=?,
		model=CASE WHEN model='' THEN ? ELSE model END
		WHERE id=? AND mode=? AND engine=? AND engine_path=? AND model_path=?
		AND context_window=? AND memory_mode=? AND extra_args=? AND auto_load_blocked=?
		AND load_policy=COALESCE(NULLIF(?,''),'on_demand')`,
		baseURL, now(), defaultModel, ep.ID, localagent.EndpointModeManaged, ep.Engine, ep.EnginePath, ep.ModelPath,
		ep.ContextWindow, ep.MemoryMode, ep.ExtraArgs, boolInt(ep.AutoLoadBlocked), ep.LoadPolicy)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("во время загрузки настройки модели изменились или модель была удалена")
	}
	return nil
}

// SetLocalEndpointShareScope changes only access on an existing, owned endpoint.
// Keep the legacy flag in sync without overwriting credentials or load state.
func (s *Store) SetLocalEndpointShareScope(id, scope string) error {
	if !localagent.ValidShareScope(scope) || strings.TrimSpace(id) == "" {
		return ErrRejected
	}
	result, err := s.db.Exec(`UPDATE local_endpoints SET share_scope = ?, shared_with_network = ?, updated_at = ?
		WHERE id = ? AND mode IN (?, ?)`, scope, boolInt(scope != localagent.ShareScopeLocal), now(),
		id, localagent.EndpointModeManaged, localagent.EndpointModeRemote)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("локальная модель не найдена на выбранном компьютере")
	}
	return nil
}

// SetLocalEndpointAutoLoadBlocked persists whether automatic loading is blocked
// for a managed model endpoint (e.g. after explicit VRAM unload for Unity).
func (s *Store) SetLocalEndpointAutoLoadBlocked(id string, blocked bool) error {
	_, err := s.db.Exec(
		`UPDATE local_endpoints SET auto_load_blocked = ?, updated_at = ? WHERE id = ?`,
		boolInt(blocked), now(), strings.TrimSpace(id),
	)
	return err
}

// Refresh the advertised list on upgrade and after capability changes.
// Preserve the existing CLI, pause state and access policy.
func repairLocalProviderModels(tx *sql.Tx) error {
	ids, err := localProviderSelectors(tx)
	if err != nil {
		return err
	}
	models := strings.Join(ids, "\n")
	_, err = tx.Exec(`UPDATE computer_agents SET models=? WHERE provider='local' AND computer=(SELECT value FROM meta WHERE key='computer_id') AND models<>?`, models, models)
	return err
}

func localProviderSelectors(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(`SELECT a.id, a.harness, a.reasoning_effort, e.reasoning_levels
	FROM local_agents a JOIN local_endpoints e ON e.id=a.endpoint_id WHERE a.disabled=0 ORDER BY a.name,a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var a localagent.AgentConfig
		var ep localagent.EndpointConfig
		if err := rows.Scan(&a.ID, &a.Harness, &a.ReasoningEffort, &ep.ReasoningLevels); err != nil {
			return nil, err
		}
		for _, level := range ep.ReasoningOptions(a) {
			id := a.ID
			if level != "" {
				id += "[effort=" + level + "]"
			}
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func decodeEffortPresets(raw string) []localagent.EffortPreset {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		var presets []localagent.EffortPreset
		if err := json.Unmarshal([]byte(raw), &presets); err == nil && len(presets) > 0 {
			return presets
		}
	}
	return localagent.DefaultEffortPresets()
}

// SaveLocalAgent inserts or updates a named local agent bound to an endpoint.
func (s *Store) SaveLocalAgent(agent localagent.AgentConfig) error {
	agent.ID = strings.TrimSpace(agent.ID)
	agent.Name = strings.TrimSpace(agent.Name)
	agent.EndpointID = strings.TrimSpace(agent.EndpointID)
	if agent.ID == "" || agent.Name == "" || agent.EndpointID == "" {
		return errors.New("local agent requires id, name and endpoint_id")
	}
	switch agent.Harness {
	case "", "kotel":
		agent.Harness = ""
	default:
		if _, ok := localagent.HarnessPackages[agent.Harness]; !ok {
			return errors.New("unsupported local harness")
		}
	}
	agent.Effort = localagent.NormalizeEffort(agent.Effort)
	switch agent.Checks {
	case "", "none", "tests", "diff", "both":
	default:
		return errors.New("неизвестный набор проверок агента")
	}
	if agent.MaxSteps < 0 || agent.MaxSteps > 1000000 || agent.StepTimeoutS < 0 || agent.StepTimeoutS > 86400 {
		return errors.New("укажите от 1 до 1 000 000 шагов и от 1 до 86 400 секунд на команду")
	}
	if !agent.Disabled && agent.Harness == "" && agent.ReasoningEffort != "" {
		var levels string
		if err := s.db.QueryRow(`SELECT reasoning_levels FROM local_endpoints WHERE id=?`, agent.EndpointID).Scan(&levels); err != nil {
			return err
		}
		if !(localagent.EndpointConfig{ReasoningLevels: levels}).SupportsEffort(agent.ReasoningEffort) {
			return errors.New("выбранный уровень недоступен для этой модели")
		}
	}
	return s.tx(func(tx *sql.Tx) error {
		if agent.DefaultHarness {
			if agent.Disabled {
				return ErrRejected
			}
			if err := setMeta(tx, "default_harness:"+agent.EndpointID, agent.ID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`
        INSERT INTO local_agents (
			id, name, endpoint_id, model, read_only, effort,
			instructions, max_steps, step_limit_set, step_timeout_s, harness, reasoning_effort, checks, disabled, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			endpoint_id = excluded.endpoint_id,
			model = excluded.model,
			read_only = excluded.read_only,
			effort = excluded.effort,
			instructions = excluded.instructions,
			max_steps = excluded.max_steps,
			step_limit_set = excluded.step_limit_set,
			step_timeout_s = excluded.step_timeout_s,
			harness = excluded.harness,
			reasoning_effort = excluded.reasoning_effort,
			checks = excluded.checks,
			disabled = excluded.disabled,
			updated_at = excluded.updated_at
	`, agent.ID, agent.Name, agent.EndpointID, strings.TrimSpace(agent.Model),
			boolInt(agent.ReadOnly), agent.Effort, agent.Instructions,
			agent.MaxSteps, boolInt(agent.StepLimitSet), agent.StepTimeoutS, agent.Harness, agent.ReasoningEffort, agent.Checks, boolInt(agent.Disabled), now())
		return err
	})
}

// LocalAgent loads one named local agent by its permanent ID.
func (s *Store) LocalAgent(id string) (localagent.AgentConfig, bool, error) {
	var a localagent.AgentConfig
	var readOnly int
	err := s.db.QueryRow(`
		SELECT id, name, endpoint_id, model, read_only, effort,
		       instructions, max_steps, step_limit_set, step_timeout_s, harness, reasoning_effort, checks, disabled
		FROM local_agents WHERE id = ?
	`, strings.TrimSpace(id)).Scan(
		&a.ID, &a.Name, &a.EndpointID, &a.Model, &readOnly,
		&a.Effort, &a.Instructions, &a.MaxSteps, &a.StepLimitSet, &a.StepTimeoutS, &a.Harness, &a.ReasoningEffort, &a.Checks, &a.Disabled,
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
	return listLocalAgents(s.db)
}

func listLocalAgents(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]localagent.AgentConfig, error) {
	rows, err := q.Query(`
		SELECT id, name, endpoint_id, model, read_only, effort,
		       instructions, max_steps, step_limit_set, step_timeout_s, harness, reasoning_effort, checks, disabled,
            EXISTS (SELECT 1 FROM meta WHERE key='default_harness:'||local_agents.endpoint_id AND value=local_agents.id)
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
			&a.Effort, &a.Instructions, &a.MaxSteps, &a.StepLimitSet, &a.StepTimeoutS, &a.Harness, &a.ReasoningEffort, &a.Checks, &a.Disabled, &a.DefaultHarness,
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
	return localagent.NewTaskSnapshot(agent, ep), nil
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

// UpdateTaskLocalSnapshotEndpointURL refreshes only the runtime BaseURL of an
// existing frozen task snapshot (for example when a managed local engine was
// started on a new loopback port) while preserving all other frozen fields.
func (s *Store) UpdateTaskLocalSnapshotEndpointURL(taskID, baseURL string) error {
	taskID = strings.TrimSpace(taskID)
	baseURL = strings.TrimSpace(baseURL)
	if taskID == "" || baseURL == "" {
		return nil
	}
	snap, ok, err := s.TaskLocalSnapshot(taskID)
	if err != nil || !ok {
		return err
	}
	if snap.Endpoint.BaseURL == baseURL {
		return nil
	}
	snap.Endpoint.BaseURL = baseURL
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE task_local_snapshots SET snapshot_json = ? WHERE task_id = ?`, string(raw), taskID)
	return err
}

// TaskLocalSnapshot returns the frozen local agent snapshot recorded for taskID.
func (s *Store) TaskLocalSnapshot(taskID string) (localagent.TaskSnapshot, bool, error) {
	var raw string
	err := s.machineDB().QueryRow(`SELECT snapshot_json FROM task_local_snapshots WHERE task_id = ?`, strings.TrimSpace(taskID)).Scan(&raw)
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

// LocalTaskLaunchSettings keeps the original agent and endpoint binding.
// The supervisor publishes the active port in the task snapshot before
// launch. Only the unload policy comes from the editable model profile.
func (s *Store) LocalTaskLaunchSettings(id string) (localagent.TaskSnapshot, error) {
	var agent, raw string
	var blocked sql.NullBool
	var policy sql.NullString
	var minutes sql.NullInt64
	err := s.db.QueryRow(`SELECT t.agent_id,t.snapshot_json,e.auto_load_blocked,e.load_policy,e.idle_minutes
 FROM task_local_snapshots t LEFT JOIN local_endpoints e ON e.id=json_extract(t.snapshot_json,'$.endpoint.id')
 WHERE t.task_id=?`, strings.TrimSpace(id)).Scan(&agent, &raw, &blocked, &policy, &minutes)
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.TaskSnapshot{}, fmt.Errorf("%w: local task settings unavailable", ErrRejected)
	}
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	snap, err := decodeLocalTaskBinding(agent, raw)
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	if blocked.Valid {
		snap.Endpoint.AutoLoadBlocked = blocked.Bool
		snap.Endpoint.LoadPolicy = policy.String
		snap.Endpoint.IdleMinutes = int(minutes.Int64)
	}
	return snap, nil
}

func decodeLocalTaskBinding(agent, raw string) (localagent.TaskSnapshot, error) {
	var snap localagent.TaskSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil || snap.Endpoint.ID == "" || snap.Agent.ID != agent || agent == "" || snap.Agent.EndpointID != snap.Endpoint.ID {
		return localagent.TaskSnapshot{}, fmt.Errorf("%w: invalid local task snapshot", ErrRejected)
	}
	return snap, nil
}

// TaskRunMeta returns the task ID and project folder for a task run.
func (s *Store) TaskRunMeta(runID string) (taskID, folder string, err error) {
	scoped, err := s.storeForRun(runID)
	if err != nil {
		return "", "", err
	}
	err = scoped.db.QueryRow(`
		SELECT t.id, t.folder
		FROM task_runs r
		JOIN tasks t ON t.id = r.task_id
		WHERE r.id = ?
	`, strings.TrimSpace(runID)).Scan(&taskID, &folder)
	return taskID, folder, err
}

// SyncLocalProvider ensures provider="local" is registered in computer_agents
// whenever at least one named local agent exists, and keeps its model list in
// sync with the saved local agent IDs.
func (s *Store) SyncLocalProvider(cliPath string) error {
	if strings.TrimSpace(cliPath) == "" {
		cliPath = "local-worker"
	}
	return s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		ids, err := localProviderSelectors(tx)
		if err != nil {
			return err
		}
		models := strings.Join(ids, "\n")
		if len(ids) == 0 {
			_, err := tx.Exec(`UPDATE computer_agents SET models='', updated_at=? WHERE computer=? AND provider='local'`, now(), computer)
			return err
		}
		ts := now()
		_, err = tx.Exec(`
			INSERT INTO computer_agents(computer, provider, cli_path, environment, profile, models, full_access, paused, updated_at)
			VALUES (?, 'local', ?, '', 'worker', ?, 1, 0, ?)
			ON CONFLICT(computer, provider) DO UPDATE SET
				cli_path=excluded.cli_path,
				models=excluded.models,
				updated_at=excluded.updated_at
		`, computer, cliPath, models, ts)
		return err
	})
}

// PairedHarnessChoices provides task-only alternatives to an enabled native
// binding. A saved pair (including a disabled one) always takes precedence.
// The destination recomputes the opaque selector when it freezes the task.
func PairedHarnessChoices(agents []localagent.AgentConfig, installed []string) []localagent.AgentConfig {
	type pair struct{ endpoint, harness string }
	used := map[pair]bool{}
	ids := map[string]bool{}
	for _, a := range agents {
		used[pair{a.EndpointID, a.Harness}] = true
		ids[a.ID] = true
	}
	var extra []localagent.AgentConfig
	for _, a := range agents {
		if a.Disabled || a.ReadOnly || a.Harness != "" && a.Harness != "kotel" {
			continue
		}
		for _, h := range installed {
			k := pair{a.EndpointID, h}
			if _, ok := localagent.HarnessPackages[h]; !ok || used[k] {
				continue
			}
			digest := sha256.Sum256([]byte(a.ID + "\x00" + a.EndpointID + "\x00" + a.Model + "\x00" + h))
			id := fmt.Sprintf("la-run-%x", digest[:12])
			if ids[id] {
				continue
			}
			choice := a
			choice.DefaultHarness = false
			choice.ID, choice.Harness, choice.ReasoningEffort = id, h, ""
			choice.Name = localagent.HarnessPackages[h].Name
			extra = append(extra, choice)
			used[k] = true
		}
	}
	return extra
}

func buildLocalSnapshotTx(tx *sql.Tx, agentSelector string) (localagent.TaskSnapshot, error) {
	agentID, effortOverride := localagent.ParseAgentEffortSelector(agentSelector)
	var a localagent.AgentConfig
	var readOnly int
	var err error
	if agentID != "" {
		err = tx.QueryRow(`
			SELECT id, name, endpoint_id, model, read_only, effort, instructions, max_steps, step_limit_set, step_timeout_s, harness, reasoning_effort, checks, disabled
			FROM local_agents WHERE id = ? AND disabled=0
		`, agentID).Scan(
			&a.ID, &a.Name, &a.EndpointID, &a.Model, &readOnly,
			&a.Effort, &a.Instructions, &a.MaxSteps, &a.StepLimitSet, &a.StepTimeoutS, &a.Harness, &a.ReasoningEffort, &a.Checks, &a.Disabled,
		)
	} else {
		err = tx.QueryRow(`
			SELECT id, name, endpoint_id, model, read_only, effort, instructions, max_steps, step_limit_set, step_timeout_s, harness, reasoning_effort, checks, disabled
			FROM local_agents WHERE disabled=0 ORDER BY
            EXISTS (SELECT 1 FROM meta WHERE key='default_harness:'||local_agents.endpoint_id AND value=local_agents.id) DESC,
            name COLLATE NOCASE ASC LIMIT 1
		`).Scan(
			&a.ID, &a.Name, &a.EndpointID, &a.Model, &readOnly,
			&a.Effort, &a.Instructions, &a.MaxSteps, &a.StepLimitSet, &a.StepTimeoutS, &a.Harness, &a.ReasoningEffort, &a.Checks, &a.Disabled,
		)
	}
	if errors.Is(err, sql.ErrNoRows) && strings.HasPrefix(agentID, "la-run-net-") {
		return networkSnapshot(tx, agentID, effortOverride)
	}
	pairedChoice := false
	if errors.Is(err, sql.ErrNoRows) && strings.HasPrefix(agentID, "la-run-") && effortOverride == "" {
		agents, e := listLocalAgents(tx)
		if e != nil {
			return localagent.TaskSnapshot{}, e
		}
		for _, choice := range PairedHarnessChoices(agents, localagent.ExternalHarnessIDs) {
			if choice.ID == agentID {
				a, err, pairedChoice = choice, nil, true
				break
			}
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.TaskSnapshot{}, fmt.Errorf("%w: local agent %q not found", ErrRejected, agentID)
	}
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	a.ReadOnly = readOnly != 0

	var ep localagent.EndpointConfig
	var allowText, shared, blocked int
	var presetsRaw string
	err = tx.QueryRow(`
		SELECT id, name, mode, base_url, api_key, model, model_path, engine, engine_path, allow_text_tool_calls, context_window, memory_mode, effort_presets_json, reasoning_levels, shared_with_network, share_scope, auto_load_blocked, load_policy, idle_minutes, computer
		FROM local_endpoints WHERE id = ?
	`, a.EndpointID).Scan(
		&ep.ID, &ep.Name, &ep.Mode, &ep.BaseURL, &ep.APIKey, &ep.Model, &ep.ModelPath, &ep.Engine, &ep.EnginePath,
		&allowText, &ep.ContextWindow, &ep.MemoryMode, &presetsRaw, &ep.ReasoningLevels, &shared, &ep.ShareScope, &blocked, &ep.LoadPolicy, &ep.IdleMinutes, &ep.Computer,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return localagent.TaskSnapshot{}, fmt.Errorf("%w: model endpoint %q for local agent %q not found", ErrRejected, a.EndpointID, a.Name)
	}
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	ep.AllowTextToolCalls = allowText != 0
	ep.ShareScope = localagent.NormalizeShareScope(ep.ShareScope, shared != 0)
	ep.SharedWithNetwork = ep.ShareScope != localagent.ShareScopeLocal
	ep.AutoLoadBlocked = blocked != 0
	ep.EffortPresets = decodeEffortPresets(presetsRaw)
	if pairedChoice && (ep.Mode == localagent.EndpointModeNetworkProxy || !localagent.AllowsMyNetwork(ep.ShareScope)) {
		return localagent.TaskSnapshot{}, fmt.Errorf("%w: модель недоступна для выбранного харнеса", ErrRejected)
	}
	if peer, id, ok := localagent.ParseNetworkEndpointID(ep.ID); ok && broker.IsTeamSource(peer) {
		src, _ := teamCatalog(tx).Source(peer)
		grant := false
		for _, m := range src.Models {
			if m.ID == id && m.Model == ep.Model && (a.Model == "" || a.Model == m.Model) {
				grant = true
				break
			}
		}
		if !grant || ep.Mode != localagent.EndpointModeNetworkProxy || ep.Computer != peer || ep.BaseURL != "" || ep.APIKey != "" {
			return localagent.TaskSnapshot{}, fmt.Errorf("%w: модель команды недоступна", ErrRejected)
		}
	}
	if effortOverride != "" {
		level := localagent.NormalizeEffort(effortOverride)
		switch {
		case ep.SupportsEffort(level):
			a.ReasoningEffort = level
		case ep.ReasoningLevels == "" && a.Checks == "":
			// A saved selector from before the split may name a work preset.
			a.Effort = level
		default:
			return localagent.TaskSnapshot{}, fmt.Errorf("%w: уровень модели больше недоступен", ErrRejected)
		}
	}
	return localagent.NewTaskSnapshot(a, ep), nil
}

func saveTaskLocalSnapshotTx(tx *sql.Tx, taskID string, snap localagent.TaskSnapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		INSERT INTO task_local_snapshots (task_id, agent_id, snapshot_json, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(task_id) DO NOTHING
	`, strings.TrimSpace(taskID), strings.TrimSpace(snap.Agent.ID), string(raw), now())
	return err
}

// LocalModelTaskRef identifies an active task currently using a local model endpoint.
type LocalModelTaskRef struct {
	TaskID  string `json:"task_id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	AgentID string `json:"agent_id"`
}

// ActiveLocalTasksByEndpoint groups the active tasks once per presence
// report. Look up only their frozen bindings. The history can be large
// and renamed agents may now point to a different endpoint.
func (s *Store) ActiveLocalTasksByEndpoint() (map[string][]LocalModelTaskRef, error) {
	active := make(map[string]LocalModelTaskRef)
	var ids []string
	collect := func(project *Store) error {
		rows, err := project.db.Query(`SELECT id,title,state FROM tasks
 WHERE state IN ('queued','running') AND provider='local' AND remote_broker IS NULL`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t LocalModelTaskRef
			if err := rows.Scan(&t.TaskID, &t.Title, &t.Status); err != nil {
				return err
			}
			active[t.TaskID] = t
			ids = append(ids, t.TaskID)
		}
		return rows.Err()
	}
	if s.split != nil {
		if err := s.eachProjectStore(collect); err != nil {
			return nil, err
		}
	} else if err := collect(s); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}

	// A missing or damaged binding cannot prove that a model is idle.
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT task_id,agent_id,snapshot_json FROM task_local_snapshots
 WHERE task_id IN (SELECT value FROM json_each(?)) ORDER BY created_at,task_id`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string][]LocalModelTaskRef)
	for rows.Next() {
		var id, agent, body string
		if err := rows.Scan(&id, &agent, &body); err != nil {
			return nil, err
		}
		snap, err := decodeLocalTaskBinding(agent, body)
		if err != nil {
			return nil, err
		}
		t := active[id]
		t.AgentID = agent
		result[snap.Endpoint.ID] = append(result[snap.Endpoint.ID], t)
		delete(active, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(active) != 0 {
		return nil, fmt.Errorf("%w: missing local task snapshot", ErrRejected)
	}
	return result, nil
}

func (s *Store) ActiveTasksForLocalEndpoint(endpointID string) ([]LocalModelTaskRef, error) {
	endpointID = strings.TrimSpace(endpointID)
	if endpointID == "" {
		return nil, nil
	}
	tasks, err := s.ActiveLocalTasksByEndpoint()
	return tasks[endpointID], err
}

// SaveTaskTelemetry stores the latest live per-session telemetry for one task.
func (s *Store) SaveTaskTelemetry(taskID string, t *localagent.TaskTelemetry) error {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || t == nil {
		return nil
	}
	st, err := s.storeForTask(taskID)
	if err != nil {
		return err
	}
	return saveTaskTelemetry(st.db, taskID, t)
}

func saveTaskTelemetry(q interface {
	Exec(string, ...any) (sql.Result, error)
}, taskID string, t *localagent.TaskTelemetry) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = q.Exec(`
		INSERT INTO task_local_telemetry (task_id, telemetry_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(task_id) DO UPDATE SET
			telemetry_json = excluded.telemetry_json,
			updated_at = excluded.updated_at
	`, taskID, string(raw), now())
	return err
}

// TaskTelemetry returns the stored per-session telemetry for one task, if any.
func (s *Store) TaskTelemetry(taskID string) (*localagent.TaskTelemetry, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, nil
	}
	st, err := s.storeForTask(taskID)
	if err != nil {
		return nil, err
	}
	var raw string
	err = st.db.QueryRow(`SELECT telemetry_json FROM task_local_telemetry WHERE task_id = ?`, taskID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t localagent.TaskTelemetry
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return nil, nil
	}
	return &t, nil
}

// RecordReportedLevels fills an unconfigured endpoint only while its exact
// engine instance is still current. An edit or a reload wins the race.
func (s *Store) RecordReportedLevels(ep localagent.EndpointConfig, baseURL, levels string) error {
	levels, err := localagent.NormalizeReasoningLevels(levels)
	if err != nil || levels == "" {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		result, err := tx.Exec(`UPDATE local_endpoints SET reasoning_levels=?,updated_at=?
		WHERE id=? AND mode=? AND engine=? AND model_path=? AND base_url=? AND reasoning_levels=''`,
			levels, now(), ep.ID, localagent.EndpointModeManaged, ep.Engine, ep.ModelPath, baseURL)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return repairLocalProviderModels(tx)
	})
}
