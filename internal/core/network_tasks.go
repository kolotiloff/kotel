package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// startRemoteTask records a task for another computer of the network and
// queues its start. Nothing runs here.
func startRemoteTask(tx *sql.Tx, r StartTaskRequest) (string, error) {
	cfg, err := prepareRemoteTask(tx, r)
	if err != nil {
		return "", err
	}
	self, err := localComputer(tx)
	if err != nil {
		return "", err
	}
	return recordRemoteTask(tx, r, self, cfg)
}

type remoteTaskConfig struct {
	apiRoute, apiHarness, apiComputer string
	broker                            string
	peer                              NetPeer
	centralModels                     bool
	sand3D                            bool
}

// These two preflight failures occur before writing a task, note or outbox
// entry. A coordinator may wait for fresh presence before checking again.
var (
	ErrNotePeerStale = fmt.Errorf("%w: no contact with the computer that runs this task; the note was not sent", ErrRejected)
	ErrAPIPeerStale  = fmt.Errorf("%w: устарели данные компьютера проекта о поддержке OpenAI API и выбранного Harness", ErrRejected)
)

func prepareRemoteTask(tx *sql.Tx, r StartTaskRequest) (remoteTaskConfig, error) {
	var cfg remoteTaskConfig
	if strings.HasPrefix(r.Computer, "team-") {
		if r.AgentComputer != "" {
			return cfg, ErrRejected
		}
		return teamTarget(tx, r)
	}
	broker, err := metaValue(tx, "net_broker")
	if err != nil {
		return cfg, err
	}
	if broker == "" {
		return cfg, fmt.Errorf("%w: this computer is in no network; computer must be this computer's id from list_agents", ErrRejected)
	}
	peer, ok, err := netPeer(tx, r.Computer)
	if err != nil {
		return cfg, err
	}
	if !ok {
		return cfg, fmt.Errorf("%w: unknown computer %q; list_agents shows the computers of the network", ErrRejected, r.Computer)
	}
	split := r.AgentComputer != ""
	if split {
		if peer.UpdatePending || peer.Ready == nil || !peer.Ready.WorkspaceTools || cloudaccess.Native(r.Provider) && !peer.Ready.NativeTools || !peer.Ready.Accept || peer.Ready.LauncherDisabled || peer.Age < 0 || peer.Age > PeerFresh || peer.Reconnecting || r.Computer == r.AgentComputer || !IsAgentCLI(r.Provider) || r.Model == "" || isChatCoordinatorRequest(r.Text) {
			return cfg, fmt.Errorf("%w: компьютер проекта не поддерживает выбранного сетевого агента", ErrRejected)
		}
		me, err := metaValue(tx, "net_self")
		if err != nil {
			return cfg, err
		}
		if r.AgentComputer == me {
			if !cloudaccess.Workspace(r.Provider, false) {
				return cfg, ErrRejected
			}
			grant, err := personalAgentAllowed(tx, r.Provider)
			if err != nil || !grant {
				return cfg, ErrRejected
			}
		} else {
			if _, _, err = remoteAgentHost(tx, r); err != nil {
				return cfg, err
			}
		}
	}
	has := split || r.apiSource != ""
	for _, a := range peer.Agents {
		has = has || a.Agent == r.Provider
	}
	if !has {
		return cfg, fmt.Errorf("%w: agent %s is not set up on %s", ErrRejected, adapters.ProviderTitle(r.Provider), peer.Name)
	}
	if r.ByOwner && isChatCoordinatorRequest(r.Text) && !peerReadsChatCoordinator(peer.Version) {
		return cfg, fmt.Errorf("%w: update the selected computer to start a coordinator chat there", ErrRejected)
	}
	if r.Access != "" && (!buildinfo.IsRelease(peer.Version) || !peerBuildAtLeast(peer.Version, 118)) {
		return cfg, fmt.Errorf("%w: update the executor to build 118 or later before requesting per-task access", ErrRejected)
	}
	if len(r.Attachments) > 0 && (!buildinfo.IsRelease(peer.Version) || !peerBuildAtLeast(peer.Version, 120)) {
		return cfg, fmt.Errorf("%w: update the executor to build 120 or later before sending attachments", ErrRejected)
	}
	// Use the executor's capabilities, not the version of the model host.
	selector, _ := localagent.ParseAgentEffortSelector(r.Model)
	dust := r.Provider == "local" && peer.Ready != nil && slices.Contains(peer.Ready.DustSelectors, selector)
	if r.RequireSand3D || dust {
		if !dust || r.Model != selector || isChatCoordinatorRequest(r.Text) || !peer.Ready.Sand3D || !peer.Ready.Accept || peer.Ready.LauncherDisabled || peer.Age < 0 || peer.Age > PeerFresh || peer.Reconnecting {
			return cfg, fmt.Errorf("%w: компьютер проекта не подтвердил поддержку выбранной модели Dust. Проверьте модель и версию Котла на нём", ErrRejected)
		}
	}
	centralModels := !split && usesCoordinatorModels(peer.Version)
	if r.apiSource != "" {
		route, e := selectedAPI(tx, r.apiSource)
		if e != nil {
			return cfg, e
		}
		if r.Harness != "" {
			route.Harness = r.Harness
		}
		if route.Harness != "kotel" && r.Access == "standard" {
			return cfg, ErrRejected
		}
		if r.apiSource == localagent.OpenAISelf {
			me, _ := metaValue(tx, "net_self")
			settings, e := readOpenAI(tx)
			if e != nil || me == "" || settings.Broker != "" && (settings.Owner != me || settings.Broker != broker) {
				return cfg, ErrRejected
			}
		}
		if peer.Ready == nil || peer.Age < 0 || peer.Age > PeerFresh || peer.Reconnecting {
			return cfg, ErrAPIPeerStale
		}
		if !peer.Ready.Accept || peer.Ready.LauncherDisabled || !slices.Contains(peer.Ready.APIHarnesses, ExplicitBilling) || !slices.Contains(peer.Ready.APIHarnesses, route.Harness) || isChatCoordinatorRequest(r.Text) {
			return cfg, fmt.Errorf("%w: компьютер не подтвердил поддержку OpenAI API и выбранного Harness", ErrRejected)
		}
		model, _, parseErr := modelcatalog.Resolve("codex", r.Model)
		if parseErr != nil || !slices.Contains(route.Models, model) {
			return cfg, fmt.Errorf("%w: модель недоступна для этого ключа OpenAI", ErrRejected)
		}
		cfg.apiRoute, cfg.apiHarness = route.Route, route.Harness
		if r.apiSource != localagent.OpenAISelf {
			cfg.apiComputer = r.apiSource
		}
	} else if r.Provider == "codex" && !split && peer.Ready != nil && len(peer.Ready.APIHarnesses) > 0 && !slices.Contains(peer.Ready.APIHarnesses, ExplicitBilling) {
		return cfg, fmt.Errorf("%w: обновите Котёл на компьютере проекта для раздельного запуска Codex и OpenAI API", ErrRejected)
	}
	if cfg.apiRoute == "" && centralModels && r.Provider != "local" {
		self, err := localComputer(tx)
		if err != nil {
			return cfg, err
		}
		models, err := coordinatorModelList(tx, self, r.Provider)
		if err != nil {
			return cfg, err
		}
		if err := modelAllowed(r.Provider, r.Model, splitModels(models)); err != nil {
			return cfg, err
		}
	}
	if peer.UpdatePending {
		return cfg, fmt.Errorf("%w: computer «%s» is waiting to install a Kotel update and takes no new tasks", ErrRejected, peer.Name)
	}
	if strings.Contains(r.Model, "[") && !peerBuildAtLeast(peer.Version, netModelSettingsSince) {
		// T-211: an older computer refuses such a name as invalid.
		return cfg, fmt.Errorf("%w: computer «%s» runs Kotel %s, which reads model settings such as [effort=…] only from build %d; update it with update_messenger first, or name the model without settings", ErrRejected, peer.Name, peerVersionText(peer.Version), netModelSettingsSince)
	}
	return remoteTaskConfig{broker: broker, peer: peer, centralModels: centralModels, sand3D: dust, apiComputer: cfg.apiComputer, apiRoute: cfg.apiRoute, apiHarness: cfg.apiHarness}, nil
}

