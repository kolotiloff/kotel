package core

import "database/sql"

// Keep the column order stable for old stores. The queue and the activated
// generation share these declarations, but store them in different files.
type schemaColumn struct{ table, name, definition string }

var computerColumns = []schemaColumn{
	{"net_agent_installs", "is_update", "INTEGER NOT NULL DEFAULT 0"},
	{"net_agent_installs", "previous_version", "TEXT NOT NULL DEFAULT ''"},
	{"net_agent_installs", "stage", "TEXT NOT NULL DEFAULT ''"},
	{"net_agent_install_requests", "is_update", "INTEGER NOT NULL DEFAULT 0"},
	{"local_agents", "harness", "TEXT NOT NULL DEFAULT ''"},
	{"local_agents", "reasoning_effort", "TEXT NOT NULL DEFAULT ''"},
	{"local_agents", "disabled", "INTEGER NOT NULL DEFAULT 0"},
	{"local_agents", "checks", "TEXT NOT NULL DEFAULT ''"},
	{"local_agents", "step_limit_set", "INTEGER NOT NULL DEFAULT 0"},
	{"local_endpoints", "reasoning_levels", "TEXT NOT NULL DEFAULT ''"},
	{"local_endpoints", "mode", "TEXT NOT NULL DEFAULT 'remote'"},
	{"local_endpoints", "model_path", "TEXT NOT NULL DEFAULT ''"},
	{"local_endpoints", "engine_path", "TEXT NOT NULL DEFAULT ''"},
	{"local_endpoints", "extra_args", "TEXT NOT NULL DEFAULT ''"},
	{"local_endpoints", "effort_presets_json", "TEXT NOT NULL DEFAULT ''"},
	{"local_endpoints", "share_scope", "TEXT NOT NULL DEFAULT ''"},
	{"local_endpoints", "auto_load_blocked", "INTEGER NOT NULL DEFAULT 0"},
	{"local_endpoints", "load_policy", "TEXT NOT NULL DEFAULT 'on_demand'"},
	{"local_endpoints", "idle_minutes", "INTEGER NOT NULL DEFAULT 5"},
}

