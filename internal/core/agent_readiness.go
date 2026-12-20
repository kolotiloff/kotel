package core

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// AgentModelOption keeps the exact launch selector separate from the
// underlying model and harness of a local binding.
type AgentModelOption struct {
	modelcatalog.Option
	RuntimeModel string `json:"runtime_model,omitempty"`
	Harness      string `json:"harness,omitempty"`
}

// AgentSummary is one agent of a computer as list_agents shows it.
type AgentSummary struct {
	DefaultHarness  string   `json:"default_harness,omitempty"`
	SplitWorkspace  bool     `json:"split_workspace,omitempty"`
	WorkspaceModels []string `json:"workspace_models,omitempty"`
	AgentName       string   `json:"agent_name,omitempty"`
	Agent           string   `json:"agent"`
	Profile         string   `json:"profile"`
	// Running counts known active tasks of this project on this agent.
	Running int `json:"running"`
	// Waiting counts known tasks of this project waiting for an answer.
	Waiting int `json:"waiting"`
	// Models are exact selectors for start_task on this computer.
	Models       []string           `json:"models"`
	ModelOptions []AgentModelOption `json:"model_options,omitempty"`
	// Limit is the last usage-limit state the agent reported (T-044).
	Limit *AgentLimit `json:"limit,omitempty"`
	// FullAccess: the owner allowed this agent any command (T-054). Only
	// known for this computer.
	FullAccess bool `json:"full_access,omitempty"`
	// ModelsNote and LimitNote explain an empty models list and a missing
	// limit (T-093).
	ModelsNote string `json:"models_note,omitempty"`
	LimitNote  string `json:"limit_note,omitempty"`
}

// explain fills the notes of an agent with no models or no limit (T-093).
func (a *AgentSummary) explain() {
	a.AgentName = adapters.ProviderTitle(a.Agent)
	for _, o := range modelcatalog.Describe(a.Agent, a.Models) {
		a.ModelOptions = append(a.ModelOptions, AgentModelOption{Option: o})
	}
	if a.Agent == "openai" {
		a.AgentName = "OpenAI API"
		return
	}
	if len(a.Models) == 0 && a.Agent != "claude" {
		a.ModelsNote = "the owner listed no models for this agent on that computer (window, agent settings): leave model out to use the agent's own default"
	}
	if a.Limit == nil {
		a.LimitNote = "no limit reported yet: it appears after a worker task of this agent on that computer"
		if a.Agent == "codex" {
			a.LimitNote = "Codex limit not checked yet on that computer: Kotel 0.80 or newer reads it from the Codex account every 10 minutes, without a model call"
		}
	}
}

// LocalModelBinding is the public subset shared by the paired roster
// and this computer's local agent records.
type LocalModelBinding struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Model   string `json:"model"`
	Harness string `json:"harness"`
}

