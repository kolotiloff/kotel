package core

import (
	"database/sql"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Team grants belong to this membership. They never confer access to a
// subscription, the key ring, or an endpoint borrowed from another peer.
type ModelSharing struct {
	Local bool `json:"local"`
	API   bool `json:"api"`
}

func sharingKey(mode string) string {
	switch mode {
	case localagent.EndpointModeManaged, localagent.EndpointModeRemote:
		return "share_models_" + mode
	}
	return ""
}

func (s *Store) SetModelSharing(self, mode string, on bool) error {
	key := sharingKey(mode)
	if key == "" || !broker.IsTeamSource(self) {
		return ErrRejected
	}
	return s.tx(func(tx *sql.Tx) error {
		if teamCatalog(tx).Channel.Self != self {
			return ErrRejected
		}
		value := "0"
		if on {
			value = self
		}
		return setMeta(tx, key, value)
	})
}

func (s *Store) ModelSharing(self string) ModelSharing {
	if !broker.IsTeamSource(self) {
		return ModelSharing{}
	}
	enabled := func(mode string) bool {
		v, err := metaValue(s.db, sharingKey(mode))
		return err == nil && v == self
	}
	return ModelSharing{Local: enabled(localagent.EndpointModeManaged), API: enabled(localagent.EndpointModeRemote)}
}

// Scope is computed for the current recipient, never copied from the model
// editor or another network. A URL may still have a personal sharing opt-in.
func (p ModelSharing) Scope(mode, stored string) string {
	personal := mode == localagent.EndpointModeManaged || mode == localagent.EndpointModeRemote && localagent.AllowsMyNetwork(stored)
	team := mode == localagent.EndpointModeManaged && p.Local || mode == localagent.EndpointModeRemote && p.API && localagent.AllowsTeam(stored)
	if personal && team {
		return localagent.ShareScopeAll
	}
	if team {
		return localagent.ShareScopeTeam
	}
	if personal {
		return localagent.ShareScopeMyNetwork
	}
	return localagent.ShareScopeLocal
}
