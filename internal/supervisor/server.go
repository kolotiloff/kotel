package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// serverNetworkTimeout bounds a connection attempt or check from the window.
// It stays below the window route deadline (22 s) and the HTTP server write
// timeout (25 s), so the window always gets an answer.
const serverNetworkTimeout = 18 * time.Second

// Server handles the window's server settings: the broker hosted by this
// client and this computer's connection to a broker.
func (s *Supervisor) Server(_ context.Context, action string, payload json.RawMessage) (any, error) {
	if s.server == nil {
		return nil, errors.New("сервер недоступен в этом клиенте")
	}
	var in struct {
		Choices      modelcatalog.ContextChoices `json:"choices"`
		PreviousName string                      `json:"previous_name"`
		Source       string                      `json:"source"`
		Revision     string                      `json:"revision"`
		Project      string                      `json:"project"`
		Cursor       string                      `json:"cursor"`
		RequestID    string                      `json:"request_id"`
		Broker       string                      `json:"broker"`
		Scope        string                      `json:"scope"`
		Port         int                         `json:"port"`
		Address      string                      `json:"address"`
		Public       string                      `json:"public_address"`
		Device       string                      `json:"device"`
		Code         string                      `json:"code"`
		Name         string                      `json:"name"`
		On           bool                        `json:"on"`
	}
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, errors.New("некорректный запрос")
		}
	}
	ctx, cancel := context.WithTimeout(s.ctx, serverNetworkTimeout)
	defer cancel()
	var transferID string
	var paired *broker.NetworkTeam
	var network broker.Network
	switch action {
	case "storage-refresh", "storage-status", "storage-list", "storage-rules", "storage-clean":
		return s.storageAction(ctx, action, payload)
	case "codex-context":
		result, err := s.server.CodexContext(ctx, broker.CodexContextRequest{Revision: in.Revision, Choices: in.Choices})
		if err != nil {
			return nil, err
		}
		limits := modelcatalog.CodexContextLimits()
		values := modelcatalog.ContextChoices{}
		for model := range limits {
			values[model] = result.Choices.Choice(model)
		}
		return map[string]any{"revision": result.Revision, "network": result.Broker != "", "limits": limits, "choices": values}, nil
	case "update-watch":
		return s.server.WatchUpdates(ctx, in.Cursor)
	case "cancel-update":
		if _, err := s.store.CancelObservedUpdate(in.Device, in.Broker, in.RequestID); err != nil {
			return nil, err
		}
	case "team-create", "team-join", "team-status", "team-paired-policy", "team-paired-leave", "team-rename-network":
		network, _ = s.server.Network()
		if (in.Broker != "" || in.Device != "") && (in.Broker != network.BrokerID || in.Device != network.Self) {
			return nil, broker.ErrNetworkChanged
		}
		if network.Self != "" && network.Self != broker.HostPeer {
			req := broker.NetworkTeamRequest{Action: action, Name: in.Name, Invitation: in.Code}
			if action == "team-rename-network" {
				if in.Broker != network.BrokerID || in.Device != network.Self {
					return nil, broker.ErrNetworkChanged
				}
				req.PreviousName = in.PreviousName
			}
			if action == "team-paired-leave" || action == "team-paired-policy" {
				if in.Broker != network.BrokerID || in.Device != network.Self || in.Revision == "" {
					return nil, broker.ErrNetworkChanged
				}
				if action == "team-paired-leave" {
					req.Action, req.Membership = "team-leave", in.Revision
				} else {
					if !cloudaccess.TeamAssignments() && in.Scope != "deny" {
						return nil, core.ErrRejected
					}
					req.Action = "team-policy"
					req.Grant = &broker.TeamPolicySelection{Revision: in.Revision, Policy: in.Scope, Source: in.Source, Project: in.Project}
				}
			}
			result, err := s.server.PairedTeam(ctx, network, req)
			if err != nil {
				if action != "team-status" {
					return nil, err
				}
				result.Problem = err.Error()
			}
			paired = &result
			break
		}
		if action == "team-paired-policy" || action == "team-paired-leave" {
			return nil, broker.ErrNetworkChanged
		}
		if action == "team-rename-network" {
			if err := s.renameTeamNetwork(in.PreviousName, in.Name); err != nil {
				return nil, err
			}
			break
		}
		if action == "team-status" {
			break
		}
		fallthrough
	case "team-policy", "team-decide":
		if err := s.teamAction(ctx, action, in.Name, in.Address, in.Code, in.Scope, in.Device, in.Project, in.RequestID, in.Revision, in.On); err != nil {
			return nil, err
		}
	case "team-leave":
		if err := s.leaveTeam(ctx, in.Revision); err != nil {
			return nil, err
		}
	case "status":
	case "enable":
		if err := s.server.EnableWith(broker.Settings{Scope: in.Scope, Port: in.Port, PublicAddress: in.Public}); err != nil {
			return nil, err
		}
	case "disable":
		if err := s.server.Disable(); err != nil {
			return nil, err
		}
	case "invite":
		reply, err := s.server.ManageNetwork(ctx, broker.NetworkManageRequest{Action: "invite", Address: in.Address})
		if err != nil {
			return nil, err
		}
		if reply.Invite == nil {
			return nil, errors.New("сервер не выдал приглашение")
		}
		return *reply.Invite, nil
	case "revoke":
		if _, err := s.server.ManageNetwork(ctx, broker.NetworkManageRequest{Action: "device-remove", Device: in.Device}); err != nil {
			return nil, err
		}
	case "rename-device":
		if _, err := s.server.ManageNetwork(ctx, broker.NetworkManageRequest{Action: "device-rename", Device: in.Device, Name: in.Name}); err != nil {
			return nil, err
		}
	case "server-transfer":
		if _, err := s.server.ManageNetwork(ctx, broker.NetworkManageRequest{Action: "server-transfer", Device: in.Device}); err != nil {
			return nil, err
		}
	case "server-transfer-cancel":
		if _, err := s.server.ManageNetwork(ctx, broker.NetworkManageRequest{Action: "server-transfer-cancel"}); err != nil {
			return nil, err
		}
	case "connect":
		if err := s.server.Connect(ctx, in.Code, in.Name); err != nil {
			return nil, err
		}
		// The name given when joining is this computer's name in the network.
		if strings.TrimSpace(in.Name) == "" {
			break
		}
		if err := s.store.SetComputerName(in.Name); err != nil {
			return nil, err
		}
	case "check":
		// The result is part of the status; a failed check is not an error
		// of the request.
		_ = s.server.CheckConnection(ctx)
	case "disconnect":
		if err := s.server.Disconnect(ctx); err != nil {
			return nil, err
		}
	case "rename":
		if err := s.store.SetComputerName(in.Name); err != nil {
			return nil, err
		}
	case "accept":
		if err := s.store.SetNetAccept(in.On); err != nil {
			return nil, err
		}
	case "team-project-policy", "team-project-decide", "share_team_models", "share_team_api":
		n, ok := s.server.Network()
		if !ok {
			return nil, broker.ErrNetworkChanged
		}
		ch, e := s.server.TeamChannel(ctx, n)
		if e != nil || ch.Self != in.Revision {
			return nil, broker.ErrNetworkChanged
		}
		if action == "team-project-policy" || action == "team-project-decide" {
			if err := s.changeProjectAccess(ch, action, in.Scope, in.RequestID, in.On); err != nil {
				return nil, err
			}
			s.notifyWindowChanges()
			break
		}
		mode := localagent.EndpointModeManaged
		if action == "share_team_api" {
			mode = localagent.EndpointModeRemote
		}
		if err := s.store.SetModelSharing(ch.Self, mode, in.On); err != nil {
			return nil, err
		}
		s.notifyEndpointChange()
	case "share_team_agents":
		if in.On && !cloudaccess.TeamAgents() {
			return nil, core.ErrRejected
		}
		if in.On {
			n, ok := s.server.Network()
			if !ok {
				return nil, broker.ErrNetworkChanged
			}
			ch, e := s.server.TeamChannel(ctx, n)
			if e != nil || ch.Self != in.Revision {
				return nil, broker.ErrNetworkChanged
			}
		}
		if err := s.store.SetShareTeamCloud(in.Revision, in.On); err != nil {
			return nil, err
		}
	case "share_workspace_agents", "share_codex", "share_workspace_agent":
		providers := cloudaccess.PersonalProviders()
		if !in.On {
			providers = workspaceProviders
		}
		switch action {
		case "share_codex":
			providers = []string{"codex"}
		case "share_workspace_agent":
			providers = []string{in.Name}
		}
		if err := s.store.SetShareWorkspaceAgents(providers, in.On); err != nil {
			return nil, err
		}
		s.wakeModelProxy()
		s.server.NotifyPresence()
	case "net_full_access":
		if err := s.store.SetNetFullAccess(in.On); err != nil {
			return nil, err
		}
	case "log_share":
		if err := s.store.SetNetLogShare(in.On); err != nil {
			return nil, err
		}
	case "auto_update":
		// Only the owner's window or command line reaches this: no message
		// of the network turns it on (T-277).
		if in.On && !s.autoUpdateSupported() {
			return nil, errors.New(autoUpdateRefusal())
		}
		if err := s.store.SetAutoUpdate(in.On); err != nil {
			return nil, err
		}
	case "send-update":
		var err error
		transferID, err = s.store.RequestPackageUpdate(in.Device, "")
		if err != nil {
			return nil, err
		}
	case "update":
		// Another computer of the network installs the newest signed
		// update (T-078); its answer arrives through the mailbox.
		if _, err := s.store.RequestNetUpdate(in.Device, ""); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("неизвестное действие сервера")
	}
	switch action {
	case "update", "send-update", "cancel-update":
		select {
		case s.networkWake <- struct{}{}:
		default:
		}
		// New windows accept a durable receipt and load the roster separately.
		// An unrelated status read must not turn a committed send into a failure.
		if action == "send-update" && in.Source == "receipt" {
			return core.NetUpdate{Computer: in.Device, ID: transferID, State: core.UpdateWaiting, UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}, nil
		}
		if action == "cancel-update" {
			// The action is durably queued. Status reads have a separate
			// lifetime and cannot turn this acknowledgement into an error.
			return struct{}{}, nil
		}
	case "accept", "rename":
		// The committed choice belongs in the next report immediately.
		s.server.NotifyPresence()
	case "enable", "disable", "connect", "disconnect":
		// The last exchange's problem belongs to the network before the
		// change; the next round reports the new one's.
		s.setNetworkProblem("")
		s.setTaskListProblem(broker.Network{}, "")
		s.server.NotifyPresence()
		s.wakeNetwork()
	}
	st := s.server.Status()
	if paired != nil && (st.Member.BrokerID != network.BrokerID || st.Member.DeviceID != network.Self) {
		return nil, broker.ErrNetworkChanged
	}
	accept, err := s.store.NetAccept()
	if err != nil {
		return nil, err
	}
	share, err := s.store.NetLogShare()
	if err != nil {
		return nil, err
	}
	st.Accept, st.LogShare, st.Network = accept, share, s.networkProblem()
	full, err := s.store.NetFullAccess()
	if err != nil {
		return nil, err
	}
	updates, err := s.store.NetUpdates()
	if err != nil {
		return nil, err
	}
	cancellations, err := s.store.PendingUpdateCancellations()
	if err != nil {
		return nil, err
	}
	// Project the same replies used by notices onto the broker's presence
	// snapshot so both change in this response, before the next report.
	byPeer := make(map[string]core.NetUpdate, len(updates))
	for _, update := range updates {
		byPeer[update.Computer] = update
	}
	now := time.Now()
	for i := range st.Peers {
		peer := &st.Peers[i]
		peer.Version, peer.UpdatePending = byPeer[peer.ID].PeerUpdateState(peer.Version, peer.UpdatePending, peer.UpdateRequestID, peer.Age, now)
	}
	auto, err := s.store.AutoUpdate()
	if err != nil {
		return nil, err
	}
	team, err := s.teamView()
	if err != nil {
		return nil, err
	}
	shares := map[string]bool{}
	own := map[string]bool{}
	for _, provider := range cloudaccess.PersonalProviders() {
		shared, err := s.store.ShareWorkspaceAgent(provider)
		if err != nil {
			return nil, err
		}
		shares[provider] = shared
	}
	if accept {
		for provider, shared := range shares {
			if !shared {
				continue
			}
			if agent, e := s.store.WorkspacePresence(provider); e == nil {
				_, own[provider] = s.workspaceLauncher(agent)
			}
		}
	}
	cat := s.store.TeamCatalog()
	return serverView{ProjectPolicy: s.store.TeamProjectPolicy(cat.Channel.Self), ProjectRequest: s.pendingProject(cat.Channel.Self), TeamProjects: s.store.TeamWorkspaces(cat), ModelSharing: s.store.ModelSharing(cat.Channel.Self), PersonalCloud: len(shares) > 0, TeamAssignments: cloudaccess.TeamAssignments(), TeamCloud: cloudaccess.TeamAgents(), TaskListError: s.taskListProblem(), TeamSourceID: cat.Channel.Self, TeamSources: cat.Sources, ShareTeamAgents: s.store.ShareTeamCloud(cat.Channel.Self), SharedAgents: shares, OwnAgents: own, OwnCodex: own["codex"], ShareCodex: shares["codex"], PairedTeam: paired, Team: team, Status: st, NetFullAccess: full, Updates: updates, UpdateCancellations: cancellations, AutoUpdate: auto, AutoUpdateSupported: s.autoUpdateSupported()}, nil
}

