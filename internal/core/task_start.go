package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// StartTaskRequest is one start_task call. OpID makes it idempotent: a
// repeated call with the same OpID returns the same task and launches nothing
// new; the same OpID with different arguments is refused (D-022).
type StartTaskRequest struct {
	Harness                                           string // Optional OpenAI API override for this task only.
	apiSource, apiFrom, apiRoute, apiTask, apiHarness string
	RequireSand3D                                     bool
	AgentComputer                                     string
	Project, OpID, Computer, Provider, Title, Text    string
	// Access is empty for the executor default, standard, or full within its policy.
	Access string
	// Sender metadata describe the assigning chat, independently of the worker.
	SenderAgent, SenderModel string
	// ByOwner starts a direct conversation from the window.
	ByOwner bool
	// remoteCoordinator is set only by admission of an explicit network start.
	remoteCoordinator bool
	teamCheckout      string
	// Model is the worker's model; empty means the CLI's own default.
	Model string
	// Rules are the project's worker rules of the computer that started the
	// task (T-050). StartTask fills them; they travel with a remote task.
	Rules string
	// Lock explicitly names a shared resource (T-072): a task with a
	// lock does not launch while an earlier open task with the same lock
	// runs on the same computer. Empty means no lock.
	Lock        string
	Attachments []TaskAttachment
}

// MessageSender identifies the coordinator chat that wrote one task message.
type MessageSender struct {
	Agent, Model string
	Computer     string
}

func coordinatorSender(by string, senders []MessageSender) MessageSender {
	if by != AudienceCoordinator || len(senders) == 0 {
		return MessageSender{}
	}
	agent, model := taskSender(senders[0].Agent, senders[0].Model)
	return MessageSender{Agent: agent, Model: model}
}

func taskSender(agent, model string) (string, string) {
	if !TaskProviders[agent] {
		return "", ""
	}
	return agent, clip(strings.Join(strings.Fields(model), " "), 80)
}

func startTaskSender(r StartTaskRequest) (string, string) {
	if r.ByOwner {
		return AudienceOwner, ""
	}
	return taskSender(r.SenderAgent, r.SenderModel)
}

// ValidTaskModel accepts a CLI model ID or an explicit Messenger effort selection.
func ValidTaskModel(name string) bool { _, _, err := modelcatalog.Split(name); return err == nil }

// StartTask records a task and its first run's launch intent in one
// transaction, before anything is launched. The task runs in the project's
// folder on the chosen computer; a computer without a folder for the project,
// or without the agent, refuses it. A task for another computer of the
// network is sent to it (network.go). It returns the task ID and whether it
// was newly created.
func (s *Store) StartTask(r StartTaskRequest) (string, bool, error) {
	if s.split != nil {
		return startSplitTask(context.Background(), s.db, s.split.open, r)
	}
	r, err := normalizeStartTask(r)
	if err != nil {
		return "", false, err
	}
	var id string
	var created bool
	err = s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		if r.apiSource == computer {
			r.apiSource = localagent.OpenAISelf
		}
		if r.Computer == "" {
			r.Computer = computer
		}
		id, err = existingStartTask(tx, tx, r)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		r.Rules, err = startProjectRules(tx, r.Project)
		if err != nil {
			return err
		}
		if teamProjectTarget(r.Computer) {
			id, err = recordTeamProject(tx, tx, r, computer)
		} else if r.Computer != computer {
			id, err = startRemoteTask(tx, r)
		} else {
			id, err = startLocalTask(tx, r, computer, nil, false)
		}
		created = err == nil
		return err
	})
	return id, created, err
}

func ValidTaskAccess(access string) bool {
	return access == "" || access == "standard" || access == "full"
}