func recordRemoteTask(tx *sql.Tx, r StartTaskRequest, self string, cfg remoteTaskConfig) (string, error) {
	id, err := randomID()
	if err != nil {
		return "", err
	}
	id = "task-" + id[:16]
	at := now()
	title := taskTitle(r.Title, r.Text)
	binding := ""
	if r.AgentComputer != "" {
		binding = agentHostPrefix(r.Provider) + r.AgentComputer
	} else if cfg.apiRoute != "" {
		binding = apiBinding + r.apiSource + "/" + cfg.apiRoute + "/" + cfg.apiHarness
	}
	sender, senderModel := startTaskSender(r)
	if _, err := tx.Exec(`INSERT INTO tasks(id,project,op_id,computer,provider,cli_path,environment,profile,folder,title,text,state,detail,created_at,updated_at,model,remote_broker,remote_peer,resource,remote_name,sender_agent,sender_model) VALUES (?,?,?,?,?,?,'','','',?,?,'running',?,?,?,?,?,?,?,?,?,?)`,
		id, r.Project, r.OpID, r.Computer, r.Provider, binding, title, r.Text, "sent to "+cfg.peer.Name+"; waiting for it to accept", at, at, r.Model, cfg.broker, r.Computer, r.Lock, cfg.peer.Name, sender, senderModel); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE tasks SET remote_computer=?,requested_access=? WHERE id=?`, validComputer(cfg.peer.Computer), r.Access, id); err != nil {
		return "", err
	}
	if err := insertTaskEvent(tx, r.Project, id, AudienceLog, "started", title, ""); err != nil {
		return "", err
	}
	// An older executor must never run a restricted request with its own defaults.
	kind := "start"
	if r.Access != "" {
		kind = "start_with_access"
	}
	if len(r.Attachments) > 0 {
		kind = "start_with_attachments"
	}
	if cfg.apiRoute != "" {
		kind = openAIStartKind
		if cfg.apiComputer != "" {
			kind = peerAPIStartKind
		}
	}
	if cfg.sand3D {
		kind = sand3DStartKind
	}
	if r.AgentComputer != "" {
		kind = workspaceStartKind
	}
	if !strings.HasPrefix(cfg.broker, "team:") && r.ByOwner && isChatCoordinatorRequest(r.Text) {
		kind = chatCoordinatorStartKind
		if err := enableChatCoordinator(tx, r.Project, id, r.Text); err != nil {
			return "", err
		}
	}
	if err := putTaskAttachments(tx, id, r.Attachments); err != nil {
		return "", err
	}
	return id, enqueueNetFrom(tx, self, cfg.broker, r.Computer, "start."+id, id, netBody{Kind: kind, APIComputer: cfg.apiComputer, APIRoute: cfg.apiRoute, APIHarness: cfg.apiHarness, AgentComputer: r.AgentComputer, Attachments: r.Attachments, Access: r.Access, Task: id, Project: r.Project, Agent: r.Provider, Title: title, Text: r.Text, Model: r.Model, CoordinatorModel: cfg.centralModels, ByOwner: r.ByOwner, Rules: r.Rules, Lock: r.Lock, SenderAgent: sender, SenderModel: senderModel})
}

// answerRemoteTask sends an answer to the computer that runs the task.
func answerRemoteTask(machine, tx *sql.Tx, t Task, remote netLink, question, opID, text, by string, sender MessageSender) error {
	if _, err := tx.Exec(`UPDATE task_questions SET state='answered',answer=?,answer_op=?,answered_by=? WHERE id=?`, text, opID, by, question); err != nil {
		return err
	}
	contact, err := remoteComputer(machine, tx, t.ID, remote)
	if err != nil {
		return err
	}
	if err := setTaskState(tx, t.ID, "running", "answer sent to "+contact.Name); err != nil {
		return err
	}
	answeredFor := AudienceLog
	if by == AudienceOwner {
		answeredFor = AudienceOwner
	}
	if err := insertTaskEvent(tx, t.Project, t.ID, answeredFor, "answered", text, question, sender); err != nil {
		return err
	}
	// Older workers address their ordinary ask to the coordinator. Use the
	// audience they expect on the wire, while recording the owner here.
	if t.SenderAgent == AudienceOwner && t.State == "waiting_coordinator" {
		by = AudienceCoordinator
	}
	// The op id names this answer, not only the question: a question that
	// opens again after a refusal (row 26) gets a second answer.
	return enqueueTaskMessage(machine, tx, remote, "answer."+question+"."+opID, t.ID, opID, netBody{Kind: "answer", Task: t.ID, Question: question, OpID: opID, Text: text, By: by, SenderAgent: sender.Agent, SenderModel: sender.Model})
}

// cancelRemoteTask asks the computer that runs the task to cancel it. A
// start that has not left this computer yet is withdrawn: the task never
// ran anywhere, so it is cancelled at once.
// cancelAnswerWait is how long a cancel sent to another computer may go
// unanswered before the owner can close the task here (T-131).
var cancelAnswerWait = 2 * time.Minute

func cancelRemoteTask(machine, tx *sql.Tx, t Task, remote netLink) (string, error) {
	switch t.State {
	case "running", "waiting_coordinator", "waiting_owner", "blocked", "interrupted":
	default:
		return t.State, fmt.Errorf("%w: task is %s", ErrRejected, t.State)
	}
	if strings.HasPrefix(remote.broker, "team:") {
		if t.CancelRequested {
			return "cancelling", nil
		}
		if _, err := tx.Exec("UPDATE tasks SET cancel_requested=1,updated_at=?,version=version+1 WHERE id=?", now(), t.ID); err != nil {
			return "", err
		}
		return "cancelling", enqueueNet(tx, remote.broker, remote.peer, "cancel."+t.ID, t.ID, netBody{Kind: "cancel", Task: t.ID})
	}
	res, err := tx.Exec(`DELETE FROM net_outbox WHERE op_id=?`, "start."+t.ID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if err := setTaskState(tx, t.ID, "cancelled", "cancelled before it was sent to the other computer"); err != nil {
			return "", err
		}
		return "cancelled", insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "cancelled", "the task was cancelled before it reached the other computer", "")
	}
	// T-131: no process of this computer runs the task, so it can always be
	// closed here: when that computer is out of reach, when the outcome
	// there is already unknown, or when a cancel was asked for and no
	// answer came. What happened there stays unknown; a cancel still goes
	// out if that computer is in this network, for when it is back.
	contact, err := remoteComputer(machine, tx, t.ID, remote)
	if err != nil {
		return "", err
	}
	if t.CancelRequested && !contact.Silent && !contact.Lost {
		return "cancelling", nil
	}
	op := "cancel." + t.ID
	previous, err := metaValue(tx, "net_continue_prev:"+t.ID)
	if err != nil {
		return "", err
	}
	if previous != "" {
		op += "." + strconv.Itoa(t.Version)
	}
	// A task the other computer never accepted, or whose cancel it never
	// answered, closes at once too: nothing here runs it.
	if contact.Lost || contact.Silent || t.State == "blocked" || t.State == "interrupted" {
		why := remoteCloseUnconfirmedPrefix + " what happened on " + contact.Name + " is unknown"
		if err := setTaskState(tx, t.ID, "cancelled", why); err != nil {
			return "", err
		}
		if _, err := tx.Exec(`UPDATE tasks SET remote_duration_ms=NULL,remote_active_duration_ms=NULL,remote_active_started_at=NULL WHERE id=?`, t.ID); err != nil {
			return "", err
		}
		if err := insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "cancelled", "the owner closed this task here; what happened on "+contact.Name+" is unknown", ""); err != nil {
			return "", err
		}
		broker, err := metaValue(machine, "net_broker")
		if err != nil {
			return "", err
		}
		if broker == remote.broker && !t.CancelRequested {
			return "cancelled", enqueueNet(tx, remote.broker, remote.peer, op, t.ID, netBody{Kind: "cancel", Task: t.ID})
		}
		return "cancelled", nil
	}
	if _, err := tx.Exec(`UPDATE tasks SET cancel_requested=1,updated_at=?,version=version+1 WHERE id=?`, now(), t.ID); err != nil {
		return "", err
	}
	return "cancelling", enqueueNet(tx, remote.broker, remote.peer, op, t.ID, netBody{Kind: "cancel", Task: t.ID})
}

// ---- executing side ----

// forwardTaskEvent queues an event of a task that another computer started.
func forwardTaskEvent(tx *sql.Tx, o netLink, task, audience, kind, text, question string, changes []ReportFileChange) error {
	var state, detail string
	var reason, reset sql.NullString
	if err := tx.QueryRow(`SELECT state,detail,failure_reason,failure_reset FROM tasks WHERE id=?`, task).Scan(&state, &detail, &reason, &reset); err != nil {
		return err
	}
	id, err := randomID()
	if err != nil {
		return err
	}
	usage, err := taskUsage(tx, task)
	if err != nil {
		return err
	}
	var duration *int64
	if state != "running" {
		duration, _, err = taskActiveTiming(tx, task)
		if err != nil {
			return err
		}
	}
	var runDuration *int64
	if kind == "report" {
		if err := tx.QueryRow(`SELECT (SELECT `+completedRunDurationSQL+` FROM task_runs r WHERE r.task_id=? ORDER BY ordinal DESC LIMIT 1)`, task).Scan(&runDuration); err != nil {
			return err
		}
	}
	var legacyDuration *int64
	if state == "done" || state == "failed" || state == "cancelled" {
		legacyDuration = duration
	}
	return enqueueNet(tx, o.broker, o.peer, "event."+id, task, netBody{Kind: "event", Task: o.task, State: state, Detail: clip(detail, 2000), Audience: audience, Event: kind, Text: text, Question: question, Failure: reason.String, Reset: reset.String, Usage: usage, DurationMS: legacyDuration, ActiveDurationMS: duration, RunDurationMS: runDuration, FileChanges: changes})
}

// ---- sending ----

// HasRunningNetworkTasks reports whether the mailbox may be carrying live output.
func (s *Store) HasRunningNetworkTasks(ctx context.Context) bool {
	active := func(db *sql.DB) bool {
		var running bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks
 WHERE state='running' AND (remote_peer IS NOT NULL OR origin_peer IS NOT NULL))`).Scan(&running)
		return err == nil && running
	}
	if s.split == nil {
		return active(s.db)
	}
	files, err := splitProjectFiles(ctx, s.db)
	if err != nil {
		return false
	}
	for _, file := range files {
		db, err := s.split.open(file)
		if err == nil && active(db) {
			return true
		}
	}
	return false
}