var queueColumns = []schemaColumn{
	{"sessions", "cli_path", "TEXT"},
	{"sessions", "workspace", "TEXT"},
	{"verifications", "provider_ok", "INTEGER NOT NULL DEFAULT 0"},
	{"sessions", "start_mode", "TEXT NOT NULL DEFAULT 'resume'"},
	{"replies", "held", "INTEGER NOT NULL DEFAULT 0"},
	{"coordinator_connections", "client", "TEXT"},
	// The process serving the active coordinator chat, so a takeover can
	// tell a chat that is still running from one that is gone.
	{"coordinator_chats", "pid", "INTEGER NOT NULL DEFAULT 0"},
	{"coordinator_chats", "start_token", "TEXT NOT NULL DEFAULT ''"},
	{"coordinator_chats", "boot_id", "TEXT NOT NULL DEFAULT ''"},
	{"task_runs", "launched_at", "TEXT"},
	{"task_run_items", "description", "TEXT NOT NULL DEFAULT ''"},
	{"remote_task_items", "description", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "model", "TEXT"},
	{"tasks", "sender_agent", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "sender_model", "TEXT NOT NULL DEFAULT ''"},
	{"task_runs", "sender_agent", "TEXT NOT NULL DEFAULT ''"},
	{"task_runs", "sender_model", "TEXT NOT NULL DEFAULT ''"},
	{"task_events", "sender_agent", "TEXT NOT NULL DEFAULT ''"},
	{"task_events", "sender_model", "TEXT NOT NULL DEFAULT ''"},
	{"task_owner_notes", "sender_agent", "TEXT NOT NULL DEFAULT ''"},
	{"task_owner_notes", "sender_model", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "ran_model", "TEXT"},
	{"computer_agents", "models", "TEXT NOT NULL DEFAULT ''"},
	{"computer_agents", "limit_state", "TEXT NOT NULL DEFAULT ''"},
	{"computer_agents", "full_access", "INTEGER NOT NULL DEFAULT 0"},
	{"computer_agents", "paused", "INTEGER NOT NULL DEFAULT 0"},
	{"projects", "removed_at", "TEXT"},
	{"tasks", "full_access", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "failure_reason", "TEXT"},
	{"tasks", "failure_reset", "TEXT"},
	{"tasks", "usage_seen", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "usage_input", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "usage_cached", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "usage_cache_write", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "usage_output", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "usage_cost", "REAL"},
	{"tasks", "remote_duration_ms", "INTEGER"},
	{"requests", "in_reply_to", "TEXT"},
	{"projects", "worker_rules", "TEXT NOT NULL DEFAULT ''"},
	{"projects", "title", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "rules", "TEXT NOT NULL DEFAULT ''"},
	{"task_runs", "op_id", "TEXT"},
	{"requests", "hops", "INTEGER NOT NULL DEFAULT 0"},
	{"net_peers", "ready", "TEXT NOT NULL DEFAULT ''"},
	{"net_peers", "usage", "TEXT NOT NULL DEFAULT ''"},
	{"net_peers", "missing_since", "TEXT NOT NULL DEFAULT ''"},
	{"net_peers", "version", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "resource", "TEXT NOT NULL DEFAULT ''"},
	{"task_owner_notes", "author", "TEXT NOT NULL DEFAULT 'owner'"},
	{"tasks", "hidden_at", "TEXT"},
	{"net_peers", "computer", "TEXT NOT NULL DEFAULT ''"},
	{"net_peers", "outbox", "TEXT NOT NULL DEFAULT ''"},
	{"net_peers", "workers", "TEXT NOT NULL DEFAULT ''"},
	{"net_peers", "contact_age", "INTEGER"},
	{"net_peers", "update_pending", "INTEGER NOT NULL DEFAULT 0"},
	{"net_updates", "project", "TEXT NOT NULL DEFAULT ''"},
	{"net_update_requests", "project", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "remote_computer", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "origin_computer", "TEXT NOT NULL DEFAULT ''"},
	{"task_runs", "output_at", "TEXT"},
	{"task_runs", "final_at", "TEXT"},
	{"task_runs", "processes", "TEXT"},
	{"task_runs", "processes_at", "TEXT"},
	{"task_runs", "live_tokens", "INTEGER"},
	{"tasks", "remote_broker", "TEXT"},
	{"tasks", "remote_peer", "TEXT"},
	{"tasks", "remote_task", "TEXT"},
	{"tasks", "origin_broker", "TEXT"},
	{"tasks", "origin_peer", "TEXT"},
	{"tasks", "origin_task", "TEXT"},
	// T-126: the other computer's name when the task was sent, kept for
	// when that computer is no longer in the network.
	{"tasks", "remote_name", "TEXT"},
	// When a remark went into an export (owner, 2026-11-16).
	{"feedback", "exported_at", "TEXT NOT NULL DEFAULT ''"},
}

var projectColumns = []schemaColumn{
	{"tasks", "remote_active_duration_ms", "INTEGER"},
	{"tasks", "remote_active_started_at", "TEXT"},
	{"tasks", "remote_active_run_ordinal", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "remote_live_tokens", "INTEGER"},
	{"tasks", "requested_access", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "context_snapshot", "TEXT"},
	{"tasks", "remote_live_ordinal", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "origin_title_version", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "archive_state", "TEXT NOT NULL DEFAULT ''"},
	{"tasks", "archive_version", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "sidebar_until", "INTEGER NOT NULL DEFAULT 0"},
	{"task_events", "report_file_changes", "TEXT NOT NULL DEFAULT ''"},
	{"task_events", "run_duration_ms", "INTEGER"},
	{"tasks", "soft_budget_min", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "soft_budget_tokens", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "hard_budget_min", "INTEGER NOT NULL DEFAULT 0"},
	{"tasks", "hard_budget_tokens", "INTEGER NOT NULL DEFAULT 0"},
	{"task_runs", "local_steer", "INTEGER NOT NULL DEFAULT 0"},
	{"task_owner_notes", "local_steer", "INTEGER NOT NULL DEFAULT 0"},
}

var setupColumns = []schemaColumn{
	{"codex_setups", "session_key", "TEXT REFERENCES sessions(key)"},
	{"codex_setups", "recovery_fingerprint", "TEXT"},
	{"codex_setups", "recovery_reservation", "TEXT"},
}

