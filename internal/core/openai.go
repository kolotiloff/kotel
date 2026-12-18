package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// Only opaque references and public configuration belong in SQLite.
type OpenAISettings struct {
	KeyRef, Revision, Route, Broker, Owner, Harness string
	Enabled                                         bool
	Devices                                         []string
	Models                                          []string
}

const openAISettingsKey = "provider_openai_v1"
const apiBinding = "kotel:openai@"

type apiReader interface{ QueryRow(string, ...any) *sql.Row }

func readOpenAI(q apiReader) (v OpenAISettings, err error) {
	raw, err := metaValue(q, openAISettingsKey)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &v)
	}
	return
}
func (s *Store) OpenAISettings() (OpenAISettings, error) { return readOpenAI(s.db) }

// A route is available on the personal network. Actual billing still
// requires an explicit task binding, checked on each inference request.
func (v OpenAISettings) Allows(peer string) bool {
	return v.Enabled && v.KeyRef != "" && v.Route != "" && slices.Contains(v.Devices, "local") && peer != "" && peer != localagent.OpenAISelf && !broker.IsTeamSource(peer) && (peer == "local" || peer != v.Owner)
}
func (v OpenAISettings) RemoteEnabled(n broker.Network) bool {
	return v.Allows("local") && n.BrokerID != "" && n.Self != "" && (v.Broker == "" && v.Owner == "" || n.BrokerID == v.Broker && n.Self == v.Owner)
}

// A task-specific request must match an actual active assignment recorded
// on the payer. Never expose a reusable network-wide proxy to a peer.
func (s *Store) OpenAIAssignment(v OpenAISettings, n broker.Network, peer, id, model string) bool {
	if !v.RemoteEnabled(n) || !v.Allows(peer) || peer == "local" || !strings.HasPrefix(id, "task-") || len(id) != 21 {
		return false
	}
	t, err := s.TaskByID(id)
	if err != nil || t.State != "running" || t.CancelRequested || t.Computer != peer || t.Provider != "codex" || t.CLI != assignmentBinding(v.Route, v.Harness) {
		return false
	}
	project, err := s.storeForTask(id)
	if err != nil {
		return false
	}
	var assigned bool
	err = project.db.QueryRow("SELECT EXISTS(SELECT 1 FROM tasks WHERE id=? AND remote_broker=? AND remote_peer=?)", id, n.BrokerID, peer).Scan(&assigned)
	if err != nil || !assigned {
		return false
	}
	selected, _, err := modelcatalog.Resolve("codex", t.Model)
	return err == nil && selected == model
}

func assignmentBinding(route, harness string) string {
	return apiBinding + localagent.OpenAISelf + "/" + route + "/" + harness
}

func (s *Store) SetOpenAISettings(previous string, v OpenAISettings) error {
	if v.Harness == "" {
		v.Harness = "kotel"
	}
	if v.Enabled && (v.KeyRef == "" || len(v.Models) == 0 || len(v.Devices) == 0 || len(v.Route) != 32) {
		return ErrRejected
	}
	return s.tx(func(tx *sql.Tx) error {
		old, e := readOpenAI(tx)
		if e != nil {
			return e
		}
		if old.Revision != previous {
			return errors.New("Настройки OpenAI изменились. Откройте их заново.")
		}
		if v.Enabled && (v.Broker != "" || v.Owner != "") {
			b, err := metaValue(tx, "net_broker")
			self, e := metaValue(tx, "net_self")
			if err != nil || e != nil || v.Broker == "" || v.Owner == "" || v.Broker != b || v.Owner != self {
				return errors.New("Проверьте подключение к моей сети")
			}
		}
		raw, e := json.Marshal(v)
		if e != nil {
			return e
		}
		return setMeta(tx, openAISettingsKey, string(raw))
	})
}

// Resolve the mode on the project computer, for UI and coordinator starts alike.
// Pin the route to the task so an existing session cannot switch billing mode.
type OpenAIRoute struct {
	Models               []string
	Host, Route, Harness string
}

