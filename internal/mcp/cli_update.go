package mcp

import (
	"fmt"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

type cliUpdateArgs struct {
	Agent      string   `json:"agent"`
	Computer   string   `json:"computer"`
	Computers  []string `json:"computers"`
	RequestID  string   `json:"request_id"`
	RequestIDs []string `json:"request_ids"`
}

func (c *coordinator) updateAgentCLI(a cliUpdateArgs) (any, error) {
	invalid := fmt.Errorf("%w: provide agent with either computer or computers, or poll using only request_id or request_ids", core.ErrRejected)
	poll := a.RequestID != "" || a.RequestIDs != nil
	targets := a.Computers
	agent := adapters.ProviderID(a.Agent)
	if poll {
		if a.Agent != "" || a.Computer != "" || targets != nil || a.RequestID != "" && a.RequestIDs != nil {
			return nil, invalid
		}
		targets = a.RequestIDs
		if targets == nil {
			targets = []string{a.RequestID}
		}
	} else {
		if !core.IsAgentCLI(agent) || a.Computer != "" && targets != nil {
			return nil, invalid
		}
		if targets == nil {
			if a.Computer == "" {
				a.Computer = "local"
			}
			targets = []string{a.Computer}
		}
	}
	if len(targets) == 0 || len(targets) > 64 {
		return nil, invalid
	}
	self, err := c.store.ComputerID()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, id := range targets {
		if id == "" || strings.TrimSpace(id) != id {
			return nil, invalid
		}
		if !poll && id == "local" {
			id = self
			targets[i] = id
		}
		if seen[id] {
			return nil, invalid
		}
		seen[id] = true
	}
	queued := false
	results := make([]core.AgentInstall, 0, len(targets))
	for _, target := range targets {
		id := target
		if !poll {
			id, err = c.store.RequestAgentUpdate(target, agent)
			if err != nil {
				results = append(results, core.AgentInstall{Agent: agent, Computer: target, Update: true, State: "failed", Reason: err.Error()})
				continue
			}
			queued = true
		}
		status, err := c.store.AgentInstallStatus(id)
		if err != nil || !status.Update {
			results = append(results, core.AgentInstall{ID: id, State: "unknown", Update: true, Reason: "unknown_update_request"})
			continue
		}
		results = append(results, status)
	}
	if queued {
		control.NotifyCLIQueues(c.dataRoot)
	}
	return results, nil
}
