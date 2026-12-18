package core

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Split tasks retain their cloud provider for accounting. The launch binding
// is deliberately not an executable path. A client unaware of this route
// must never fall back to the locally installed agent.
const workspaceStartKind = "start_with_agent_host"

func agentHostPrefix(provider string) string { return "kotel:" + provider + "@" }

func (t Task) AgentHost() string {
	if IsAgentCLI(t.Provider) && strings.HasPrefix(t.CLI, agentHostPrefix(t.Provider)) {
		if t.TeamProject() != "" {
			return "local"
		}
		return strings.TrimPrefix(t.CLI, agentHostPrefix(t.Provider))
	}
	return ""
}

func remoteAgentHost(tx *sql.Tx, r StartTaskRequest) (NetPeer, string, error) {
	reject := fmt.Errorf("%w: этот агент недоступен для работы с проектом на другом компьютере", ErrRejected)
	if !cloudaccess.Workspace(r.Provider, broker.IsTeamSource(r.AgentComputer)) || !IsAgentCLI(r.Provider) || r.Model == "" || r.teamCheckout != "" || isChatCoordinatorRequest(r.Text) {
		return NetPeer{}, "", reject
	}
	if broker.IsTeamSource(r.AgentComputer) {
		p, _ := teamCatalog(tx).Source(r.AgentComputer)
		for _, a := range p.Agents {
			if a.Agent == r.Provider && slices.Contains(a.Models, r.Model) {
				return NetPeer{ID: p.ID, Name: p.Name}, p.ID, nil
			}
		}
		return NetPeer{}, "", reject
	}
	broker, err := metaValue(tx, "net_broker")
	if err != nil {
		return NetPeer{}, "", err
	}
	p, ok, err := netPeer(tx, r.AgentComputer)
	if err != nil {
		return NetPeer{}, "", err
	}
	if broker == "" || !netRef.MatchString(p.ID) || !ok || p.Age < 0 || p.Age > PeerFresh || p.Reconnecting || p.UpdatePending || p.Ready == nil || cloudaccess.Native(r.Provider) && !p.Ready.NativeTools || !p.Ready.Accept || p.Ready.LauncherDisabled || strings.ContainsAny(p.ID, ":/\\?#%") {
		return NetPeer{}, "", reject
	}
	allowed := false
	for _, a := range p.Agents {
		if a.Agent == r.Provider && a.SplitWorkspace && a.Authenticated && slices.Contains(a.Models, r.Model) {
			if l := a.Limit; l != nil && l.State == "exhausted" && !resetPassed(l.ResetsAt, time.Now()) {
				return NetPeer{}, "", fmt.Errorf("%w: лимит на компьютере агента исчерпан. Выберите другой доступный компьютер агента", ErrRejected)
			}
			allowed = true
		}
	}
	if !allowed {
		return NetPeer{}, "", reject
	}
	return p, broker, nil
}

// The project worker honors its selected provider policy, or its built-in worker
// policy when that provider isn't installed. Recheck it for every launch.
func workspacePolicy(tx *sql.Tx, computer, provider string) (full, paused bool, profile string, err error) {
	err = tx.QueryRow(`SELECT full_access,paused,profile FROM computer_agents
 WHERE computer=? AND provider IN (?,'local') ORDER BY provider=? DESC LIMIT 1`, computer, provider, provider).Scan(&full, &paused, &profile)
	if err == sql.ErrNoRows {
		return cloudaccess.Native(provider), false, adapters.ProfileWorker, nil
	}
	return
}