// Read each table once per inspection. All identifiers and definitions
// are fixed in this file. Finish the reads before altering any table.
func missingColumns(db querier, groups ...[]schemaColumn) ([]schemaColumn, error) {
	known := make(map[string]map[string]bool)
	var missing []schemaColumn
	for _, group := range groups {
		for _, c := range group {
			names := known[c.table]
			if names == nil {
				names = make(map[string]bool)
				rows, err := db.Query("SELECT name FROM pragma_table_info(?)", c.table)
				if err != nil {
					return nil, err
				}
				for rows.Next() {
					var name string
					if err := rows.Scan(&name); err != nil {
						rows.Close()
						return nil, err
					}
					names[name] = true
				}
				if err := rows.Err(); err != nil {
					return nil, err
				}
				known[c.table] = names
			}
			if !names[c.name] {
				missing = append(missing, c)
			}
		}
	}
	return missing, nil
}

func addMissingColumns(tx *sql.Tx, groups ...[]schemaColumn) error {
	missing, err := missingColumns(tx, groups...)
	if err != nil {
		return err
	}
	for _, c := range missing {
		if _, err := tx.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.name + " " + c.definition); err != nil {
			return err
		}
	}
	return nil
}

// The window and worker open the same project independently. Current
// projects need no write lock. Recheck under BEGIN IMMEDIATE on upgrades.
func ensureProjectColumns(db *sql.DB) error {
	missing, err := missingColumns(db, projectColumns)
	if err != nil || len(missing) == 0 {
		return err
	}
	return (&Store{db: db}).tx(func(tx *sql.Tx) error { return addMissingColumns(tx, projectColumns) })
}

func upgradeQueue(tx *sql.Tx) error {
	if err := checkSchemaVersion(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);` + schema +
		transcriptPageSchema +
		streamSchema +
		streamRecoverySchema +
		uiOutboxSchema +
		codexSetupSchema +
		taskSchema +
		localAgentsSchema +
		taskRunItemsSchema +
		taskOutputSchema +
		networkSchema +
		netTasksSchema +
		taskEditRequestsSchema +
		taskEditReceiptsSchema +
		taskSharedNotesSchema +
		netLogsSchema +
		netAgentVersionsSchema +
		netAgentInstallsSchema +
		netUpdatesSchema +
		feedbackSchema +
		taskImagesSchema +
		taskAttachmentsSchema +
		messageAttachmentsSchema +
		taskArchiveSchema +
		machineHoldsSchema); err != nil {
		return err
	}
	if err := addMissingColumns(tx, computerColumns, queueColumns, projectColumns, setupColumns); err != nil {
		return err
	}
	for _, step := range []func(*sql.Tx) error{repairLocalProviderModels, fillDefaultModels, refreshDefaultModels, ensureUpdateCancellation, installWindowChangesTx} {
		if err := step(tx); err != nil {
			return err
		}
	}
	// Older queues receive these columns above. Single-file queues look
	// up mirrors and agent totals per window read, and compare both routes
	// per peer even when the network has not changed.
	if _, err := tx.Exec(`CREATE INDEX IF NOT EXISTS tasks_origin ON tasks(origin_broker,origin_peer,origin_task,project)
 WHERE origin_peer IS NOT NULL;
 CREATE INDEX IF NOT EXISTS tasks_agent_state ON tasks(computer,provider,state,finished_at);
 CREATE INDEX IF NOT EXISTS tasks_agent_day ON tasks(computer,provider,created_at);
 CREATE INDEX IF NOT EXISTS tasks_remote_route ON tasks(remote_computer,remote_broker,remote_peer);
 CREATE INDEX IF NOT EXISTS tasks_incoming_route ON tasks(origin_computer,origin_broker,origin_peer);
 CREATE INDEX IF NOT EXISTS tasks_window_history ON tasks(project,created_at)
 WHERE hidden_at IS NULL AND state IN ` + finishedWindowStates + `;
 CREATE INDEX IF NOT EXISTS tasks_window_active ON tasks(project,created_at)
 WHERE hidden_at IS NULL AND state NOT IN ` + finishedWindowStates); err != nil {
		return err
	}
	return recordSchemaVersion(tx)
}
