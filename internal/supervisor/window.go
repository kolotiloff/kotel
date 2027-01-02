package supervisor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Window read models and owner actions for the task window (T-029). None of
// them launches anything: tasks are launched by the client's own loop.

type windowAgent struct {
	core.WindowAgent
	CLIMissing bool                 `json:"cli_missing,omitempty"`
	Trust      adapters.FolderTrust `json:"trust"`
}

type windowView struct {
	CLIApproval string `json:"cli_approval,omitempty"`
	OpenAICopy  string `json:"openai_copy,omitempty"`
	core.WindowView
	ChangeWatch  bool          `json:"change_watch"`
	TaskSounds   bool          `json:"task_sounds,omitempty"`
	Agents       []windowAgent `json:"agents"`
	TasksEnabled bool          `json:"tasks_enabled"`
	Paused       bool          `json:"paused"`
	// Messenger and DataRoot build the coordinator connection command.
	Messenger string `json:"messenger"`
	DataRoot  string `json:"data_root"`
	// CoordinatorLink says whether Claude has the coordinator for the
	// project folder. CodexLink is the same for Codex (T-160).
	CoordinatorLink    *CoordinatorLinkView `json:"coordinator_link,omitempty"`
	CodexLink          *CoordinatorLinkView `json:"codex_link,omitempty"`
	CursorLink         *CoordinatorLinkView `json:"cursor_link,omitempty"`
	AntigravityLink    *CoordinatorLinkView `json:"antigravity_link,omitempty"`
	CoordinatorProgram string               `json:"coordinator_program,omitempty"`
	// FeedbackCount is how many remarks the feedback journal holds (T-135).
	FeedbackCount int `json:"feedback_count"`
	// FeedbackNew is how many of them were in no export yet: the next export
	// takes only those (owner, 2026-11-16).
	FeedbackNew int `json:"feedback_new"`
	// PendingUpdate is this computer's queued or installing Messenger
	// update (T-155): "queued" or "updating".
	PendingUpdate   string `json:"pending_update,omitempty"`
	PendingUpdateID string `json:"pending_update_id,omitempty"`
	// LocalUpdate is this computer's last update of itself, for the
	// window notice (T-155).
	LocalUpdate *core.NetUpdate `json:"local_update,omitempty"`
	// LocalModelsVersion is a lightweight fingerprint of local and network
	// local models' runtime states so Settings -> Agents refreshes immediately
	// without extra polling timers.
	LocalModelsVersion string `json:"local_models_version,omitempty"`
}

// WindowView returns the selected project's view with folder trust per agent.
func (s *Supervisor) WindowView(project string) (any, error) {
	return s.WindowViewFiltered(project, "", "", "")
}

func (s *Supervisor) WindowViewFiltered(project, agent, computer, version string) (any, error) {
	y, m, d := time.Now().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.Local).UTC().Format(time.RFC3339Nano)
	v, err := s.store.WindowViewFiltered(project, today, agent, computer, version)
	if err != nil {
		return nil, err
	}
	out := windowView{WindowView: v, ChangeWatch: true, TaskSounds: true, Agents: []windowAgent{}}
	home, _ := os.UserHomeDir()
	target := coordinatorTarget{folder: v.Folder}
	for _, a := range v.Agents {
		missing := core.IsAgentCLI(a.Agent) && resolveCLIPath(a.CLI) == ""
		if !missing {
			target.setCLI(a.Agent, a.CLI)
		}
		trust := adapters.FolderTrust{State: adapters.TrustUnknown}
		if v.Folder != "" {
			trust = adapters.CheckFolderTrust(a.Agent, v.Folder, a.Env, home)
		}
		out.Agents = append(out.Agents, windowAgent{WindowAgent: a, Trust: trust, CLIMissing: missing})
	}
	if l, ok := s.currentLauncher().(TaskLauncher); ok {
		out.TasksEnabled = l.TasksEnabled()
	}
	out.CLIApproval = s.signInPending()
	out.OpenAICopy = s.copyPending()
	out.Paused, _ = s.store.Paused()
	out.Messenger, _ = workerProgram()
	out.DataRoot = s.root
	out.FeedbackCount, out.FeedbackNew, _ = s.store.FeedbackCount()
	if pending, ok, err := s.store.PendingUpdate(); err == nil && ok {
		out.PendingUpdateID = pending.ID
		out.PendingUpdate = core.UpdateQueued
		if s.updateBusy() && pending.ID != "" {
			if _, err := os.Lstat(filepath.Join(s.root, remoteUpdateMarker)); err == nil {
				out.PendingUpdate = core.UpdateUpdating
			}
		}
	}
	if u, ok, err := s.store.LocalUpdate(); err == nil && ok {
		out.LocalUpdate = &u
	}
	out.LocalModelsVersion = s.localModelsFingerprint()
	if v.Project != "" {
		s.repairStaleCoordinator(v.Project)
		t, state, ok := s.resolveCoordinatorTarget(target)
		claude, codex, cursor, antigravity := state, state, state, state
		if ok {
			out.CoordinatorProgram = t.messenger
			claude = s.readCoordinatorLink(v.Project, t)
			codex = s.readCodexLink(v.Project, t)
			cursor = s.readCursorLink(v.Project, t)
			antigravity = s.readAntigravityLink(v.Project, t)
		}
		out.CoordinatorLink = &claude
		out.CodexLink = &codex
		out.CursorLink = &cursor
		out.AntigravityLink = &antigravity
	}
	return out, nil
}