func mirrorOp(from netLink) string {
	return "net:" + from.broker + ":" + from.peer + ":" + from.task
}

func mirrorTask(tx *sql.Tx, from netLink) (Task, bool, error) {
	t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE origin_broker=? AND origin_peer=? AND origin_task=?`, from.broker, from.peer, from.task).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return t, false, nil
	}
	return t, err == nil, err
}

func refusalText(err error) string {
	return strings.TrimPrefix(err.Error(), ErrRejected.Error()+": ")
}

func enqueueStartReply(tx *sql.Tx, from netLink, kind string, body netBody) error {
	body.Kind, body.Task = kind, from.task
	return enqueueNet(tx, from.broker, from.peer, "reply."+from.peer+"."+from.task, from.task, body)
}

func applyStart(tx *sql.Tx, from netLink, b netBody) error {
	if _, ok, err := mirrorTask(tx, from); err != nil || ok {
		return err
	}
	var id string
	err := savepoint(tx, func() error {
		r, err := remoteStartRequest(tx, from, b)
		if err != nil {
			return err
		}
		id, err = startLocalTask(tx, r, r.Computer, &from, b.CoordinatorModel)
		return err
	})
	if errors.Is(err, ErrRejected) {
		return enqueueStartReply(tx, from, "refused", netBody{Reason: refusalText(err)})
	}
	if err != nil {
		return err
	}
	var folder, wait string
	if err := tx.QueryRow(`SELECT t.folder,CASE WHEN t.resource<>'' AND EXISTS(`+lockHolderQuery+`) THEN t.resource ELSE '' END FROM tasks t WHERE t.id=?`, id).Scan(&folder, &wait); err != nil {
		return err
	}
	return enqueueStartReply(tx, from, "accepted", netBody{Mirror: id, Folder: folder, LaunchPending: true, Lock: wait})
}

func remoteStartRequest(tx *sql.Tx, from netLink, b netBody) (StartTaskRequest, error) {
	var r StartTaskRequest
	accept, err := metaValue(tx, "net_accept")
	if err != nil {
		return r, err
	}
	if accept == "0" && !strings.HasPrefix(from.broker, "team:") {
		return r, fmt.Errorf("%w: this computer does not run tasks of other computers; its owner can turn this on in the Server tab", ErrRejected)
	}
	if pending, err := hasPendingUpdate(tx); err != nil {
		return r, err
	} else if pending {
		return r, fmt.Errorf("%w: this computer is waiting to install a Kotel update and takes no new tasks", ErrRejected)
	}
	if !ValidTaskAccess(b.Access) {
		return r, fmt.Errorf("%w: invalid task access", ErrRejected)
	}
	r = StartTaskRequest{RequireSand3D: b.sand3D, AgentComputer: b.AgentComputer, Access: b.Access, Project: b.Project, OpID: mirrorOp(from), Provider: b.Agent, Title: b.Title, Text: strings.TrimSpace(b.Text), Model: strings.TrimSpace(b.Model), Rules: strings.TrimSpace(b.Rules), SenderAgent: b.SenderAgent, SenderModel: b.SenderModel, ByOwner: b.ByOwner}
	if strings.HasPrefix(from.broker, "team:") {
		if b.AgentComputer != "" || b.APIRoute != "" {
			return r, ErrRejected
		}
		g, err := checkTeamGrant(tx, from, b.Project)
		if err != nil {
			return r, err
		}
		if b.Agent != "claude" || b.Access != "standard" || b.ByOwner || b.Kind != "start" {
			return r, ErrRejected
		}
		models, err := teamModels(tx, g)
		if err != nil {
			return r, err
		}
		if r.Model, err = offeredTeamModel(models, r.Model); err != nil {
			return r, err
		}
		r.teamCheckout = g.Folder
	}
	if b.APIRoute != "" {
		if b.APIComputer == "" {
			r.apiFrom = from.peer
		} else {
			if from.peer == b.APIComputer || b.APIComputer == localagent.OpenAISelf || b.APIComputer == "local" || strings.HasPrefix(b.APIComputer, "team-") || teamProjectTarget(b.APIComputer) {
				return r, ErrRejected
			}
			r.apiSource = b.APIComputer
			me, e := metaValue(tx, "net_self")
			if e != nil || me == "" {
				return r, ErrRejected
			}
			if r.apiSource == me {
				r.apiSource = localagent.OpenAISelf
			}
		}
		r.apiRoute, r.apiTask, r.apiHarness = b.APIRoute, b.Task, b.APIHarness
	}
	if b.Kind == chatCoordinatorStartKind {
		if !b.ByOwner || b.SenderAgent != AudienceOwner || !isChatCoordinatorRequest(r.Text) {
			return r, fmt.Errorf("%w: a coordinator chat requires an explicit owner request", ErrRejected)
		}
		r.remoteCoordinator = true
	}
	if r.Attachments, err = normalizeTaskAttachments(b.Attachments); err != nil {
		return r, err
	}
	lock, lockOK := normalizeLock(b.Lock)
	r.Lock = lock
	switch {
	case !lockOK:
		return r, fmt.Errorf("%w: invalid lock name", ErrRejected)
	case !TaskProviders[r.Provider]:
		return r, fmt.Errorf("%w: unsupported agent %q", ErrRejected, r.Provider)
	case r.Text == "" || utf8.RuneCountInString(r.Text) > MaxTaskText:
		return r, fmt.Errorf("%w: the task text is empty or too long", ErrRejected)
	case !ValidTaskModel(r.Model):
		return r, fmt.Errorf("%w: invalid model name", ErrRejected)
	case utf8.RuneCountInString(r.Rules) > MaxWorkerRules || strings.ContainsRune(r.Rules, 0):
		return r, fmt.Errorf("%w: the worker rules are too long", ErrRejected)
	}
	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM projects WHERE name=? AND removed_at IS NULL)`, r.Project).Scan(&exists); err != nil {
		return r, err
	}
	if !exists {
		return r, fmt.Errorf("%w: this computer has no project named exactly %q; projects are matched by their exact name, so the owner creates or renames the project here to exactly this name", ErrRejected, r.Project)
	}
	r.Computer, err = localComputer(tx)
	return r, err
}