// presence describes this computer's agents for its network: the agent
// programs with their running and waiting tasks, and the coordinator.
func (s *Supervisor) presence() (broker.Presence, error) {
	agents, coordinator, err := s.store.Presence()
	if err != nil {
		return broker.Presence{}, err
	}
	p := broker.Presence{Agents: []broker.PresenceAgent{}, Coordinator: clipName(coordinator), Version: buildinfo.Version}
	if pending, ok, err := s.store.PendingUpdate(); err == nil && ok {
		p.UpdatePending, p.UpdateRequestID = true, pending.ID
		p.UpdateInstalling = s.updateBusy()
	}
	networkFull, err := s.store.NetFullAccess()
	if err != nil {
		return broker.Presence{}, err
	}
	for _, a := range agents {
		if core.IsAgentCLI(a.Agent) && resolveCLIPath(a.CLI) == "" {
			continue
		}
		pa := broker.PresenceAgent{Agent: a.Agent, Running: a.Running, Waiting: a.Waiting, Authenticated: s.agentAuthentication.confirmed(a, time.Now())}
		pa.DefaultAccess = "standard"
		if networkFull && a.FullAccess {
			pa.DefaultAccess = "full"
		}
		if pa.Authenticated {
			_, pa.SplitWorkspace = s.workspaceLauncher(a)
		}
		if len(a.Models) > 0 {
			pa.Models = a.Models
		}
		if l := a.Limit; l != nil {
			pa.Limit = &broker.PresenceLimit{State: l.State, UsedPercent: l.UsedPercent, Window: l.Window, ResetsAt: l.ResetsAt, ObservedAt: l.ObservedAt, Source: l.Source}
			for _, w := range l.Windows {
				pa.Limit.Windows = append(pa.Limit.Windows, broker.PresenceLimitWindow{Window: w.Window, UsedPercent: w.UsedPercent, ResetsAt: w.ResetsAt})
			}
		}
		p.Agents = append(p.Agents, pa)
	}
	apiHarnesses := s.apiHarnesses()
	p.LocalModels = s.buildPresenceLocalModels()
	if localAgents, err := s.store.ListLocalAgents(); err == nil {
		epByID := map[string]localagent.EndpointConfig{}
		if eps, epErr := s.store.ListLocalEndpoints(); epErr == nil {
			for _, ep := range eps {
				epByID[ep.ID] = ep
			}
		}
		// Do not advertise saved selectors for a file model omitted by the host.
		// Keep the saved settings intact for when its engine becomes available.
		published := make(map[string]bool, len(p.LocalModels))
		for _, m := range p.LocalModels {
			published[m.ID] = true
		}
		hidden := make(map[string]bool)
		for _, la := range localAgents {
			ep := epByID[la.EndpointID]
			if ep.Mode == localagent.EndpointModeManaged && !published[ep.ID] {
				hidden[la.ID] = true
			}
		}
		if len(hidden) != 0 {
			for i, provider := range p.Agents {
				if provider.Agent == "local" {
					p.Agents[i].Models = slices.DeleteFunc(slices.Clone(provider.Models), func(selector string) bool {
						id, _, _ := strings.Cut(selector, "[")
						return hidden[id]
					})
				}
			}
		}
		for _, la := range localAgents {
			if la.Disabled || hidden[la.ID] {
				continue
			}
			if len(p.LocalAgents) >= 32 {
				break
			}
			ep := epByID[la.EndpointID]
			model := la.Model
			if model == "" {
				model = ep.Model
			}
			// A proxy is not another hosted model. Advertise its existing network
			// reference so the picker can look up the hosting peer's inventory.
			var binding string
			if _, _, ok := localagent.ParseNetworkEndpointID(ep.ID); ok && ep.Mode == localagent.EndpointModeNetworkProxy && len(ep.ID) <= 144 {
				binding = ep.ID
			}
			p.LocalAgents = append(p.LocalAgents, broker.PresenceLocalAgent{
				NetworkEndpoint: binding, DefaultHarness: la.DefaultHarness,
				ID:       la.ID,
				Name:     la.Name,
				Model:    model,
				Endpoint: ep.Name,
				Harness:  cmp.Or(la.Harness, "kotel"),
				Effort:   advertisedEffort(la),
				ReadOnly: la.ReadOnly,
			})
		}
		installed := apiHarnesses[1:]
		addPairedHarnesses(&p, localAgents, installed)
		s.addNetworkHarnesses(&p, localAgents, installed, networkFull)
	}
	// A computer that joined before its window kept the joining name takes
	// it now, instead of reporting the system's name over it (D-061).
	if s.server != nil {
		if joined := s.server.MemberName(); joined != "" {
			_ = s.store.AdoptComputerName(joined)
		}
	}
	if name, err := s.store.ComputerName(); err == nil {
		p.Name = clipName(name)
	}
	// The lasting id lets tasks follow this computer into another network
	// (T-132).
	if id, err := s.store.ComputerID(); err == nil {
		p.Computer = id
	}
	// What has not left yet, so the others see late replies (T-150).
	if b, err := s.store.OutboxBacklog(); err == nil {
		p.Outbox = &broker.PresenceOutbox{Waiting: b.Waiting, OldestAge: b.OldestAge}
	}
	// The workers running other computers' tasks, so their coordinators can
	// tell a quiet worker from a gone one (T-149).
	live := s.tasks.workers()
	ids := make([]string, 0, len(live))
	for id := range live {
		ids = append(ids, id)
	}
	if origins, err := s.store.OriginTasks(ids); err == nil {
		w := &broker.PresenceWorkers{Runs: []broker.PresenceRun{}}
		for id, origin := range origins {
			if len(w.Runs) < 64 {
				w.Runs = append(w.Runs, broker.PresenceRun{Task: origin, OutputAge: min(live[id], 400*24*3600)})
			}
		}
		p.Workers = w
	}
	// Readiness for other computers' tasks (T-070): left out if it cannot
	// be read, so the others see it as unknown rather than wrong.
	if accept, err := s.store.NetAccept(); err == nil {
		if projects, err := s.store.Projects(); err == nil {
			launcher, canLaunch := s.currentLauncher().(TaskLauncher)
			ready := &broker.PresenceReady{
				NativeTools: len(cloudaccess.NativeProviders) > 0, WorkspaceTools: len(cloudaccess.PersonalProviders()) > 0, Accept: accept, Projects: []string{},
				LauncherDisabled: !canLaunch || !launcher.TasksEnabled(), SharedHistory: true, SharedReports: true,
			}
			for _, pr := range projects {
				if pr.Folder != "" && len(ready.Projects) < 64 && len([]rune(pr.Name)) <= broker.MaxDeviceName {
					ready.Projects = append(ready.Projects, pr.Name)
				}
			}
			for _, a := range p.LocalAgents {
				if a.Harness == "kotel" && localagent.IsDustModel(a.Model) {
					ready.Sand3D = true
					break
				}
			}
			ready.APIHarnesses = append(apiHarnesses, core.ExplicitBilling)
			if s.server != nil {
				if n, ok := s.server.Network(); ok {
					if v, e := s.store.OpenAISettings(); e == nil && v.RemoteEnabled(n) {
						ready.OpenAI = &broker.OpenAIGrant{Devices: []string{n.Self}, Route: v.Route, Harness: v.Harness, Models: v.Models[:min(len(v.Models), 64)]}
					}
				}
			}
			p.Ready = ready
		}
	}
	// Token usage of the last days, for the others' statistics (T-076);
	// the broker client sends it only when it changed.
	if days, err := s.store.UsageDaily(core.UsageDayStart(time.Now(), 1-core.MaxUsageDays), time.Local); err == nil {
		u := &broker.PresenceUsageReport{Days: make([]broker.PresenceUsage, 0, len(days))}
		for _, day := range days {
			u.Days = append(u.Days, broker.PresenceUsage(day))
		}
		p.Usage = u
	}
	return p, nil
}

