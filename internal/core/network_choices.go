package core

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// NetworkHarnessChoices lists task-only bindings on the project worker.
// Rebuild the same selection from the worker's own roster at task creation.
// A sender cannot supply model addresses, credentials or arbitrary programs.
func NetworkHarnessChoices(peers []NetPeer, team TeamCatalog, saved []localagent.AgentConfig, installed []string) []localagent.TaskSnapshot {
	type pair struct{ endpoint, harness string }
	used := map[pair]bool{}
	ids := map[string]bool{}
	for _, a := range saved {
		h := a.Harness
		if h == "" {
			h = "kotel"
		}
		used[pair{a.EndpointID, h}] = true
		ids[a.ID] = true
	}
	var result []localagent.TaskSnapshot
	for _, h := range append([]string{"kotel"}, installed...) {
		if _, ok := localagent.HarnessPackages[h]; !ok && h != "kotel" {
			continue
		}
		add := func(peer, name string, m broker.PresenceLocalModel) {
			key := localagent.FormatNetworkEndpointID(peer, m.ID)
			k := pair{key, h}
			if used[k] || len(key) > 144 || len(m.Name) > 128 || len(m.Model) > 128 || m.Model == "" || strings.HasPrefix(m.ID, "workspace-") || m.Mode == localagent.EndpointModeNetworkProxy {
				return
			}
			if m.Mode == localagent.EndpointModeManaged && m.State != "loaded" && !(m.State == "unloaded" && !m.AutoLoadBlocked) {
				return
			}
			digest := sha256.Sum256([]byte(key + "\x00" + m.Model + "\x00" + h))
			id := fmt.Sprintf("la-run-net-%x", digest[:10])
			if ids[id] {
				return
			}
			ids[id], used[k] = true, true
			ep := localagent.EndpointConfig{ID: key, Computer: peer, Name: m.Name + " (" + name + ")", Mode: localagent.EndpointModeNetworkProxy, Model: m.Model, Engine: m.Engine, ReasoningLevels: m.ReasoningLevels, ContextWindow: m.ContextWindow, EffortPresets: localagent.DefaultEffortPresets()}
			a := localagent.AgentConfig{ID: id, Name: m.Name, EndpointID: key, Harness: h, Model: m.Model}
			result = append(result, localagent.NewTaskSnapshot(a, ep))
		}
		for _, p := range peers {
			if p.Ready == nil || p.Age < 0 || p.Age > PeerFresh || p.Reconnecting || p.UpdatePending || broker.IsTeamSource(p.ID) {
				continue
			}
			for _, m := range p.Ready.SharedModels {
				if localagent.AllowsMyNetwork(localagent.NormalizeShareScope(m.ShareScope, m.Shared)) {
					add(p.ID, p.Name, m)
				}
			}
		}
		for _, src := range team.Sources {
			for _, m := range src.Models {
				if localagent.AllowsTeam(m.ShareScope) {
					add(src.ID, src.Name, m)
				}
			}
		}
	}
	return result
}

func networkSnapshot(tx *sql.Tx, id, effort string) (localagent.TaskSnapshot, error) {
	peers, err := netPeers(tx)
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	agents, err := listLocalAgents(tx)
	if err != nil {
		return localagent.TaskSnapshot{}, err
	}
	for _, snap := range NetworkHarnessChoices(peers, teamCatalog(tx), agents, localagent.ExternalHarnessIDs) {
		if snap.Agent.ID != id {
			continue
		}
		if effort != "" {
			if snap.Agent.Harness != "kotel" || !snap.Endpoint.SupportsEffort(effort) {
				return localagent.TaskSnapshot{}, ErrRejected
			}
			snap.Agent.ReasoningEffort = effort
		}
		return snap, nil
	}
	return localagent.TaskSnapshot{}, fmt.Errorf("%w: сетевая модель недоступна, обновите список моделей", ErrRejected)
}

// A project computer can run the built-in worker without its own model.
// A paused registration must never be replaced with an implicit one.
func (s *Store) LocalWorkerMissing() bool {
	var missing bool
	return s.db.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM computer_agents
        WHERE computer=(SELECT value FROM meta WHERE key='computer_id') AND provider='local')`).Scan(&missing) == nil && missing
}