func applyAnswer(machine, tx *sql.Tx, from netLink, opID string, b netBody) error {
	t, ok, err := mirrorTask(tx, from)
	if err != nil || !ok {
		return err
	}
	err = savepoint(tx, func() error {
		op := "net:" + from.broker + ":" + from.peer + ":" + opID
		return withMessageAttachments(tx, t.ID, op, "answer", b.Text, b.Attachments, func() error {
			return answerTask(machine, tx, t.ID, b.Question, op, b.Text, b.By, true, false, MessageSender{Agent: b.SenderAgent, Model: b.SenderModel})
		})
	})
	if errors.Is(err, ErrRejected) {
		// State tells the asking computer whether the question is still open
		// here, so it can be answered again there (row 26).
		var state string
		if err := tx.QueryRow(`SELECT state FROM task_questions WHERE id=? AND task_id=?`, b.Question, t.ID).Scan(&state); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return enqueueNet(tx, from.broker, from.peer, "answer-refused."+b.Question+"."+opID, t.ID, netBody{Kind: "answer_refused", Task: from.task, Question: b.Question, Reason: refusalText(err), State: state})
	}
	return err
}

func applyCancel(machine, tx *sql.Tx, from netLink, gone WorkerGone) error {
	t, ok, err := mirrorTask(tx, from)
	if err != nil || !ok {
		return err
	}
	err = savepoint(tx, func() error {
		_, err := cancelTask(machine, tx, t.ID, gone)
		return err
	})
	if errors.Is(err, ErrRejected) {
		// D-120: a stuck task whose worker may still run stays as it is;
		// the computer that gave it learns why. Otherwise it had already
		// finished and its last event has been sent.
		if t.State == "blocked" || t.State == "interrupted" {
			return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "cancel_refused", "the task was not closed here: "+refusalText(err), "")
		}
		return nil
	}
	return err
}