func normalizeStartTask(r StartTaskRequest) (StartTaskRequest, error) {
	// "openai" is an explicit paid choice. Keep the stored provider for
	// compatibility with existing task snapshots and continuation code.
	if r.Harness != "" && (r.Provider != "openai" || !localagent.ValidAPIHarness(r.Harness)) {
		return r, fmt.Errorf("%w: выберите доступный Harness для OpenAI API", ErrRejected)
	}
	if r.Provider == "openai" {
		if strings.HasPrefix(r.Computer, "team-") || teamProjectTarget(r.Computer) || isChatCoordinatorRequest(r.Text) || r.Model == "" {
			return r, ErrRejected
		}
		r.apiSource = r.AgentComputer
		if r.apiSource == "" {
			r.apiSource = r.Computer
		}
		if r.apiSource == "" || r.apiSource == "local" {
			r.apiSource = localagent.OpenAISelf
		} else if !netRef.MatchString(r.apiSource) || r.apiSource == localagent.OpenAISelf || teamProjectTarget(r.apiSource) || strings.HasPrefix(r.apiSource, "team-") {
			return r, ErrRejected
		}
		r.Provider, r.AgentComputer = "codex", ""
	}
	if r.RequireSand3D && (!r.ByOwner || r.Provider != "local" || r.AgentComputer != "" || r.Model == "" || strings.HasPrefix(r.Computer, "team-") || isChatCoordinatorRequest(r.Text)) {
		return r, ErrRejected
	}
	if !ValidTaskAccess(r.Access) {
		return r, fmt.Errorf("%w: invalid task access", ErrRejected)
	}
	r.Text = strings.TrimSpace(r.Text)
	if r.OpID == "" || len(r.OpID) > 128 || r.Text == "" || utf8.RuneCountInString(r.Text) > MaxTaskText {
		return r, fmt.Errorf("%w: start_task needs an operation id and a task text of 1..%d characters", ErrRejected, MaxTaskText)
	}
	if !TaskProviders[r.Provider] {
		return r, fmt.Errorf("%w: unsupported agent %q", ErrRejected, r.Provider)
	}
	r.Model = strings.TrimSpace(r.Model)
	if r.Provider == "local" {
		if _, _, err := modelcatalog.Resolve(r.Provider, r.Model); err != nil {
			return r, fmt.Errorf("%w: model must be a CLI ID or a selection such as gpt-6-astra[effort=high]", ErrRejected)
		}
	} else if !ValidTaskModel(r.Model) {
		return r, fmt.Errorf("%w: model must be a CLI ID or a selection such as gpt-6-astra[effort=high]", ErrRejected)
	}
	lock, ok := normalizeLock(r.Lock)
	if !ok {
		return r, fmt.Errorf("%w: lock must be a short one-line resource name (at most %d characters)", ErrRejected, MaxTaskLock)
	}
	r.Lock = lock
	var err error
	if r.Attachments, err = normalizeTaskAttachments(r.Attachments); err != nil {
		return r, err
	}
	return r, nil
}

func existingStartTask(tx, common *sql.Tx, r StartTaskRequest) (string, error) {
	var id string
	var old struct{ computer, provider, title, text, model, lock, sender, access, cli string }
	err := tx.QueryRow(`SELECT id,computer,provider,title,text,COALESCE(model,''),resource,COALESCE(sender_agent,''),requested_access,cli_path FROM tasks WHERE project=? AND op_id=?`, r.Project, r.OpID).Scan(&id, &old.computer, &old.provider, &old.title, &old.text, &old.model, &old.lock, &old.sender, &old.access, &old.cli)
	if err != nil {
		return id, err
	}
	stored := Task{Provider: old.provider, CLI: old.cli}
	if peer := stored.TeamProject(); peer != "" {
		old.computer = peer
	}
	if stored.OpenAIHost() != r.apiSource || stored.AgentHost() != r.AgentComputer || old.access != r.Access || old.computer != r.Computer || old.provider != r.Provider || old.text != r.Text || old.title != taskTitle(r.Title, r.Text) || old.model != r.Model || old.lock != r.Lock || (old.sender == AudienceOwner) != r.ByOwner {
		return id, fmt.Errorf("%w: this operation id was used for a different task", ErrRejected)
	}
	if r.Harness != "" {
		// Sender-side remote tasks keep the selected harness in the binding.
		// Local tasks freeze it in the snapshot in the common store.
		var selected string
		if strings.Count(old.cli, "/") == 2 {
			selected = old.cli[strings.LastIndex(old.cli, "/")+1:]
		} else {
			if err := common.QueryRow("SELECT json_extract(snapshot_json,'$.agent.harness') FROM task_local_snapshots WHERE task_id=?", id).Scan(&selected); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return id, fmt.Errorf("%w: missing API task snapshot", ErrRejected)
				}
				return id, err
			}
		}
		if selected != r.Harness {
			return id, fmt.Errorf("%w: this operation id was used with a different harness", ErrRejected)
		}
	}
	files, err := getTaskAttachments(tx, id)
	if err != nil {
		return id, err
	}
	if !sameTaskAttachments(files, r.Attachments) {
		return id, fmt.Errorf("%w: this operation id was used with different attachments", ErrRejected)
	}
	return id, nil
}