// clipName keeps a name within the broker's limit for device names.
func clipName(name string) string {
	runes := []rune(name)
	if len(runes) > broker.MaxDeviceName {
		runes = runes[:broker.MaxDeviceName]
	}
	return string(runes)
}

// serverView is the «Сервер» tab: the network status and this computer's
// settings for other computers' tasks.
type serverView struct {
	ProjectPolicy   string               `json:"team_project_policy"`
	ProjectRequest  *projectPrompt       `json:"team_project_request,omitempty"`
	TeamProjects    []core.TeamWorkspace `json:"team_projects,omitempty"`
	ModelSharing    core.ModelSharing    `json:"team_model_sharing"`
	TeamAssignments bool                 `json:"team_assignments_enabled,omitempty"`
	PersonalCloud   bool                 `json:"personal_cloud_enabled,omitempty"`
	TeamCloud       bool                 `json:"team_cloud_enabled,omitempty"`
	TaskListError   string               `json:"task_list_error,omitempty"`
	TeamSourceID    string               `json:"team_source_id,omitempty"`
	TeamSources     []broker.TeamSource  `json:"team_sources,omitempty"`
	ShareTeamAgents bool                 `json:"share_team_agents,omitempty"`
	SharedAgents    map[string]bool      `json:"shared_workspace_agents"`
	OwnAgents       map[string]bool      `json:"own_workspace_agents"`
	OwnCodex        bool                 `json:"own_workspace_codex,omitempty"`
	Team            teamView             `json:"team"`
	PairedTeam      *broker.NetworkTeam  `json:"paired_team,omitempty"`
	broker.Status
	// NetFullAccess: tasks of other computers may use «Любые команды» (T-094).
	NetFullAccess bool `json:"net_full_access"`
	ShareCodex    bool `json:"share_codex"`
	// Updates are the last update requests to the other computers (T-078).
	Updates []core.NetUpdate `json:"updates"`
	// UpdateCancellations are exact requests awaiting processing.
	UpdateCancellations []core.PendingUpdateCancellation `json:"update_cancellations"`
	// AutoUpdate: this computer installs new releases by itself (T-277).
	AutoUpdate          bool `json:"auto_update"`
	AutoUpdateSupported bool `json:"auto_update_supported"`
}