func (c *ComputerSummary) describeLocalBindings(tx *sql.Tx) error {
	if !slices.ContainsFunc(c.Agents, func(a AgentSummary) bool { return a.Agent == "local" && len(a.Models) > 0 }) {
		return nil
	}
	rows, err := tx.Query(`SELECT a.id,a.name,COALESCE(NULLIF(TRIM(a.model),''),e.model),a.harness
			FROM local_agents a JOIN local_endpoints e ON e.id=a.endpoint_id WHERE a.disabled=0`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bindings []LocalModelBinding
	for rows.Next() {
		var b LocalModelBinding
		if err := rows.Scan(&b.ID, &b.Name, &b.Model, &b.Harness); err != nil {
			return err
		}
		bindings = append(bindings, b)
	}
	c.DescribeLocalAgents(bindings)
	return rows.Err()
}

// DescribeLocalAgents labels only an executor's existing launch selectors.
// Never synthesize a launch choice from a host's inventory.
func (c *ComputerSummary) DescribeLocalAgents(bindings []LocalModelBinding) {
	for i := range c.Agents {
		a := &c.Agents[i]
		if a.Agent != "local" {
			continue
		}
		byID := make(map[string]LocalModelBinding, len(bindings))
		for _, b := range bindings {
			byID[b.ID] = b
		}
		a.ModelOptions = nil
		for _, selector := range a.Models {
			id, _, err := modelcatalog.Resolve("local", selector)
			if err != nil || id == "" {
				continue
			}
			if b, ok := byID[id]; ok {
				a.ModelOptions = append(a.ModelOptions, AgentModelOption{
					Option:  modelcatalog.Option{Model: selector, Name: cmp.Or(b.Name, b.Model, id)},
					Harness: cmp.Or(b.Harness, "kotel"), RuntimeModel: b.Model,
				})
			}
		}
	}
}

// ComputerSummary is one computer as list_agents shows it for a project.
type ComputerSummary struct {
	WorkspaceTools bool           `json:"workspace_tools,omitempty"`
	Computer       string         `json:"computer"`
	Name           string         `json:"name"`
	This           bool           `json:"this"`
	Online         bool           `json:"online"`
	Folder         string         `json:"folder,omitempty"`
	Agents         []AgentSummary `json:"agents"`
	// Reconnecting: see NetPeer.Reconnecting (T-092).
	Reconnecting bool   `json:"reconnecting,omitempty"`
	Note         string `json:"note,omitempty"`
	// AcceptsTasks and HasProject are another computer's readiness as it
	// reported it (T-070); left out when it did not report them.
	AcceptsTasks *bool `json:"accepts_tasks,omitempty"`
	HasProject   *bool `json:"has_project,omitempty"`
	// LauncherDisabled is reported by a reachable peer that cannot start workers.
	LauncherDisabled bool `json:"launcher_disabled,omitempty"`
	// OutboxDelayed: the computer's oldest unsent message has waited this
	// many minutes (T-150).
	OutboxDelayed int `json:"outbox_delayed_minutes,omitempty"`
	// Version is the Messenger version the computer runs (T-158); empty
	// for another computer that did not report it.
	Version string `json:"messenger_version,omitempty"`
	// UpdatePending: the computer is waiting to install a Messenger update
	// and takes no new tasks (T-155).
	UpdatePending bool `json:"update_pending,omitempty"`
	// UpdateAvailable: a newer release than Version exists (T-158). The
	// coordinator's server sets it from this computer's update channel.
	UpdateAvailable bool `json:"update_available,omitempty"`
	// Server: this computer runs the network's server (T-036). It is still
	// an ordinary computer: its agents take tasks like any other's.
	Server bool `json:"server,omitempty"`
}

// ProjectAgents lists the computers for a project: this one, then the other
// computers of its network with the agents they reported. A computer without
// the project's folder refuses the project's tasks (D-025); for another
// computer that is only known when it answers.
func (s *Store) ProjectAgents(project string) (map[string]any, error) {
	var c ComputerSummary
	var catalog, apiModels map[string][]string
	defaults := map[string]string{}
	type agentOnComputer struct{ computer, agent string }
	activity := map[agentOnComputer]AgentSummary{}
	err := s.tx(func(tx *sql.Tx) error {
		computer, err := localComputer(tx)
		if err != nil {
			return err
		}
		name, err := computerName(tx)
		if err != nil {
			return err
		}
		catalog, err = coordinatorModelLists(tx, computer)
		if err != nil {
			return err
		}
		apiModels, err = openAIChoices(tx, catalog["codex"], defaults)
		if err != nil {
			return err
		}
		c = ComputerSummary{Computer: computer, Name: name, This: true, Online: true, Agents: []AgentSummary{}, Version: buildinfo.Version}
		// The hosting computer is "host" in its own network (broker.HostPeer).
		var self string
		if err := tx.QueryRow(`SELECT COALESCE((SELECT value FROM meta WHERE key='net_self'),'')`).Scan(&self); err != nil {
			return err
		}
		c.Server = self == "host"
		c.WorkspaceTools = len(cloudaccess.PersonalProviders()) > 0
		if pending, err := hasPendingUpdate(tx); err != nil {
			return err
		} else {
			c.UpdatePending = pending
		}
		err = tx.QueryRow(`SELECT folder FROM project_folders WHERE project=? AND computer=?`, project, computer).Scan(&c.Folder)
		if errors.Is(err, sql.ErrNoRows) {
			c.Note = "no folder for this project on this computer; it refuses the project's tasks"
		} else if err != nil {
			return err
		}
		if c.UpdatePending {
			c.Note = strings.TrimSpace("waiting to install a Kotel update: it takes no new tasks. " + c.Note)
		}
		broker, err := metaValue(tx, "net_broker")
		if err != nil {
			return err
		}
		query := `SELECT computer,CASE WHEN provider='codex' AND cli_path GLOB ? THEN 'openai' ELSE provider END,COUNT(CASE WHEN state='running' THEN 1 END),
 COUNT(CASE WHEN state IN ('waiting_coordinator','waiting_owner') THEN 1 END)
 FROM tasks WHERE project=? AND state IN ('running','waiting_coordinator','waiting_owner')
 AND (remote_peer IS NULL OR remote_broker=?) GROUP BY 1,2`
		if err := s.visitProjectTaskRows(tx, project, query, []any{apiBinding + "*", project, broker}, func(rows *sql.Rows) error {
			for rows.Next() {
				var key agentOnComputer
				var counts AgentSummary
				if err := rows.Scan(&key.computer, &key.agent, &counts.Running, &counts.Waiting); err != nil {
					return err
				}
				activity[key] = counts
			}
			return rows.Err()
		}); err != nil {
			return err
		}
		shared, err := projectNetTasks(tx, project, s.split != nil, nil)
		if err != nil {
			return err
		}
		for _, peer := range shared {
			if peer.Age < 0 || peer.Age > PeerFresh {
				continue
			}
			for _, task := range peer.Tasks {
				key := agentOnComputer{peer.Peer, task.Agent}
				if task.RunsOnPeer != "" {
					key.computer = task.RunsOnPeer
				}
				counts := activity[key]
				switch task.State {
				case "running":
					counts.Running++
				case "waiting_coordinator", "waiting_owner":
					counts.Waiting++
				}
				activity[key] = counts
			}
		}
		rows, err := tx.Query(`SELECT a.provider,a.profile,a.models,a.limit_state,a.full_access,a.cli_path FROM computer_agents a WHERE a.computer=? AND a.paused=0 ORDER BY a.provider`, computer)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a AgentSummary
			var models, limit, cli string
			if err := rows.Scan(&a.Agent, &a.Profile, &models, &limit, &a.FullAccess, &cli); err != nil {
				return err
			}
			// Keep the settings for reinstall, but do not offer an absent
			// executable for new work. Never stat paths belonging to peers.
			if IsAgentCLI(a.Agent) && platform.ExecutablePath(grokBuildCLI(a.Agent, cli)) == "" {
				continue
			}
			counts := activity[agentOnComputer{computer, a.Agent}]
			a.Running, a.Waiting = counts.Running, counts.Waiting
			a.Models = splitModels(models)
			a.Limit = limitView(parseAgentLimit(limit), time.Now())
			a.explain()
			c.Agents = append(c.Agents, a)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return c.describeLocalBindings(tx)
	})
	if err != nil {
		return nil, err
	}
	// T-150: this computer's own replies may be late too.
	if b, err := s.OutboxBacklog(); err != nil {
		return nil, err
	} else if b.Waiting > 0 && time.Duration(b.OldestAge)*time.Second >= OutboxDelayedAfter {
		c.OutboxDelayed = b.OldestAge / 60
	}
	addAPI := func(c *ComputerSummary, host string) {
		a := activity[agentOnComputer{c.Computer, "openai"}]
		a.Agent, a.Models = "openai", apiModels[host]
		a.DefaultHarness = defaults[host]
		if len(a.Models) > 0 || a.Running+a.Waiting > 0 {
			a.explain()
			c.Agents = append(c.Agents, a)
		}
	}
	addAPI(&c, "local")
	list := []ComputerSummary{c}
	peers, err := s.NetPeers()
	if err != nil {
		return nil, err
	}
	for _, p := range peers {
		o := ComputerSummary{Computer: p.ID, Name: p.Name, Online: p.Age >= 0 && p.Age <= PeerFresh, Agents: []AgentSummary{}, Version: p.Version, UpdatePending: p.UpdatePending, Server: p.Host,
			Note: "another computer of the network: it runs the task only if its owner allows tasks from other computers and it has this project's folder; otherwise the task fails with its reason"}
		if r := p.Ready; r != nil {
			has := false
			for _, name := range r.Projects {
				has = has || name == project
			}
			accept := r.Accept
			o.AcceptsTasks, o.HasProject = &accept, &has
			o.LauncherDisabled = o.Online && r.LauncherDisabled
			o.WorkspaceTools = r.WorkspaceTools && (len(cloudaccess.NativeProviders) == 0 || r.NativeTools) && len(cloudaccess.PersonalProviders()) > 0
			switch {
			case o.LauncherDisabled:
				o.Note = "task launching is disabled on this computer: queued tasks cannot start while it stays disabled"
			case !accept:
				o.Note = "its owner turned off tasks from other computers: a task started there fails"
			case !has:
				o.Note = "it has no project named exactly like this one with a folder (projects are matched by their exact name on every computer): a task started there fails"
			default:
				o.Note = ""
			}
		}
		if o.UpdatePending {
			o.Note = strings.TrimSpace("waiting to install a Kotel update: it takes no new tasks. " + o.Note)
		}
		for _, a := range p.Agents {
			models := a.Models
			if a.Agent != "local" && usesCoordinatorModels(p.Version) {
				models = catalog[a.Agent]
			}
			if models == nil {
				models = []string{}
			}
			counts := activity[agentOnComputer{p.ID, a.Agent}]
			as := AgentSummary{Agent: a.Agent, Running: counts.Running, Waiting: counts.Waiting, Models: models, Limit: limitView(a.Limit, time.Now())}
			if cloudaccess.Workspace(a.Agent, false) && (!cloudaccess.Native(a.Agent) || p.Ready != nil && p.Ready.NativeTools) && a.SplitWorkspace && a.Authenticated && o.Online && !o.UpdatePending && p.Ready != nil && p.Ready.Accept && !p.Ready.LauncherDisabled {
				as.SplitWorkspace = true
				as.WorkspaceModels = a.Models
			}
			as.explain()
			o.Agents = append(o.Agents, as)
		}
		addAPI(&o, p.ID)
		if p.Ready == nil {
			o.Note = "it runs an older version of Kotel that does not say whether it takes tasks or has this project's folder; a task there fails with its reason if not. Its folder path is never shown here."
		}
		if p.Reconnecting {
			o.Reconnecting = true
			o.Note = strings.TrimSpace("reconnecting after a restart: a task for it is accepted and waits on the server until it is back. " + o.Note)
		}
		if o.Online {
			o.OutboxDelayed = p.OutboxDelayedMinutes()
		}
		list = append(list, o)
	}
	for _, src := range s.TeamCatalog().Sources {
		if len(src.Agents) == 0 {
			continue
		}
		no := false
		m := ComputerSummary{Computer: src.ID, Name: src.Name, Online: true, AcceptsTasks: &no, HasProject: &no, Note: "Team agent source only. Use agent_computer with a project on your own computer or network."}
		for _, a := range src.Agents {
			m.Agents = append(m.Agents, AgentSummary{Agent: a.Agent, AgentName: adapters.ProviderTitle(a.Agent), SplitWorkspace: true, WorkspaceModels: a.Models})
		}
		list = append(list, m)
	}
	roster, err := s.TeamRoster()
	if err != nil {
		return nil, err
	}
	for _, p := range roster.eligible(project) {
		yes := true
		list = append(list, ComputerSummary{Computer: p.ID, Name: p.Network + " / " + p.Name, Online: true, AcceptsTasks: &yes, HasProject: &yes, Agents: []AgentSummary{{Agent: "claude", AgentName: adapters.ProviderTitle("claude"), Profile: "messenger-only", Models: p.Models}}, Note: "Team executor. Admission and checkout belong to the receiving network."})
	}
	out := map[string]any{"project": project, "computers": list}
	// Coordinator feedback 2026-11-10: the free machines without a wait.
	if idle := idleComputers(list); len(idle) > 0 {
		out["idle_computers"] = idle
	}
	if note, err := s.networkStale(time.Now()); err != nil {
		return nil, err
	} else if note != "" {
		out["network_note"] = note
	}
	return out, nil
}

// idleComputers names the online computers that can take this project's
// tasks and have no known running task of this project.
func idleComputers(list []ComputerSummary) []string {
	var out []string
	for _, c := range list {
		if !c.Online || c.Reconnecting || c.UpdatePending || c.LauncherDisabled || (c.This && c.Folder == "") ||
			(c.AcceptsTasks != nil && !*c.AcceptsTasks) || (c.HasProject != nil && !*c.HasProject) || len(c.Agents) == 0 {
			continue
		}
		busy := false
		for _, a := range c.Agents {
			busy = busy || a.Running > 0
		}
		if !busy {
			out = append(out, c.Name)
		}
	}
	return out
}

// netStaleAfter is how long the list of the network's computers may go
// without a refresh before list_agents says it is out of date (row 24).
const netStaleAfter = 2 * time.Minute

// networkStale explains why every other computer looks offline when this
// computer's client has not refreshed the network's list for a while.
func (s *Store) networkStale(at time.Time) (string, error) {
	var broker, newest string
	if err := s.db.QueryRow(`SELECT COALESCE((SELECT value FROM meta WHERE key='net_broker'),''),COALESCE((SELECT MAX(updated_at) FROM net_peers),'')`).Scan(&broker, &newest); err != nil {
		return "", err
	}
	if broker == "" || newest == "" {
		return "", nil
	}
	when, err := time.Parse(time.RFC3339Nano, newest)
	if err != nil || at.Sub(when) < netStaleAfter {
		return "", nil
	}
	return fmt.Sprintf("this computer has not heard from the server for %d minutes (Kotel is not running there, or the link to the server is down), so online and the states of other computers' tasks are out of date; tell the owner", int(at.Sub(when)/time.Minute)), nil
}

// Default model selections are researched starting points (T-171), not entitlements.
var (
	DefaultClaudeModels = modelcatalog.Defaults("claude")
	DefaultCodexModels  = modelcatalog.Defaults("codex")
	DefaultCursorModels = modelcatalog.Defaults("cursor")
)

const (
	previousCodexDefaults   = "gpt-6-luna[effort=high]\ngpt-6.1-sol[effort=medium]\ngpt-6-astra[effort=medium]\ngpt-6-astra[effort=high]"
	previousCodex62Defaults = "gpt-6-luna[effort=high]\ngpt-6.2-sol[effort=low]\ngpt-6.2-sol[effort=medium]\ngpt-6.2-sol[effort=high]\ngpt-6.2-astra[effort=medium]\ngpt-6.2-astra[effort=high]"
)

// IdleComputers names the computers where a task of these events stopped
// and that run no task of the project now (coordinator list row 31), so
// machines do not stand still between tasks unnoticed.
func (s *Store) IdleComputers(project string, events []TaskEvent) ([]string, error) {
	var completed []string
	for _, e := range events {
		if idleKinds[e.Kind] {
			completed = append(completed, e.TaskID)
		}
	}
	if len(completed) == 0 {
		return nil, nil
	}
	scoped, err := s.projectStore(project)
	if err != nil {
		return nil, err
	}
	// A report is already committed by this point. Reading its computer
	// must not wait for a writer just to populate the optional idle list.
	ctx := context.Background()
	options := &sql.TxOptions{ReadOnly: true}
	machine, err := s.db.BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	defer machine.Rollback()
	tasks := machine
	if scoped != s {
		tasks, err = scoped.db.BeginTx(ctx, options)
		if err != nil {
			return nil, err
		}
		defer tasks.Rollback()
	}
	self, err := metaValue(machine, "computer_id")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range completed {
		var computer string
		if err := tasks.QueryRow(`SELECT computer FROM tasks WHERE id=? AND project=?`, id, project).Scan(&computer); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, err
		}
		if seen[computer] {
			continue
		}
		seen[computer] = true
		var running bool
		if err := tasks.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks WHERE project=? AND computer=? AND state='running' AND COALESCE(origin_broker,'')='')`, project, computer).Scan(&running); err != nil {
			return nil, err
		}
		if running {
			continue
		}
		name := peerName(machine, computer)
		if computer == self {
			if name, err = computerName(machine); err != nil {
				return nil, err
			}
		}
		out = append(out, name)
	}
	return out, nil
}
