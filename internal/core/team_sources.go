package core

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
)

// Source-only identities never enter net_peers or the assignment roster.
type TeamCatalog struct {
	Channel    broker.TeamChannel
	Seen       time.Time
	Sources    []broker.TeamSource
	Workspaces []broker.TeamSource `json:"-"`
	Inventory  []broker.TeamSource `json:"-"`
}

func (s *Store) SaveTeamCatalog(ch broker.TeamChannel, sources []broker.TeamSource) error {
	if !broker.IsTeamSource(ch.Self) {
		return ErrRejected
	}
	for _, p := range sources {
		if !p.Valid() || p.ID == ch.Self {
			return ErrRejected
		}
	}
	raw, err := json.Marshal(TeamCatalog{Channel: ch, Seen: time.Now(), Sources: sources})
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		if !channelCurrent(tx, ch) {
			return ErrRejected
		}
		return setMeta(tx, "team_inference", string(raw))
	})
}

func (c TeamCatalog) Source(id string) (broker.TeamSource, bool) {
	for _, p := range c.Sources {
		if p.ID == id {
			return p, true
		}
	}
	return broker.TeamSource{}, false
}

type catalogReader interface{ QueryRow(string, ...any) *sql.Row }

func channelCurrent(q catalogReader, ch broker.TeamChannel) bool {
	id, e := metaValue(q, "net_broker")
	self, err := metaValue(q, "net_self")
	return e == nil && err == nil && id != "" && self != "" && ch.Network == (broker.Network{BrokerID: id, Self: self})
}

func teamCatalog(q catalogReader) TeamCatalog {
	var c TeamCatalog
	raw, err := metaValue(q, "team_inference")
	if err != nil || raw == "" || json.Unmarshal([]byte(raw), &c) != nil || time.Since(c.Seen) < 0 || time.Since(c.Seen) > broker.TeamSourceTTL || !channelCurrent(q, c.Channel) {
		return TeamCatalog{}
	}
	c.Inventory = c.Sources
	var sources []broker.TeamSource
	for _, src := range broker.AllowedTeamSources(c.Sources) {
		if len(src.Projects) > 0 {
			c.Workspaces = append(c.Workspaces, src)
		}
		if len(src.Agents)+len(src.Models) > 0 {
			sources = append(sources, src)
		}
	}
	c.Sources = sources
	return c
}

func (s *Store) TeamCatalog() TeamCatalog { return teamCatalog(s.db) }

func (s *Store) ShareTeamCloud(self string) bool {
	if !cloudaccess.TeamAgents() {
		return false
	}
	v, e := metaValue(s.db, "share_workspace_team")
	return e == nil && broker.IsTeamSource(self) && v == self
}

func (s *Store) SetShareTeamCloud(self string, on bool) error {
	return s.tx(func(tx *sql.Tx) error {
		if on {
			if !cloudaccess.TeamAgents() || !broker.IsTeamSource(self) || teamCatalog(tx).Channel.Self != self {
				return ErrRejected
			}
		} else {
			self = ""
		}
		return setMeta(tx, "share_workspace_team", self)
	})
}