func autoUpdateRefusal() string {
	if updateOS == "darwin" {
		return "На Mac автообновление пока недоступно: программа обновляется кнопкой в окне."
	}
	return "Этот фоновый клиент не умеет обновляться сам: перезапустите его из окна программы."
}

// The broker limits the general model list to 12 selectors. The per-model
// inventory also carries the choices for larger installations.
func addPairedHarnesses(p *broker.Presence, agents []localagent.AgentConfig, installed []string) {
	for i := range p.Agents {
		a := &p.Agents[i]
		if a.Agent != "local" {
			continue
		}
		for _, choice := range core.PairedHarnessChoices(agents, installed) {
			if len(p.LocalAgents) >= 32 {
				return
			}
			for j := range p.LocalModels {
				m := &p.LocalModels[j]
				if m.ID != choice.EndpointID || !localagent.AllowsMyNetwork(m.ShareScope) || len(m.AgentIDs) >= 32 {
					continue
				}
				p.LocalAgents = append(p.LocalAgents, broker.PresenceLocalAgent{ID: choice.ID, Name: choice.Name, Model: cmp.Or(choice.Model, m.Model), Endpoint: m.Name, Harness: choice.Harness})
				m.AgentIDs = append(m.AgentIDs, choice.ID)
				if len(a.Models) < 12 {
					a.Models = append(a.Models, choice.ID)
				}
				break
			}
		}
	}
}