func workspaceAgent(tx *sql.Tx, r StartTaskRequest, computer string, cfg localTaskConfig, fromNetwork bool) (localTaskConfig, error) {
	p, broker, err := remoteAgentHost(tx, r)
	if err != nil {
		return cfg, err
	}
	full, paused, profile, err := workspacePolicy(tx, computer, r.Provider)
	if err != nil {
		return cfg, err
	}
	if paused {
		return cfg, errAgentPaused(r.Provider)
	}
	cfg.agent = ComputerAgent{CLI: agentHostPrefix(r.Provider) + p.ID, Profile: adapters.ProfileWorker}
	if profile == adapters.ProfileMessengerOnly {
		cfg.agent.Profile = profile
	}
	cfg.fullAccess = full && cfg.agent.Profile == adapters.ProfileWorker && r.Access != "standard"
	if fromNetwork && cfg.fullAccess {
		cfg.fullAccess, err = netFullAccess(tx)
		if err != nil {
			return cfg, err
		}
	}
	endpoint := localagent.WorkspaceEndpoint(r.Provider, broker)
	if cloudaccess.Native(r.Provider) {
		endpoint = localagent.NativeEndpoint(r.Provider, broker)
	}
	ep := localagent.EndpointConfig{ID: localagent.FormatNetworkEndpointID(p.ID, endpoint), Mode: localagent.EndpointModeNetworkProxy, Computer: p.ID, Name: p.Name, Model: r.Model, Engine: r.Provider}
	snap := localagent.NewTaskSnapshot(localagent.AgentConfig{ID: "workspace-" + r.Provider, Name: adapters.ProviderTitle(r.Provider), EndpointID: ep.ID, Model: r.Model, Harness: "kotel"}, ep)
	cfg.localSnap = &snap
	return cfg, nil
}

// Native access is personal only. Retired split providers still require a grant.
func (s *Store) ShareCodex() (bool, error) {
	return s.ShareWorkspaceAgent("codex")
}
func workspaceGrant(provider string) string {
	if cloudaccess.Native(provider) {
		return "share_workspace_native_" + provider
	}
	return "share_workspace_" + provider
}
func (s *Store) ShareWorkspaceAgent(provider string) (bool, error) {
	if !IsAgentCLI(provider) {
		return false, ErrRejected
	}
	if !cloudaccess.Workspace(provider, false) {
		return false, nil
	}
	return personalAgentAllowed(s.db, provider)
}
func personalAgentAllowed(q catalogReader, provider string) (bool, error) {
	v, err := metaValue(q, workspaceGrant(provider))
	if err != nil || v != "" || !cloudaccess.Native(provider) {
		return v == "1", err
	}
	id, err := metaValue(q, "net_broker")
	return id != "" && err == nil, err
}
func (s *Store) SetShareCodex(on bool) error {
	return s.SetShareWorkspaceAgent("codex", on)
}
func (s *Store) SetShareWorkspaceAgent(provider string, on bool) error {
	return s.SetShareWorkspaceAgents([]string{provider}, on)
}

// Preserve existing per-provider grants until the owner changes the group.
// Commit the whole group before publishing any change to peers.
func (s *Store) SetShareWorkspaceAgents(providers []string, on bool) error {
	if len(providers) == 0 {
		return ErrRejected
	}
	v := "0"
	if on {
		v = "1"
	}
	return s.tx(func(tx *sql.Tx) error {
		for _, provider := range providers {
			if !IsAgentCLI(provider) || (on && !cloudaccess.Workspace(provider, false)) {
				return ErrRejected
			}
			if err := setMeta(tx, workspaceGrant(provider), v); err != nil {
				return err
			}
		}
		return nil
	})
}

// WorkspacePresence checks only the current agent registration. Polling an
// active project tool must not scan every project's task history.
func (s *Store) WorkspacePresence(provider string) (a AgentPresence, err error) {
	var models, limit string
	err = s.db.QueryRow(`SELECT provider,models,limit_state,cli_path,environment FROM computer_agents
        WHERE computer=(SELECT value FROM meta WHERE key='computer_id') AND provider=? AND paused=0`, provider).Scan(&a.Agent, &models, &limit, &a.CLI, &a.Environment)
	if err == nil {
		a.CLI = grokBuildCLI(a.Agent, a.CLI)
		a.Models = splitModels(models)
		a.Limit = parseAgentLimit(limit)
	}
	return
}