func startProjectRules(tx *sql.Tx, project string) (string, error) {
	var rules string
	err := tx.QueryRow(`SELECT worker_rules FROM projects WHERE name=? AND removed_at IS NULL`, project).Scan(&rules)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("%w: unknown project", ErrRejected)
	}
	return rules, err
}

// startLocalTask records a task of this computer and its first run's launch
// intent. origin is set for a task another computer started (T-037).
func startLocalTask(tx *sql.Tx, r StartTaskRequest, computer string, origin *netLink, coordinatorModel bool) (string, error) {
	if r.teamCheckout != "" {
		if err := refuseBusyCheckout(tx, r.teamCheckout); err != nil {
			return "", err
		}
	}
	setup, err := prepareLocalTask(tx, r, computer, origin != nil, coordinatorModel)
	if err != nil {
		return "", err
	}
	return recordLocalTask(tx, tx, r, computer, origin, setup)
}

type localTaskConfig struct {
	folder     string
	agent      ComputerAgent
	fullAccess bool
	localSnap  *localagent.TaskSnapshot
}

func prepareLocalTask(tx *sql.Tx, r StartTaskRequest, computer string, fromNetwork, coordinatorModel bool) (localTaskConfig, error) {
	var cfg localTaskConfig
	if err := tx.QueryRow(`SELECT folder FROM project_folders WHERE project=? AND computer=?`, r.Project, computer).Scan(&cfg.folder); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return cfg, fmt.Errorf("%w: this computer has no folder for the project; the owner chooses it in the window", ErrRejected)
		}
		return cfg, err
	}
	if r.teamCheckout != "" && cfg.folder != r.teamCheckout {
		return cfg, fmt.Errorf("%w: team checkout changed", ErrRejected)
	}
	if info, err := os.Stat(cfg.folder); err != nil || !info.IsDir() {
		return cfg, fmt.Errorf("%w: the project folder is missing on this computer", ErrRejected)
	}
	if pending, err := hasPendingUpdate(tx); err != nil {
		return cfg, err
	} else if pending {
		return cfg, fmt.Errorf("%w: this computer is waiting to install a Kotel update and takes no new tasks", ErrRejected)
	}
	if r.AgentComputer != "" {
		return workspaceAgent(tx, r, computer, cfg, fromNetwork)
	}
	if r.apiFrom != "" || r.apiSource != "" {
		if r.Provider != "codex" || r.teamCheckout != "" {
			return cfg, ErrRejected
		}
		cfg.agent = ComputerAgent{Provider: "codex", Profile: adapters.ProfileWorker}
		if err := bindOpenAI(tx, r, &cfg, fromNetwork); err != nil {
			return cfg, err
		}
		cfg.fullAccess = r.Access != "standard"
		if cfg.fullAccess && fromNetwork {
			allow, e := netFullAccess(tx)
			if e != nil {
				return cfg, e
			}
			cfg.fullAccess = allow
		}
		if !cfg.fullAccess && cfg.localSnap.Agent.Harness != "kotel" {
			return cfg, fmt.Errorf("%w: для ограниченного доступа выберите Kotel Harness", ErrRejected)
		}
		return cfg, nil
	}
	var models string
	var fullAccess int
	var paused int
	if err := tx.QueryRow(`SELECT cli_path,environment,profile,models,full_access,paused FROM computer_agents WHERE computer=? AND provider=?`, computer, r.Provider).Scan(&cfg.agent.CLI, &cfg.agent.Environment, &cfg.agent.Profile, &models, &fullAccess, &paused); err != nil {
		if errors.Is(err, sql.ErrNoRows) && r.Provider == "local" && strings.HasPrefix(r.Model, "la-run-net-") {
			// Only a verified task-only network choice may run without a
			// local registration. Honor a task-specific restriction.
			id, effort := localagent.ParseAgentEffortSelector(r.Model)
			snap, e := networkSnapshot(tx, id, effort)
			if e != nil {
				return cfg, e
			}
			if snap.Agent.Harness != "kotel" || r.RequireSand3D && !localagent.IsDustModel(snap.EffectiveModel()) {
				return cfg, ErrRejected
			}
			cfg.agent = ComputerAgent{Provider: "local", CLI: "local-worker", Profile: adapters.ProfileWorker}
			cfg.localSnap = &snap
			cfg.fullAccess = r.Access != "standard"
			if fromNetwork && cfg.fullAccess {
				cfg.fullAccess, e = netFullAccess(tx)
			}
			return cfg, e
		}
		if errors.Is(err, sql.ErrNoRows) {
			return cfg, fmt.Errorf("%w: agent %s is not set up on this computer", ErrRejected, adapters.ProviderTitle(r.Provider))
		}
		return cfg, err
	}
	if paused != 0 {
		return cfg, errAgentPaused(r.Provider)
	}
	if link := agentLinkFor(r.Provider, cfg.agent.CLI); link != "" {
		cfg.agent.CLI = link
		if _, err := tx.Exec(`UPDATE computer_agents SET cli_path=? WHERE computer=? AND provider=?`, link, computer, r.Provider); err != nil {
			return cfg, err
		}
	}
	if IsAgentCLI(r.Provider) && platform.ExecutablePath(cfg.agent.CLI) == "" {
		return cfg, fmt.Errorf("%w: the registered %s program is unavailable on this computer", ErrRejected, adapters.ProviderTitle(r.Provider))
	}
	if r.teamCheckout != "" {
		cfg.agent.Profile = "messenger-only"
	}
	if r.Provider == "local" {
		snap, err := buildLocalSnapshotTx(tx, r.Model)
		if err != nil {
			return cfg, err
		}
		if r.RequireSand3D && (snap.Agent.Harness != "" && snap.Agent.Harness != "kotel" || !localagent.IsDustModel(snap.EffectiveModel())) {
			return cfg, fmt.Errorf("%w: выберите модель Dust и встроенный Harness заново", ErrRejected)
		}
		cfg.localSnap = &snap

	}
	if cfg.localSnap == nil && coordinatorModel {
		if _, _, err := modelcatalog.Resolve(r.Provider, r.Model); err != nil {
			return cfg, fmt.Errorf("%w: %v", ErrRejected, err)
		}
	} else if cfg.localSnap == nil {
		if err := modelAllowed(r.Provider, r.Model, splitModels(models)); err != nil {
			return cfg, err
		}
	}
	cfg.fullAccess = fullAccess != 0 && r.Access != "standard"
	if cfg.fullAccess && fromNetwork {
		// Network tasks also need the owner's explicit permission (T-094).
		on, err := netFullAccess(tx)
		if err != nil {
			return cfg, err
		}
		cfg.fullAccess = on
	}
	return cfg, nil
}

