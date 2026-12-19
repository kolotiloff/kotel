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

func (v OpenAISettings) Allows(peer string) bool {
	return v.Enabled && v.KeyRef != "" && v.Route != "" && slices.Contains(v.Devices, peer)
}
func (v OpenAISettings) Grant(network broker.Network) *broker.OpenAIGrant {
	if v.Broker == "" || network.BrokerID != v.Broker || network.Self != v.Owner || !v.Enabled {
		return nil
	}
	g := &broker.OpenAIGrant{Route: v.Route, Harness: v.Harness, Models: v.Models[:min(64, len(v.Models))]}
	for _, id := range v.Devices {
		if id != "local" {
			g.Devices = append(g.Devices, id)
		}
	}
	if len(g.Devices) == 0 {
		return nil
	}
	return g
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
		if v.Enabled {
			for _, id := range v.Devices {
				if id == "local" {
					continue
				}
				p, found, e := netPeer(tx, id)
				b, _ := metaValue(tx, "net_broker")
				self, _ := metaValue(tx, "net_self")
				if e != nil || !found || p.Ready == nil || !slices.Contains(p.Ready.APIHarnesses, v.Harness) || p.ID == "" || id == localagent.OpenAISelf || id == self || broker.IsTeamSource(id) || b == "" || v.Broker != b || v.Owner != self {
					return errors.New("Проверьте список компьютеров в моей сети")
				}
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
	Models                     []string
	Host, Name, Route, Harness string
	Unavailable                bool
}

func (s *Store) OpenAIRoute(host string) (r OpenAIRoute, err error) {
	err = s.tx(func(tx *sql.Tx) error { var e error; r, e = openAIRoute(tx, host); return e })
	return
}
func openAIRoute(tx *sql.Tx, required string) (r OpenAIRoute, err error) {
	cfg, err := readOpenAI(tx)
	if err != nil {
		return r, err
	}
	if (required == "" || required == localagent.OpenAISelf) && cfg.Allows("local") {
		return OpenAIRoute{Host: localagent.OpenAISelf, Models: cfg.Models, Route: cfg.Route, Harness: cfg.Harness}, nil
	}
	peers, err := netPeers(tx)
	if err != nil {
		return r, err
	}
	for _, p := range peers {
		if p.ID == "" || p.ID == localagent.OpenAISelf || broker.IsTeamSource(p.ID) || (required != "" && p.ID != required) || p.Ready == nil || p.Ready.OpenAI == "" {
			continue
		}
		if r.Host != "" {
			return r, errors.New("Для этого компьютера включено несколько ключей OpenAI. Оставьте один.")
		}
		h := p.Ready.OpenAIHarness
		if h == "" {
			h = "kotel"
		}
		r = OpenAIRoute{Host: p.ID, Models: p.Ready.OpenAIModels, Name: p.Name, Route: p.Ready.OpenAI, Harness: h, Unavailable: p.Age < 0 || p.Age > PeerFresh || p.Reconnecting || p.UpdatePending}
	}
	return r, nil
}
func (t Task) OpenAIHost() string {
	if t.Provider == "codex" && strings.HasPrefix(t.CLI, apiBinding) {
		return strings.TrimPrefix(t.CLI, apiBinding)
	}
	return ""
}
func bindOpenAI(tx *sql.Tx, r StartTaskRequest, cfg *localTaskConfig, fromNetwork bool) error {
	route, err := openAIRoute(tx, r.apiFrom)
	if r.apiFrom != "" && (!fromNetwork || r.apiFrom == localagent.OpenAISelf || route.Host != r.apiFrom || route.Route != r.apiRoute) {
		return fmt.Errorf("%w: компьютер отправителя не подтвердил доступ к API OpenAI", ErrRejected)
	}
	if err != nil || route.Host == "" {
		return err
	}
	// A manual start may inherit one shared key. An ordinary incoming
	// task cannot borrow a grant belonging to an unrelated third peer.
	if fromNetwork && r.apiFrom == "" && route.Host != localagent.OpenAISelf {
		return fmt.Errorf("%w: отправитель не указал источник оплаты OpenAI", ErrRejected)
	}
	if route.Harness != "kotel" {
		if _, ok := localagent.HarnessPackages[route.Harness]; !ok {
			return ErrRejected
		}
	}
	if route.Unavailable {
		return fmt.Errorf("%w: компьютер с ключом OpenAI недоступен", ErrRejected)
	}
	model, effort, err := modelcatalog.Resolve("codex", r.Model)
	if err != nil || !strings.HasPrefix(model, "gpt-") || r.teamCheckout != "" || broker.IsTeamSource(route.Host) || isChatCoordinatorRequest(r.Text) {
		return fmt.Errorf("%w: выберите модель OpenAI для задачи через API", ErrRejected)
	}
	if (route.Host == localagent.OpenAISelf || len(route.Models) > 0) && !slices.Contains(route.Models, model) {
		return fmt.Errorf("%w: модель недоступна для этого ключа OpenAI", ErrRejected)
	}
	ep := localagent.EndpointConfig{ID: localagent.FormatNetworkEndpointID(route.Host, localagent.OpenAIEndpoint+route.Route), Mode: localagent.EndpointModeNetworkProxy, Computer: route.Host, Name: "OpenAI API", Engine: "openai", Model: model, ReasoningLevels: effort}
	snap := localagent.NewTaskSnapshot(localagent.AgentConfig{ID: "openai-api", Name: "OpenAI API", EndpointID: ep.ID, Model: model, Harness: route.Harness, ReasoningEffort: effort, StepLimitSet: true}, ep)
	cfg.localSnap = &snap
	cfg.agent.CLI = apiBinding + route.Host
	cfg.agent.Environment = ""
	return nil
}

// Keep the stored CLI preferences intact. Only new tasks use this catalog.
// Retain the owner's exact effort selectors where the API offers their base ID.
func openAIChoices(tx *sql.Tx, configured []string) (map[string][]string, error) {
	v, err := readOpenAI(tx)
	if err != nil {
		return nil, err
	}
	choices := map[string][]string{}
	list := func(available []string) []string {
		var result []string
		for _, id := range configured {
			model, _, e := modelcatalog.Resolve("codex", id)
			if e == nil && slices.Contains(available, model) {
				result = append(result, id)
			}
		}
		for _, id := range available {
			if !slices.Contains(result, id) {
				result = append(result, id)
			}
		}
		return result
	}
	if v.Enabled {
		brokerID, e := metaValue(tx, "net_broker")
		if e != nil {
			return nil, e
		}
		self, e := metaValue(tx, "net_self")
		if e != nil {
			return nil, e
		}
		models := list(v.Models)
		for _, id := range v.Devices {
			if id == "local" || v.Owner == self && v.Broker == brokerID && brokerID != "" {
				choices[id] = models
			}
		}
	}
	if !v.Allows("local") {
		var grant bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM net_peers WHERE ready LIKE '%"openai":%')`).Scan(&grant); err != nil {
			return nil, err
		}
		if grant {
			r, e := openAIRoute(tx, "")
			if e != nil || r.Unavailable {
				choices["local"] = []string{}
			} else if r.Host != "" {
				choices["local"] = list(r.Models)
			}
		}
	}
	return choices, nil
}