func openAIRoute(tx *sql.Tx, r StartTaskRequest, fromNetwork bool) (OpenAIRoute, error) {
	if r.apiFrom != "" {
		if !fromNetwork || r.apiFrom == localagent.OpenAISelf || broker.IsTeamSource(r.apiFrom) || !validAssignment(r.apiRoute, r.apiTask, r.apiHarness) {
			return OpenAIRoute{}, ErrRejected
		}
		return OpenAIRoute{Host: r.apiFrom, Route: r.apiRoute + "-" + r.apiTask, Harness: r.apiHarness}, nil
	}
	route, err := selectedAPI(tx, r.apiSource)
	if err != nil {
		return OpenAIRoute{}, err
	}
	if fromNetwork {
		if r.apiRoute != route.Route || !localagent.ValidAPIHarness(r.apiHarness) {
			return OpenAIRoute{}, ErrRejected
		}
		r.Harness = r.apiHarness
	}
	if r.Harness != "" {
		route.Harness = r.Harness
	}
	if !localagent.ValidAPIHarness(route.Harness) {
		return OpenAIRoute{}, ErrRejected
	}
	return route, nil
}

const ExplicitBilling = "billing-v2"

func availableGrant(p NetPeer) *broker.OpenAIGrant {
	if p.Ready == nil || p.Reconnecting || p.UpdatePending || p.Age < 0 || p.Age > PeerFresh || !slices.Contains(p.Ready.APIHarnesses, ExplicitBilling) || broker.IsTeamSource(p.ID) {
		return nil
	}
	g := p.Ready.OpenAI
	if g == nil || !slices.Contains(g.Devices, p.ID) || len(g.Models) == 0 || len(g.Route) != 32 {
		return nil
	}
	return g
}

func selectedAPI(tx *sql.Tx, source string) (OpenAIRoute, error) {
	if source == localagent.OpenAISelf {
		cfg, e := readOpenAI(tx)
		if e != nil {
			return OpenAIRoute{}, e
		}
		if cfg.Allows("local") {
			return OpenAIRoute{Host: source, Models: cfg.Models, Route: cfg.Route, Harness: cfg.Harness}, nil
		}
	} else if source != "" {
		p, ok, e := netPeer(tx, source)
		if e != nil {
			return OpenAIRoute{}, e
		}
		if g := availableGrant(p); ok && g != nil {
			return OpenAIRoute{Host: source, Models: g.Models, Route: g.Route, Harness: g.Harness}, nil
		}
	}
	return OpenAIRoute{}, fmt.Errorf("%w: OpenAI API недоступен на выбранном компьютере", ErrRejected)
}

func validAssignment(route, task, harness string) bool {
	_, external := localagent.HarnessPackages[harness]
	return len(route) == 32 && strings.Trim(route, "0123456789abcdef") == "" && len(task) == 21 && strings.HasPrefix(task, "task-") && strings.Trim(task[5:], "0123456789abcdef") == "" && (harness == "kotel" || external)
}

// Check the original task and network before allowing a worker to use the
// frozen endpoint. Authorization is checked again on every upstream call.
func (s *Store) OpenAIEndpointMatches(t Task, snap localagent.TaskSnapshot) bool {
	host := t.OpenAIHost()
	peer, ep, ok := localagent.ParseNetworkEndpointID(snap.Endpoint.ID)
	if !ok || peer != host || !strings.HasPrefix(ep, localagent.OpenAIEndpoint) {
		return false
	}
	route, bound, valid := localagent.ParseAPIEndpoint(ep)
	if !valid || bound != "" && bound != snap.Agent.Harness {
		return false
	}
	if host == localagent.OpenAISelf {
		v, e := s.OpenAISettings()
		return e == nil && v.Allows("local") && v.Route == route && (bound != "" || v.Harness == snap.Agent.Harness)
	}
	if token, id, ok := strings.Cut(route, "-proof-"); ok {
		b, e := metaValue(s.db, "net_broker")
		return e == nil && b != "" && id == t.ID && validAssignment(token, id, snap.Agent.Harness) && !broker.IsTeamSource(host) && t.CLI == apiBinding+host+"/"+b
	}
	token, task, _ := strings.Cut(route, "-")
	if !t.FromNetwork || !validAssignment(token, task, snap.Agent.Harness) || broker.IsTeamSource(host) {
		return false
	}
	b, err := metaValue(s.db, "net_broker")
	if err != nil || b == "" {
		return false
	}
	project, err := s.storeForTask(t.ID)
	if err != nil {
		return false
	}
	var found bool
	err = project.db.QueryRow("SELECT EXISTS(SELECT 1 FROM tasks WHERE id=? AND origin_broker=? AND origin_peer=? AND origin_task=?)", t.ID, b, host, task).Scan(&found)
	return err == nil && found
}