func recordLocalTask(tx *sql.Tx, snapshotTx *sql.Tx, r StartTaskRequest, computer string, origin *netLink, cfg localTaskConfig) (string, error) {
	id, err := randomID()
	if err != nil {
		return "", err
	}
	id = "task-" + id[:16]
	var session sql.NullString
	if r.Provider == "claude" {
		// Claude takes a caller-chosen ID, recorded before launch. Codex and
		// Cursor issue their own; it is bound once from the first run's events.
		uuid, err := NewSessionUUID()
		if err != nil {
			return "", err
		}
		session = sql.NullString{String: uuid, Valid: true}
	}
	at := now()
	sender, senderModel := startTaskSender(r)
	if _, err := tx.Exec(`INSERT INTO tasks(id,project,op_id,computer,provider,cli_path,environment,profile,folder,title,text,state,session_id,created_at,updated_at,model,sender_agent,sender_model,requested_access) VALUES (?,?,?,?,?,?,?,?,?,?,?,'running',?,?,?,?,?,?,?)`,
		id, r.Project, r.OpID, computer, r.Provider, cfg.agent.CLI, cfg.agent.Environment, cfg.agent.Profile, cfg.folder, taskTitle(r.Title, r.Text), r.Text, nullString(session), at, at, r.Model, sender, senderModel, r.Access); err != nil {
		return "", err
	}
	if cfg.fullAccess {
		if _, err := tx.Exec(`UPDATE tasks SET full_access=1 WHERE id=?`, id); err != nil {
			return "", err
		}
	}
	if cfg.localSnap != nil {
		if r.apiSource != "" && r.apiSource != localagent.OpenAISelf {
			cfg.localSnap.Endpoint.ID += "-proof-" + id
			cfg.localSnap.Agent.EndpointID = cfg.localSnap.Endpoint.ID
		}
		if err := saveTaskLocalSnapshotTx(snapshotTx, id, *cfg.localSnap); err != nil {
			return "", err
		}
	}
	if r.Rules != "" {
		if _, err := tx.Exec(`UPDATE tasks SET rules=? WHERE id=?`, r.Rules, id); err != nil {
			return "", err
		}
	}
	if r.Lock != "" {
		if _, err := tx.Exec(`UPDATE tasks SET resource=? WHERE id=?`, r.Lock, id); err != nil {
			return "", err
		}
	}
	if origin != nil {
		if _, err := tx.Exec(`UPDATE tasks SET origin_broker=?,origin_peer=?,origin_task=? WHERE id=?`, origin.broker, origin.peer, origin.task, id); err != nil {
			return "", err
		}
	}
	if err := putTaskAttachments(tx, id, r.Attachments); err != nil {
		return "", err
	}
	if err := insertTaskRun(tx, id, 1, "start", r.Text); err != nil {
		return "", err
	}
	if r.ByOwner && (origin == nil || r.remoteCoordinator) {
		if err := enableChatCoordinator(tx, r.Project, id, r.Text); err != nil {
			return "", err
		}
	}
	return id, insertTaskEvent(tx, r.Project, id, AudienceLog, "started", taskTitle(r.Title, r.Text), "")
}