func (s *Supervisor) WindowTaskHistory(project, before, agent, computer string) (any, error) {
	return s.store.WindowTaskHistory(project, before, agent, computer)
}

func (s *Supervisor) TaskSounds(after map[string]int64) (map[string]core.ProjectTaskSounds, error) {
	return s.store.TaskSounds(after)
}

func (s *Supervisor) ProjectActivity(project string) (any, error) {
	if !core.ValidProjectName(project) {
		return nil, fmt.Errorf("invalid project")
	}
	return s.store.ProjectActivity(project)
}

func (s *Supervisor) ProjectTaskActivity(project, agent string) (any, error) {
	if !core.ValidProjectName(project) {
		return nil, fmt.Errorf("invalid project")
	}
	return s.store.ProjectTaskActivity(project, agent)
}

func (s *Supervisor) HideWindowHistory(project, agent, computer string) error {
	return s.store.HideWindowHistory(project, agent, computer)
}

// TaskFeed returns one task's feed.
func (s *Supervisor) TaskFeed(id string) (any, error) {
	return s.store.TaskFeed(id)
}

func (s *Supervisor) TaskFeedDelta(id, cursor string) (any, error) {
	return s.store.TaskFeedDelta(id, cursor)
}

func (s *Supervisor) ArchivedTaskPage(id, before, known string) (any, error) {
	return s.store.ArchivedTaskPage(id, before, known)
}

const windowWatchInterval = 250 * time.Millisecond

func (s *Supervisor) windowChangesSignal() <-chan struct{} {
	s.windowMu.Lock()
	defer s.windowMu.Unlock()
	if s.windowChanged == nil {
		s.windowChanged = make(chan struct{})
	}
	return s.windowChanged
}

func (s *Supervisor) notifyWindowChanges() {
	s.windowMu.Lock()
	defer s.windowMu.Unlock()
	if s.windowChanged != nil {
		close(s.windowChanged)
		s.windowChanged = nil
	}
}

