package core

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
)

func TestTeamPersonalAccessClosed(t *testing.T) {
	f := newTaskFixture(t)
	s := f.st
	self := "ta-" + strings.Repeat("a", 32)
	other := "ta-" + strings.Repeat("b", 32)
	if err := s.SetNetwork("net", "mac", nil); err != nil {
		t.Fatal(err)
	}
	ch := broker.TeamChannel{Network: broker.Network{BrokerID: "net", Self: "mac"}, Self: self}
	src := broker.TeamSource{ID: other, Name: "Studio", Agents: []broker.TeamAgent{{Agent: "codex", Models: []string{"old"}}}, Models: []broker.PresenceLocalModel{{ID: "private", Model: "local", ShareScope: "team"}}}
	if err := s.SaveTeamCatalog(ch, []broker.TeamSource{src}); err != nil {
		t.Fatal(err)
	}
	grant := TeamGrant{Policy: "allow", Source: "*", Network: "Network", Route: "team:old", Generation: "old"}
	if err := s.tx(func(tx *sql.Tx) error {
		if err := setMeta(tx, "share_workspace_team", self); err != nil {
			return err
		}
		return writeTeamJSON(tx, "team_grant", grant)
	}); err != nil {
		t.Fatal(err)
	}
	if s.ShareTeamCloud(self) || s.SetShareTeamCloud(self, true) == nil {
		t.Fatal("team access reopened")
	}
	if g, err := s.TeamGrant(); err != nil || g.Policy != "deny" || g.Network != grant.Network {
		t.Fatal(g, err)
	}
	if s.SetTeamGrant(grant) == nil {
		t.Fatal("direct team executor enabled")
	}
	if src, ok := s.TeamCatalog().Source(other); !ok || len(src.Agents) != 0 || len(src.Models) != 1 {
		t.Fatal("legacy catalog retained cloud or lost local model")
	}
	r := TeamRoster{Peers: []broker.TeamPeer{{Project: "Game", Models: []string{"sonnet"}, Seen: time.Now().Unix()}}}
	if len(r.eligible("Game")) != 0 {
		t.Fatal("matching project offered a cloud executor")
	}
	if err := s.SetShareTeamCloud(self, false); err != nil {
		t.Fatal(err)
	}
}

func TestStaleWorkspaceAgentGrant(t *testing.T) {
	for _, provider := range []string{"codex", "antigravity", "cursor", "claude"} {
		t.Run(provider, func(t *testing.T) {

			s := newTaskFixture(t).st
			const model = "gemini-4-hydrogen-medium"
			peer := NetPeer{ID: "pc", Name: "Agent", Age: 1, Ready: &NetReady{Accept: true}, Agents: []NetAgent{{Agent: provider, SplitWorkspace: true, Authenticated: true, Models: []string{model}}}}
			if err := s.SetNetwork("alpha", "mac", []NetPeer{peer}); err != nil {
				t.Fatal(err)
			}
			if err := s.tx(func(tx *sql.Tx) error {
				return setMeta(tx, "share_workspace_"+provider, "1")
			}); err != nil {
				t.Fatal(err)
			}
			if enabled, err := s.ShareWorkspaceAgent(provider); err != nil || !enabled {
				t.Fatal("personal native agent missing", err)
			}
			if err := s.tx(func(tx *sql.Tx) error {
				if v, err := metaValue(tx, "share_workspace_"+provider); v != "1" || err != nil {
					t.Fatal("stored preference changed", err)
				}
				if _, _, err := remoteAgentHost(tx, StartTaskRequest{AgentComputer: peer.ID, Provider: provider, Model: model}); err == nil {
					t.Fatal("old presence overrode policy")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			if err := s.SetShareWorkspaceAgent(provider, true); err != nil {
				t.Fatal(err)
			}
			if ok, err := s.ShareWorkspaceAgent(provider); err != nil || !ok {
				t.Fatal("explicit native grant unavailable", err)
			}
			if _, _, err := s.StartTask(StartTaskRequest{Project: "Game", Provider: provider, AgentComputer: peer.ID, Model: model, OpID: "stale", Text: "inspect"}); err == nil {
				t.Fatal("legacy peer accepted after granting native access")
			}
			if err := s.SetShareWorkspaceAgent(provider, false); err != nil {
				t.Fatal(err)
			}
			if enabled, err := s.ShareWorkspaceAgent(provider); err != nil || enabled {
				t.Fatal("explicit denial ignored")
			}
			if err := s.SetNetwork("beta", "other", nil); err != nil {
				t.Fatal(err)
			}
			if grant, err := s.ShareWorkspaceAgent(provider); err != nil || !grant {
				t.Fatal("previous network override leaked")
			}
			if err := s.SetShareWorkspaceAgent(provider, false); err != nil {
				t.Fatal(err)
			}
		})
	}
}