// Publish available network bindings even on a project PC with no local
// engine, model or saved worker. The selector is verified again on receipt.
func (s *Supervisor) addNetworkHarnesses(p *broker.Presence, saved []localagent.AgentConfig, installed []string, networkFull bool) {
	if len(p.LocalAgents) >= 32 {
		return
	}
	idx := slices.IndexFunc(p.Agents, func(a broker.PresenceAgent) bool { return a.Agent == "local" })
	if idx < 0 {
		if !s.store.LocalWorkerMissing() {
			return
		}
		installed = nil
	}
	peers, err := s.store.NetPeers()
	if err != nil {
		return
	}
	for _, snap := range core.NetworkHarnessChoices(peers, s.store.TeamCatalog(), saved, installed) {
		if len(p.LocalAgents) >= 32 {
			break
		}
		if idx < 0 {
			idx = len(p.Agents)
			mode := "standard"
			if networkFull {
				mode = "full"
			}
			p.Agents = append(p.Agents, broker.PresenceAgent{Agent: "local", DefaultAccess: mode})
		}
		a := snap.Agent
		p.LocalAgents = append(p.LocalAgents, broker.PresenceLocalAgent{ID: a.ID, Name: a.Harness, Model: a.Model, Endpoint: a.Name, NetworkEndpoint: a.EndpointID, Harness: a.Harness})
		if len(p.Agents[idx].Models) < core.MaxAgentModels {
			p.Agents[idx].Models = append(p.Agents[idx].Models, a.ID)
		}
	}
}