func (s *Supervisor) localModelsFingerprint() string {
	var parts []string
	if version := s.localSettingsVersion.Load(); version != 0 {
		parts = append(parts, fmt.Sprintf("settings:%d", version))
	}
	if s.store != nil {
		if eps, err := s.store.LocalEndpointStates(); err == nil {
			for _, ep := range eps {
				state := "remote"
				if ep.Mode == localagent.EndpointModeManaged || (ep.Mode == "" && ep.ModelPath != "") {
					state = s.LocalModelRuntime(ep).State
				}
				parts = append(parts, fmt.Sprintf("self:%s:%s:%t:%s", ep.ID, state, !ep.CanAutoLoad(), localagent.NormalizeShareScope(ep.ShareScope, ep.SharedWithNetwork)))
			}
		}
	}
	if s.server != nil {
		for _, p := range s.server.WindowPeers() {
			online := p.Age >= 0 && p.Age < 60
			for _, a := range p.LocalAgents {
				parts = append(parts, fmt.Sprintf("agent:%q:%q:%q:%q:%q:%q:%q:%t", p.ID, a.ID, a.Name, a.Model, a.Harness, a.NetworkEndpoint, a.Endpoint, a.DefaultHarness))
			}
			for _, lm := range p.LocalModels {
				parts = append(parts, fmt.Sprintf("model:%q:%q:%q:%q:%q:%q:%q:%q:%d:%q", p.ID, p.Name, lm.ID, lm.Name, lm.Model, lm.Engine, lm.Mode, lm.MemoryMode, lm.ContextWindow, lm.AgentIDs))
				parts = append(parts, fmt.Sprintf("peer:%s:%t:%s:%s:%t:%d:%d:%s", p.ID, online, lm.ID, lm.State, lm.AutoLoadBlocked, lm.ActiveTasks, lm.BusyQueue, localagent.NormalizeShareScope(lm.ShareScope, lm.Shared)))
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:8])
}

// The model roster is computer-wide. Concurrent window watches can share
// one sample per tick. Notifications invalidate it immediately. Never hold
// windowMu across the model or broker reads.
type windowModelSample struct {
	mu     sync.Mutex
	signal <-chan struct{}
	at     time.Time
	value  string
}

func (m *windowModelSample) get(signal <-chan struct{}, now time.Time, read func() string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.signal != signal || m.at.IsZero() || now.Sub(m.at) >= windowWatchInterval {
		m.value = read()
		m.signal, m.at = signal, now
	}
	return m.value
}

// WaitWindowChanges holds a lightweight request open until a committed
// change is visible. Writers may be independent MCP processes.
func (s *Supervisor) WaitWindowChanges(request context.Context, project, task, window, feed string) (any, error) {
	ctx, cancel := context.WithTimeout(request, 12*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	interval := windowWatchInterval
	if task == "" {
		// A hidden window still receives immediate supervisor notifications.
		// Check for writes by other processes once per second.
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	current := core.WindowChanges{Window: window, Feed: feed}
	for {
		changed := s.windowChangesSignal()
		change, err := s.store.WindowChanges(ctx, project, task)
		if ctx.Err() != nil {
			return current, nil
		}
		if err == nil {
			if fp := s.windowModels.get(changed, time.Now(), s.localModelsFingerprint); fp != "" {
				change.Window += ":lm=" + fp
			}
		}
		if err != nil || change.Window != window || change.Feed != feed {
			return change, err
		}
		current = change
		select {
		case <-changed:
		case <-ticker.C:
		case <-ctx.Done():
			return change, nil
		}
	}
}

// TaskImage opens a stored report picture or an outgoing attachment preview.
func (s *Supervisor) TaskImage(id string) (any, error) {
	read := s.store.TaskImageData
	if strings.HasPrefix(id, core.WindowAttachmentImagePrefix) {
		read = s.store.WindowAttachmentImage
	}
	kind, data, err := read(id)
	if err != nil {
		return nil, err
	}
	return struct {
		Type string `json:"type"`
		Data []byte `json:"data"`
	}{kind, data}, nil
}

// publishPresenceAfter coalesces notifications on the existing reporting
// loop. The owner does not wait for the broker to acknowledge a local edit.
func (s *Supervisor) publishPresenceAfter(err error) error {
	if err == nil && s.server != nil {
		s.server.NotifyPresence()
	}
	return err
}

// CreateProject creates a project with its folder on this computer.
func (s *Supervisor) CreateProject(name, folder string) error {
	return s.publishPresenceAfter(s.store.CreateProject(name, folder))
}

// SetProjectFolder changes the project folder on this computer.
func (s *Supervisor) SetProjectFolder(name, folder string) error {
	return s.publishPresenceAfter(s.store.SetProjectFolder(name, folder))
}

// OwnerStartTask records an assignment from the window without a coordinator.
func (s *Supervisor) OwnerStartTask(project, computer, provider, model, op, text, access string) (string, error) {
	return s.OwnerStartTaskWithAttachments(project, computer, provider, model, op, text, access, nil)
}

func (s *Supervisor) OwnerStartTaskWithAttachments(project, computer, provider, model, op, text, access string, files []core.TaskAttachment) (string, error) {
	return s.OwnerStartWithAgentHost(core.StartTaskRequest{
		Project: project, Computer: computer, Provider: provider, Model: model, OpID: op, Text: text, ByOwner: true, Access: access, Attachments: files,
	})
}
func (s *Supervisor) OwnerStartWithAgentHost(r core.StartTaskRequest) (string, error) {
	// Use the same roster the picker just saw, even between polling rounds.
	if (r.AgentComputer != "" || r.RequireSand3D && r.Computer != "") && s.server != nil {
		if n, ok := s.server.Network(); ok {
			if err := s.refreshRoster(n); err != nil {
				return "", err
			}
		}
	}
	id, _, err := s.store.StartTask(r)
	if err == nil {
		s.WakeTaskQueues()
	}
	return id, err
}

// OwnerAnswer answers the owner's question of a task.
func (s *Supervisor) OwnerAnswer(task, question, op, text string) error {
	if err := s.store.WindowAnswer(task, question, op, text); err != nil {
		return err
	}
	s.WakeTaskQueues()
	return nil
}

// OwnerNote keeps the owner's message to a working task; the worker gets it
// when its current run ends (T-085, T-148).
func (s *Supervisor) OwnerNote(task, op, text string) error {
	err := s.store.AddOwnerNote(task, op, text)
	if err == nil {
		s.wakeTaskOutbox()
	}
	return err
}

func (s *Supervisor) SteerOwnerNote(task, note string) error {
	err := s.store.SteerOwnerNote(task, note)
	if err == nil {
		s.wakeTaskOutbox()
		s.tasks.wakeSteer(task)
	}
	return err
}

func (s *Supervisor) DeleteOwnerNote(task, note string) error {
	err := s.store.DeleteOwnerNote(task, note)
	if err == nil {
		s.wakeTaskOutbox()
	}
	return err
}

func (s *Supervisor) OwnerContinueWithSettings(task, op, text string, options core.TaskContinuation, files []core.TaskAttachment) error {
	if err := s.store.ContinueFromWindow(task, op, text, options, files); err != nil {
		return err
	}
	s.WakeTaskQueues()
	return nil
}

func (s *Supervisor) OwnerMessageWithAttachments(task, question, op, text string, files []core.TaskAttachment) error {
	if err := s.store.AddOwnerMessageWithAttachments(task, question, op, text, files); err != nil {
		return err
	}
	s.WakeTaskQueues()
	return nil
}

// SetAgent registers an agent program for tasks with the worker profile.
func (s *Supervisor) SetAgent(provider, cli, environment string) error {
	return s.afterAgentRegistration(provider, s.store.SetComputerAgent(provider, cli, environment, "worker"))
}

// RegisterAgent connects a discovered or manually selected executable.
func (s *Supervisor) RegisterAgent(provider, cli string) error {
	err := s.store.RegisterComputerAgent(provider, cli, func() (string, error) { return DefaultAgentEnvironment(s.root, provider) })
	return s.afterAgentRegistration(provider, err)
}

func (s *Supervisor) afterAgentRegistration(provider string, err error) error {
	if err == nil {
		s.agentAuthentication.Lock()
		delete(s.agentAuthentication.agents, provider)
		s.agentAuthentication.Unlock()
		s.wakeNetwork()
	}
	return s.publishPresenceAfter(err)
}

// SetProjectWorkerRules stores the owner's rules for a project's workers (T-050).
func (s *Supervisor) SetProjectWorkerRules(name, rules string) error {
	return s.store.SetProjectWorkerRules(name, rules)
}

// SetProjectTitle renames a project in the window only (T-065).
func (s *Supervisor) SetProjectTitle(name, title string) error {
	return s.store.SetProjectTitle(name, title)
}

// RemoveProject takes a project out of the window (T-055).
func (s *Supervisor) RemoveProject(name string) error {
	return s.publishPresenceAfter(s.store.RemoveProject(name))
}

// SetAgentFullAccess turns «Разрешить любые команды» on or off (T-054).
// The provider "all" sets every agent of this computer at once (T-056).
// UsageStats is the window's token statistics for a period (T-068): "day"
// is today, "week" the last 7 days and "month" the last 30, in local days.
// computer is "" for every computer of the network, "local" or a peer's ID
// (T-076).
func (s *Supervisor) UsageStats(period, computer string) (any, error) {
	return s.UsageStatsFiltered(period, computer, "", "")
}

// UsageStatsFiltered is UsageStats for one agent and one model (T-201).
func (s *Supervisor) UsageStatsFiltered(period, computer, agent, model string) (any, error) {
	return s.UsageStatsForProjects("", nil, period, computer, agent, model)
}

// UsageStatsForProjects scopes the statistics to the projects selected in the window.
func (s *Supervisor) UsageStatsForProjects(project string, projects []string, period, computer, agent, model string) (any, error) {
	return s.UsageStatsForWindow(context.Background(), project, projects, period, computer, agent, model)
}

func (s *Supervisor) UsageStatsForWindow(ctx context.Context, project string, projects []string, period, computer, agent, model string) (any, error) {
	now := time.Now()
	since, err := usagePeriodStart(period, now)
	if err != nil {
		return nil, err
	}
	if !core.ValidUsageProjects(project, projects, true) {
		return nil, core.ErrRejected
	}
	filter := core.UsageFilter{Project: project, Projects: projects, Agent: agent, Model: model}
	reports := s.projectReports(ctx, since, now, computer, filter)
	return s.store.UsageStatsWithReports(since, time.Local, computer, filter, reports)
}

// ExportUsage writes the selected projects' filtered history to a local JSON file.
func (s *Supervisor) ExportUsage(ctx context.Context, project string, projects []string, period, computer, agent, model string) (string, int, error) {
	at := time.Now()
	since, err := usagePeriodStart(period, at)
	if err != nil {
		return "", 0, err
	}
	return s.store.WriteUsageExport(ctx, filepath.Join(s.root, dbName), core.FeedbackDir(s.root), since, at, computer,
		core.UsageFilter{Project: project, Projects: projects, Agent: agent, Model: model})
}

func usagePeriodStart(period string, at time.Time) (time.Time, error) {
	days := map[string]int{"day": 1, "week": 7, "month": 30}[period]
	if days == 0 {
		return time.Time{}, fmt.Errorf("unknown period %q", period)
	}
	return core.UsageDayStart(at, 1-days), nil
}

// SetAgentPaused turns an agent off or on from its card (T-061).
func (s *Supervisor) SetAgentPaused(provider string, paused bool) error {
	return s.publishPresenceAfter(s.store.SetAgentPaused(provider, paused))
}

func (s *Supervisor) SetAgentFullAccess(provider string, on bool) error {
	if provider == "all" {
		return s.store.SetAllAgentsFullAccess(on)
	}
	return s.store.SetAgentFullAccess(provider, on)
}

// SetAgentModels records the model names the owner listed for an agent (T-043).
func (s *Supervisor) SetAgentModels(provider string, models []string) error {
	return s.publishPresenceAfter(s.store.SetAgentModels(provider, models))
}

// RemoveAgent disconnects an agent from the window (T-046).
func (s *Supervisor) RemoveAgent(provider string) error {
	return s.afterAgentRegistration(provider, s.store.RemoveComputerAgent(provider))
}

func (s *Supervisor) RequestTaskEdit(r core.TaskEdit) (core.TaskEditStatus, error) {
	status, err := s.store.RequestTaskEdit(r)
	if err == nil && status.State == "pending" {
		select {
		case s.networkWake <- struct{}{}:
		default:
		}
	}
	return status, err
}

func (s *Supervisor) TaskEditStatus(id string) (core.TaskEditStatus, error) {
	return s.store.TaskEditStatus(id)
}

func (s *Supervisor) TaskEditNotices() ([]core.TaskEditNotice, error) {
	return s.store.TaskEditNotices()
}

func (s *Supervisor) AcknowledgeTaskEdit(id, state string) error {
	return s.store.AcknowledgeTaskEdit(id, state)
}

func (s *Supervisor) RenameTask(id, previous, title string) error {
	return s.store.RenameTask(id, previous, title)
}

func (s *Supervisor) SetArchiveDelays(owner, coordinator string) error {
	return s.store.SetArchiveDelays(owner, coordinator)
}

func (s *Supervisor) SetTaskArchive(id, action string, version int64) error {
	if err := s.store.SetTaskArchive(id, action, version); err != nil {
		return err
	}
	s.wakeTaskOutbox()
	return nil
}

// HideNetTask removes a task from the window's list (T-131): another
// computer's task when peer is set, else a finished task of this computer.
func (s *Supervisor) HideNetTask(peer, task string) error {
	if peer == "" {
		return s.store.HideTask(task)
	}
	return s.store.HideNetTask(peer, task)
}

// CancelTask stops a task from the window's stop button. The running worker
// is signalled by the client's cancel watcher and verified like any run.
func (s *Supervisor) CancelTask(id string) error {
	_, err := s.store.CancelTask(id)
	if err == nil {
		s.wakeTaskOutbox()
	}
	if errors.Is(err, core.ErrWorkerMayRun) {
		return errors.New("Задача не закрыта: процесс исполнителя на этом компьютере, возможно, ещё работает или о нём нет данных. Задача осталась как была.")
	}
	return err
}

// AddFeedback records the owner's remark about the program (T-135).
func (s *Supervisor) AddFeedback(project, text, imageType string, image []byte) error {
	_, err := s.store.AddFeedback(core.AudienceOwner, project, text, buildinfo.Version, imageType, image)
	return err
}

// ClearFeedback deletes the remarks already exported (owner, 2026-11-16).
func (s *Supervisor) ClearFeedback() (int, int, error) {
	return s.store.ClearExportedFeedback()
}

// ExportFeedback writes the feedback journal into one zip file (T-135).
func (s *Supervisor) ExportFeedback() (string, int, error) {
	path, n, _, err := s.store.ExportFeedback(core.FeedbackDir(s.root), time.Now())
	return path, n, err
}

// WaitCoordinatorEvent subscribes before reading the durable project cursor.
// The caller keeps polling for notices written by independent processes.
func (s *Supervisor) WaitCoordinatorEvent(ctx context.Context, project string, after int64) error {
	for {
		changed := s.windowChangesSignal()
		ready, err := s.store.HasCoordinatorEvent(ctx, project, after)
		if ready || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-changed:
		}
	}
}
