package core

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Old assignment grants authorized a different executor. Never migrate them.
func (s *Store) TeamProjectPolicy(self string) string {
	if !broker.IsTeamSource(self) {
		return "deny"
	}
	v, e := metaValue(s.db, "team_project_policy:"+self)
	if e == nil && v == "" {
		return "ask"
	}
	if e == nil && (v == "ask" || v == "allow") {
		return v
	}
	return "deny"
}
func (s *Store) SetTeamProjectPolicy(self, policy string) error {
	if !broker.IsTeamSource(self) || (policy != "allow" && policy != "ask" && policy != "deny") {
		return ErrRejected
	}
	return s.tx(func(tx *sql.Tx) error {
		if teamCatalog(tx).Channel.Self != self {
			return ErrRejected
		}
		return setMeta(tx, "team_project_policy:"+self, policy)
	})
}
func (c TeamCatalog) OffersProject(id, project string) bool {
	return slices.ContainsFunc(c.Workspaces, func(p broker.TeamSource) bool {
		return p.ID == id && slices.Contains(p.Projects, broker.ProjectTag(id, project))
	})
}

type TeamWorkspace struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Projects []string `json:"projects"`
}

func (s *Store) TeamWorkspaces(c TeamCatalog) (result []TeamWorkspace) {
	if len(c.Workspaces) == 0 {
		return
	}
	projects, err := s.Projects()
	if err != nil {
		return
	}
	for _, source := range c.Workspaces {
		w := TeamWorkspace{ID: source.ID, Name: source.Name}
		for _, p := range projects {
			if c.OffersProject(w.ID, p.Name) {
				w.Projects = append(w.Projects, p.Name)
			}
		}
		if len(w.Projects) > 0 {
			result = append(result, w)
		}
	}
	return
}
func teamProjectTarget(id string) bool { return broker.IsTeamSource(id) }
func (t Task) TeamProject() string {
	id, ok := strings.CutPrefix(t.CLI, agentHostPrefix(t.Provider)+"local/")
	if ok && broker.IsTeamSource(id) {
		return id
	}
	return ""
}

// Record a local run with no local project directory. A team peer can never
// create this binding by submitting a network task.
func recordTeamProject(tx, machine *sql.Tx, r StartTaskRequest, self string) (string, error) {
	cat := teamCatalog(machine)
	if !cat.OffersProject(r.Computer, r.Project) || r.AgentComputer != "local" || !cloudaccess.Native(r.Provider) || r.Model == "" || r.Access != "standard" || len(r.Attachments) > 0 || r.Lock != "" || isChatCoordinatorRequest(r.Text) {
		return "", fmt.Errorf("%w: выберите доступный проект команды, своего агента и ограниченный доступ", ErrRejected)
	}
	var models string
	if err := machine.QueryRow("SELECT models FROM computer_agents WHERE computer=? AND provider=? AND paused=0", self, r.Provider).Scan(&models); err != nil || !slices.Contains(splitModels(models), r.Model) {
		return "", ErrRejected
	}
	ep := localagent.EndpointConfig{ID: localagent.FormatNetworkEndpointID(r.Computer, broker.TeamProjectEndpoint), Mode: localagent.EndpointModeNetworkProxy, Computer: r.Computer, Engine: r.Provider, Model: r.Model}
	snap := localagent.NewTaskSnapshot(localagent.AgentConfig{ID: "team-project-" + cat.Channel.Self, Name: adapters.ProviderTitle(r.Provider), EndpointID: ep.ID, Model: r.Model, Harness: "kotel"}, ep)
	cfg := localTaskConfig{agent: ComputerAgent{CLI: agentHostPrefix(r.Provider) + "local/" + r.Computer, Profile: adapters.ProfileWorker}, localSnap: &snap}
	return recordLocalTask(tx, machine, r, self, nil, cfg)
}
