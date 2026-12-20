package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

// The local computer ID in list_agents identifies the project. A split
// task needs this computer's paired ID on the wire, just like the picker.
func (c *coordinator) projectAgents(ctx context.Context) (map[string]any, string, error) {
	out, err := c.store.ProjectAgents(c.project)
	if err != nil {
		return nil, "", err
	}
	machines, _ := out["computers"].([]core.ComputerSummary)
	if len(machines) == 0 || !machines[0].This || c.dataRoot == "" {
		return out, "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := c.callServerAction(ctx, "status", nil)
	var status struct {
		Host   struct{ Running bool }
		Member struct {
			ID string `json:"device_id"`
		}
		Peers []struct {
			ID          string                   `json:"id"`
			LocalAgents []core.LocalModelBinding `json:"local_agents"`
		} `json:"peers"`
		Own map[string]bool `json:"own_workspace_agents"`
	}
	if err != nil || json.Unmarshal(raw, &status) != nil {
		return out, "", nil
	}
	for i := range machines {
		if machines[i].This {
			continue
		}
		for _, peer := range status.Peers {
			if peer.ID == machines[i].Computer {
				machines[i].DescribeLocalAgents(peer.LocalAgents)
				break
			}
		}
	}
	id := status.Member.ID
	if status.Host.Running {
		id = "host"
	}
	if id != "" && !machines[0].UpdatePending {
		for i, a := range machines[0].Agents {
			if status.Own[a.Agent] && cloudaccess.Workspace(a.Agent, false) && core.IsAgentCLI(a.Agent) {
				machines[0].Agents[i].SplitWorkspace = true
				machines[0].Agents[i].WorkspaceModels = a.Models
			}
		}
	}
	return out, id, nil
}

func resolveComputer(machines []core.ComputerSummary, id string) (core.ComputerSummary, error) {
	for _, m := range machines {
		if m.Computer == id {
			return m, nil
		}
	}
	var found core.ComputerSummary
	for _, m := range machines {
		if id != "" && strings.EqualFold(m.Name, id) {
			if found.Computer != "" {
				return core.ComputerSummary{}, errors.New("ambiguous computer name, use its ID from list_agents")
			}
			found = m
		}
	}
	if found.Computer == "" {
		return found, errors.New("unknown computer, use its ID from list_agents")
	}
	return found, nil
}

func (c *coordinator) workspaceRoute(ctx context.Context, project, host string) (string, string, error) {
	out, self, err := c.projectAgents(ctx)
	if err != nil {
		return "", "", err
	}
	machines, _ := out["computers"].([]core.ComputerSummary)
	w, err := resolveComputer(machines, project)
	if err != nil {
		return "", "", err
	}
	if host == self && self != "" && len(machines) > 0 {
		host = machines[0].Computer
	}
	a, err := resolveComputer(machines, host)
	if err != nil {
		return "", "", err
	}
	if w.Computer == a.Computer {
		return "", "", errors.New("omit agent_computer when using the project computer")
	}
	if a.This {
		if self == "" {
			return "", "", errors.New("local agent computer is not paired")
		}
		a.Computer = self
	}
	return w.Computer, a.Computer, nil
}