var taskStates = map[string]bool{"running": true, "waiting_coordinator": true, "waiting_owner": true, "done": true, "failed": true, "interrupted": true, "blocked": true, "cancelled": true}

// applyReport applies a message from the computer that runs one of this
// computer's tasks.
func applyReport(machine, tx *sql.Tx, from netLink, b netBody, name string) error {
	t, err := scanTask(tx.QueryRow(`SELECT `+taskColumns+` FROM tasks WHERE id=? AND remote_broker=? AND remote_peer=?`, from.task, from.broker, from.peer).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if b.Kind == "ran_model" {
		if _, _, err := modelcatalog.SplitReported(b.Model); err != nil {
			return nil
		}
		_, err := tx.Exec(`UPDATE tasks SET ran_model=?,version=version+1 WHERE id=? AND COALESCE(ran_model,'')<>?`, b.Model, t.ID, b.Model)
		return err
	}
	switch b.Kind {
	case "progress":
		if b.Event == "context_snapshot" {
			var next contextSnapshot
			if json.Unmarshal(b.ContextSnapshot, &next) != nil || !next.valid() {
				return nil
			}
			return applyTaskContext(tx, t.ID, next)
		}
		if b.Event == "live_usage" {
			if t.State != "running" || b.LiveTokens == nil || *b.LiveTokens < 0 || b.RunOrdinal < 1 {
				return nil
			}
			_, err := tx.Exec(`UPDATE tasks SET remote_live_tokens=?,remote_live_ordinal=?
WHERE id=? AND (remote_live_ordinal<? OR (remote_live_ordinal=? AND (remote_live_tokens IS NULL OR remote_live_tokens<?)))`,
				*b.LiveTokens, b.RunOrdinal, t.ID, b.RunOrdinal, b.RunOrdinal, *b.LiveTokens)
			return err
		}
		// A line of the worker's progress, for the window only (D-055).
		activity := isRunActivity(b.Event)
		if b.Event != "text" && b.Event != "tool" && b.Event != "text_delta" && !activity {
			return nil
		}
		description := clip(strings.Join(strings.Fields(b.Description), " "), 200)
		seq, count, err := itemCounts(tx, t.ID, true, b.Event, description)
		if err != nil {
			return err
		}
		if runItemLimit(b.Event, count, maxRunItems) {
			return nil
		}
		_, err = tx.Exec(`INSERT INTO remote_task_items(task_id,seq,kind,title,text,description,created_at) VALUES (?,?,?,?,?,?,?)`, t.ID, seq+1, b.Event, clip(b.Title, 200), clip(b.Text, maxForwardedItemText), description, now())
		if err != nil {
			return err
		}
		return refreshCoordinatorRow(tx, t.ID, b.Event, b.Title, activity)
	case "accepted":
		if _, err := tx.Exec(`UPDATE tasks SET folder=?,remote_task=?,detail=?,updated_at=?,version=version+1 WHERE id=?`, clip(b.Folder, 4096), clip(b.Mirror, 64), "accepted by "+name, now(), t.ID); err != nil {
			return err
		}
		if b.LaunchPending && t.State == "running" {
			if err := recordRemoteLaunch(tx, t, taskLaunchQueued, b.Lock); err != nil {
				return err
			}
		}
		return insertTaskEvent(tx, t.Project, t.ID, AudienceLog, "accepted", "accepted by "+name, "")
	case "refused":
		if t.State != "running" {
			return nil
		}
		why := name + " refused the task: " + clip(b.Reason, 2000)
		if err := setTaskState(tx, t.ID, "failed", why); err != nil {
			return err
		}
		return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "failed", why, "")
	case "continue_refused":
		return continueNotRun(tx, t, name+" did not continue the task: "+clip(b.Reason, 2000))
	case noteStateResponse:
		return applyNoteState(tx, t.ID, b)
	case sharedNoteStatusKind:
		return applySharedNoteStatus(tx, t.ID, b.OpID, b.State)
	case "note_refused":
		return noteRefused(tx, t, name, b)
	case "answer_refused":
		if t.State != "running" {
			return nil
		}
		reason := clip(b.Reason, 2000)
		// Row 26: when the question is still open there, it opens here again
		// and waits for another answer; nothing is re-sent on its own. A
		// computer before 0.61 sends no state; its «is for the owner» refusal
		// also leaves the question open.
		if open, waiting := reopenable(tx, t.ID, b.Question, b.State, reason); open {
			why := name + " did not accept the answer: " + reason + "; the question is open again"
			if _, err := tx.Exec(`UPDATE task_questions SET state='open',answer=NULL,answer_op=NULL,answered_by=NULL WHERE id=? AND task_id=?`, b.Question, t.ID); err != nil {
				return err
			}
			if err := setTaskState(tx, t.ID, waiting, why); err != nil {
				return err
			}
			return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "answer_refused", why, b.Question)
		}
		why := name + " did not accept the answer: " + reason + "; nothing is retried"
		if err := setTaskState(tx, t.ID, "blocked", why); err != nil {
			return err
		}
		return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, "blocked", why, "")
	}
	if b.Kind == "event" && b.Event == taskLaunchObserved && b.Audience == AudienceLog {
		if err := recordRemoteLaunch(tx, t, taskLaunchObserved, b.Text); err != nil {
			return err
		}
		if b.RunOrdinal <= 0 || t.State != "running" || !validActiveDuration(b.ActiveDurationMS) {
			return nil
		}
		if _, err := time.Parse(time.RFC3339Nano, b.Text); err != nil {
			return nil
		}
		// Use the receipt time for the live clock. The executor replaces
		// this estimate with its authoritative total when the run ends.
		_, err := tx.Exec(`UPDATE tasks SET remote_active_started_at=?,remote_active_duration_ms=?,
 remote_active_run_ordinal=?,version=version+1 WHERE id=? AND remote_active_run_ordinal<?`,
			now(), b.ActiveDurationMS, b.RunOrdinal, t.ID, b.RunOrdinal)
		return err
	}
	if b.Kind == "event" && b.Event == taskRunPaused && b.Audience == AudienceLog {
		if b.RunOrdinal <= 0 || t.State != "running" || !validActiveDuration(b.ActiveDurationMS) {
			return nil
		}
		_, err := tx.Exec(`UPDATE tasks SET remote_active_started_at=NULL,remote_active_duration_ms=?,version=version+1
 WHERE id=? AND remote_active_run_ordinal=? AND remote_active_started_at IS NOT NULL`, b.ActiveDurationMS, t.ID, b.RunOrdinal)
		return err
	}
	// An event of the run on the other computer.
	if !taskStates[b.State] || (b.Audience != AudienceCoordinator && b.Audience != AudienceOwner) || !remoteEventKinds[b.Event] {
		return nil
	}
	if b.Event == TaskEventWorkerStillRunning || b.Event == TaskEventWorkerQuiet {
		if b.State != "running" || t.State != "running" || t.CancelRequested || t.Provider != "codex" || (b.Audience != AudienceCoordinator && t.SenderAgent != AudienceOwner) {
			return nil
		}
		limit := 2000
		if b.Event == TaskEventWorkerStillRunning {
			limit = MaxDispositionText + 1000
		}
		return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, b.Event, clip(b.Text, limit), "")
	}
	// The owner closed it here (T-131): what that computer reports later is
	// kept in the log and does not reopen the task.
	if t.State == "cancelled" {
		if remoteCloseUnconfirmed(t) && (b.State == "cancelled" || b.State == "done" || b.State == "failed") && b.Event != "cancel_refused" {
			if _, err := tx.Exec(`UPDATE tasks SET detail=?,cancel_requested=0,version=version+1 WHERE id=?`,
				"executor confirmed the previous run ended", t.ID); err != nil {
				return err
			}
		}
		// D-120: that computer could not close it; the coordinator and the
		// owner learn so, since a task there still holds that computer.
		audience := AudienceLog
		if b.Event == "cancel_refused" {
			audience = AudienceCoordinator
		}
		// T-150: the worker finished after all; its work may be in the
		// project. The coordinator learns it once, as its own kind of
		// event, and the task stays closed.
		if b.Event == "report" || b.Event == "failed" {
			what := map[string]string{"report": "its report", "failed": "its failure"}[b.Event]
			return insertTaskEventWithChanges(tx, t.Project, t.ID, AudienceCoordinator, "late_report",
				"This task was closed here before; "+name+" sent "+what+" afterwards. Its work may already be in the project; the task stays closed:\n"+clip(b.Text, MaxDispositionText+1000), "", b.reportChanges())
		}
		return insertTaskEvent(tx, t.Project, t.ID, audience, b.Event, clip(b.Text, MaxDispositionText+1000), "")
	}
	if b.Event == "cancel_refused" {
		return insertTaskEvent(tx, t.Project, t.ID, AudienceCoordinator, b.Event, clip(b.Text, MaxDispositionText+1000), "")
	}
	question := ""
	if b.Event == "question" && strings.HasPrefix(b.Question, "q-") && len(b.Question) <= 64 {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM task_questions WHERE id=?`, b.Question).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := tx.Exec(`UPDATE task_questions SET state='superseded' WHERE task_id=? AND state='open'`, t.ID); err != nil {
				return err
			}
			// A question needs a run; this one only stands for the run on the
			// other computer and is never launched.
			var ordinal int
			if err := tx.QueryRow(`SELECT COALESCE(MAX(ordinal),0) FROM task_runs WHERE task_id=?`, t.ID).Scan(&ordinal); err != nil {
				return err
			}
			run, err := randomID()
			if err != nil {
				return err
			}
			receipt, err := randomID()
			if err != nil {
				return err
			}
			run = "run-" + run[:16]
			if _, err := tx.Exec(`INSERT INTO task_runs(id,task_id,ordinal,kind,input,receipt,state,detail,created_at) VALUES (?,?,?,'remote','',?,'remote',?,?)`, run, t.ID, ordinal+1, receipt, "runs on "+name, now()); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO task_questions(id,task_id,run_id,audience,text,state,created_at) VALUES (?,?,?,?,?,'open',?)`, b.Question, t.ID, run, b.Audience, clip(b.Text, MaxDispositionText+1000), now()); err != nil {
				return err
			}
			question = b.Question
		}
	}
	if !strings.HasPrefix(b.State, "waiting_") {
		if _, err := tx.Exec(`UPDATE task_questions SET state='superseded' WHERE task_id=? AND state='open'`, t.ID); err != nil {
			return err
		}
	}
	var delays ArchiveDelays
	if b.State == "done" {
		delays = readArchiveDelays(machine)
	}
	if err := setTaskStateWithDeadline(tx, t.ID, b.State, clip(b.Detail, 2000), t.SenderAgent, delays); err != nil {
		return err
	}
	if t.CancelRequested && canResumeTask(b.State) {
		if _, err := tx.Exec(`UPDATE tasks SET cancel_requested=0 WHERE id=?`, t.ID); err != nil {
			return err
		}
	}
	if b.State == "done" || b.State == "failed" || b.State == "cancelled" {
		duration := b.DurationMS
		if duration != nil && (*duration < 0 || *duration > (1<<63-1)/int64(time.Millisecond)) {
			duration = nil
		}
		if _, err := tx.Exec(`UPDATE tasks SET remote_duration_ms=? WHERE id=?`, duration, t.ID); err != nil {
			return err
		}
	}
	if b.State != "running" && validActiveDuration(b.ActiveDurationMS) {
		if _, err := tx.Exec(`UPDATE tasks SET remote_active_duration_ms=? WHERE id=?`, b.ActiveDurationMS, t.ID); err != nil {
			return err
		}
	}
	if b.Failure != "" && failureReasons[b.Failure] {
		reset := sql.NullString{}
		if _, err := time.Parse(time.RFC3339, b.Reset); err == nil && b.Failure == "usage_limit" {
			reset = sql.NullString{String: b.Reset, Valid: true}
		}
		if _, err := tx.Exec(`UPDATE tasks SET failure_reason=?,failure_reset=? WHERE id=?`, b.Failure, nullString(reset), t.ID); err != nil {
			return err
		}
	}
	if err := setTaskUsage(tx, t.ID, b.Usage); err != nil {
		return err
	}
	text := clip(b.Text, MaxDispositionText+1000)
	if b.Event == "report" || b.Event == "failed" {
		var err error
		if text, err = withOutputNote(tx, t.ID, text); err != nil {
			return err
		}
	}
	if err := insertTaskEventWithChanges(tx, t.Project, t.ID, b.Audience, b.Event, text, question, b.reportChanges()); err != nil {
		return err
	}
	if b.Event != "report" || b.RunDurationMS == nil || !validActiveDuration(b.RunDurationMS) {
		return nil
	}
	_, err = tx.Exec(`UPDATE task_events SET run_duration_ms=? WHERE seq=(
 SELECT MAX(seq) FROM task_events WHERE task_id=? AND kind='report')`, b.RunDurationMS, t.ID)
	return err
}

// reopenable tells whether a question whose answer another computer refused
// can be answered again, and the state the task then waits in.
func reopenable(tx *sql.Tx, task, question, state, reason string) (bool, string) {
	if state != "open" && !(state == "" && strings.Contains(reason, "this question is for the")) {
		return false, ""
	}
	var audience, here string
	if err := tx.QueryRow(`SELECT audience,state FROM task_questions WHERE id=? AND task_id=?`, question, task).Scan(&audience, &here); err != nil || here != "answered" {
		return false, ""
	}
	if audience == AudienceOwner {
		return true, "waiting_owner"
	}
	return true, "waiting_coordinator"
}