func insertTaskRun(tx *sql.Tx, task string, ordinal int, kind, input string, senders ...MessageSender) error {
	id, err := randomID()
	if err != nil {
		return err
	}
	receipt, err := randomID()
	if err != nil {
		return err
	}
	run := "run-" + id[:16]
	sender := coordinatorSender(AudienceCoordinator, senders)
	if kind == "continue" && len(senders) > 0 && senders[0].Agent == AudienceOwner {
		sender = MessageSender{Agent: AudienceOwner}
	}
	if _, err = tx.Exec(`INSERT INTO task_runs(id,task_id,ordinal,kind,input,receipt,state,created_at,sender_agent,sender_model) VALUES (?,?,?,?,?,?,'intent',?,?,?)`, run, task, ordinal, kind, input, receipt, now(), sender.Agent, sender.Model); err != nil {
		return err
	}
	// An automatic continuation takes one message from the queue. Answers
	// and explicit continuations still take the pending context with them.
	if ordinal > 1 {
		if _, err := tx.Exec(`UPDATE task_owner_notes SET state='pending',run_id=NULL WHERE task_id=? AND state='steer_requested'`, task); err != nil {
			return err
		}
		var note string
		if kind == "note" {
			if err := tx.QueryRow(`SELECT id FROM task_owner_notes
 WHERE task_id=? AND state='pending' ORDER BY rowid LIMIT 1`, task).Scan(&note); err != nil {
				return err
			}
		}
		if err := notifyPendingOwnerNotes(tx, task, "delivered", note); err != nil {
			return err
		}
		notes, err := tx.Exec(`UPDATE task_owner_notes SET run_id=?, state=CASE
 WHEN EXISTS(SELECT 1 FROM task_shared_notes WHERE operation=task_owner_notes.op_id) THEN 'sent'
 ELSE 'delivered' END WHERE task_id=? AND state='pending' AND (?='' OR id=?)`, run, task, note, note)
		if err != nil {
			return err
		}
		changed, err := notes.RowsAffected()
		if err != nil || changed == 0 {
			return err
		}
		return enableChatCoordinatorFromNotes(tx, task, run)
	}
	return err
}