// When a third computer or the project itself selected this key, its
// active project task is the authority. Do not accept a bare route ID.
func (s *Store) ConfirmOpenAI(host, id, route, harness, model string) bool {
	if !validAssignment(route, id, harness) || host == "" || broker.IsTeamSource(host) {
		return false
	}
	t, err := s.TaskByID(id)
	if err != nil || t.State != "running" || t.CancelRequested || t.OpenAIHost() != host {
		return false
	}
	snap, err := s.LocalTaskLaunchSettings(id)
	_, ep, _ := localagent.ParseNetworkEndpointID(snap.Endpoint.ID)
	token, _, ok := localagent.ParseAPIEndpoint(ep)
	return err == nil && ok && s.OpenAIEndpointMatches(t, snap) && snap.Agent.Harness == harness && snap.EffectiveModel() == model && token == route+"-proof-"+id
}

func (t Task) OpenAIHost() string {
	if t.Provider == "codex" && strings.HasPrefix(t.CLI, apiBinding) {
		host, _, _ := strings.Cut(strings.TrimPrefix(t.CLI, apiBinding), "/")
		return host
	}
	return ""
}
func bindOpenAI(tx *sql.Tx, r StartTaskRequest, cfg *localTaskConfig, fromNetwork bool) error {
	route, err := openAIRoute(tx, r, fromNetwork)
	if err != nil || route.Host == "" {
		return err
	}
	if route.Harness != "kotel" {
		if _, ok := localagent.HarnessPackages[route.Harness]; !ok {
			return ErrRejected
		}
	}
	model, effort, err := modelcatalog.Resolve("codex", r.Model)
	if err != nil || !strings.HasPrefix(model, "gpt-") || r.teamCheckout != "" || broker.IsTeamSource(route.Host) || isChatCoordinatorRequest(r.Text) {
		return fmt.Errorf("%w: выберите модель OpenAI для задачи через API", ErrRejected)
	}
	if (route.Host == localagent.OpenAISelf || len(route.Models) > 0) && !slices.Contains(route.Models, model) {
		return fmt.Errorf("%w: модель недоступна для этого ключа OpenAI", ErrRejected)
	}
	ep := localagent.EndpointConfig{ID: localagent.FormatNetworkEndpointID(route.Host, localagent.APIEndpoint(route.Route, route.Harness)), Mode: localagent.EndpointModeNetworkProxy, Computer: route.Host, Name: "OpenAI API", Engine: "openai", Model: model, ReasoningLevels: effort}
	snap := localagent.NewTaskSnapshot(localagent.AgentConfig{ID: "openai-api", Name: "OpenAI API", EndpointID: ep.ID, Model: model, Harness: route.Harness, ReasoningEffort: effort, StepLimitSet: true}, ep)
	cfg.localSnap = &snap
	cfg.agent.CLI = apiBinding + route.Host
	if r.apiSource != "" && route.Host != localagent.OpenAISelf {
		b, e := metaValue(tx, "net_broker")
		if e != nil || b == "" {
			return ErrRejected
		}
		cfg.agent.CLI += "/" + b
	}
	cfg.agent.Environment = ""
	return nil
}

// Keep the stored CLI preferences intact. Only new tasks use this catalog.
// Retain the owner's exact effort selectors where the API offers their base ID.
func openAIChoices(tx *sql.Tx, configured []string, defaults map[string]string) (map[string][]string, error) {
	v, err := readOpenAI(tx)
	if err != nil {
		return nil, err
	}
	choices := map[string][]string{}
	list := func(available []string) []string {
		result := []string{}
		for _, id := range configured {
			model, _, e := modelcatalog.Resolve("codex", id)
			if e == nil && slices.Contains(available, model) {
				result = append(result, id)
			}
		}
		for _, model := range available {
			if modelcatalog.OpenAITextModel(model) && !slices.ContainsFunc(result, func(id string) bool { base, _, _ := modelcatalog.Resolve("codex", id); return base == model }) {
				result = append(result, model)
			}
		}
		return result
	}
	if v.Allows("local") {
		choices["local"] = list(v.Models)
		defaults["local"] = v.Harness
	}
	peers, e := netPeers(tx)
	if e != nil {
		return nil, e
	}
	for _, p := range peers {
		if g := availableGrant(p); g != nil {
			choices[p.ID] = list(g.Models)
			defaults[p.ID] = g.Harness
		}
	}
	return choices, nil
}
