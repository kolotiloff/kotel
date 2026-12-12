package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

func (c *coordinator) callServerAction(ctx context.Context, action string, payload map[string]any) (json.RawMessage, error) {
	if c.dataRoot == "" {
		return nil, errors.New("local Kotel client is unavailable from this coordinator")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	resp, err := control.CallContext(callCtx, c.dataRoot, control.Request{
		Cmd:    "server",
		Action: action,
		Text:   string(raw),
	})
	if err != nil {
		return nil, err
	}
	if !resp.OK {
		if resp.Error == "" {
			return nil, errors.New("server action failed")
		}
		return nil, errors.New(resp.Error)
	}
	return resp.Overview, nil
}

// renameComputer implements T-450: renames this computer or any computer in
// My Network while preserving its computer ID and tasks.
func (c *coordinator) renameComputer(ctx context.Context, computer, name string) (any, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: name is required", core.ErrRejected)
	}
	self, err := c.store.ComputerID()
	if err != nil {
		return nil, err
	}
	if computer == "" || computer == self {
		if _, err := c.callServerAction(ctx, "rename", map[string]any{"name": name}); err != nil {
			return nil, err
		}
		return map[string]any{
			"computer": self,
			"name":     name,
			"status":   "renamed",
			"note":     "This computer was renamed. Its computer ID and tasks are preserved.",
		}, nil
	}
	if _, err := c.callServerAction(ctx, "rename-device", map[string]any{"device": computer, "name": name}); err != nil {
		return nil, err
	}
	return map[string]any{
		"computer": computer,
		"name":     name,
		"status":   "renamed",
		"note":     "The computer was renamed in My Network. Its computer ID and tasks are preserved.",
	}, nil
}

// networkInvite implements T-451: obtains a one-time My Network computer
// invitation from either the server or any paired computer. Explicitly
// separate from Team gateway invitations.
func (c *coordinator) networkInvite(ctx context.Context, address string) (any, error) {
	raw, err := c.callServerAction(ctx, "invite", map[string]any{"address": strings.TrimSpace(address)})
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	out["scope"] = "my_network"
	out["note"] = "One-time invitation to add a computer to My Network (separate from Team gateway invitations). Share it with the owner to connect the new computer."
	return out, nil
}

// removeComputer implements T-452: removes a paired computer from My Network
// only after explicit human confirmation (confirm: true).
func (c *coordinator) removeComputer(ctx context.Context, computer string, confirm bool) (any, error) {
	computer = strings.TrimSpace(computer)
	if computer == "" {
		return nil, fmt.Errorf("%w: computer is required; choose its id from list_agents", core.ErrRejected)
	}
	if !confirm {
		return nil, fmt.Errorf("%w: removing a computer from My Network revokes its access until it joins again with a new invitation; ask the owner for explicit confirmation and call again with confirm: true", core.ErrRejected)
	}
	if _, err := c.callServerAction(ctx, "revoke", map[string]any{"device": computer}); err != nil {
		return nil, err
	}
	return map[string]any{
		"computer": computer,
		"status":   "removed",
		"note":     "Computer access to My Network was revoked. Completed task history is preserved; a new invitation is required to add it back.",
	}, nil
}

// transferNetworkServer implements T-449: initiates, checks, or cancels a
// My Network server transfer. Initiating requires explicit human confirmation.
func (c *coordinator) transferNetworkServer(ctx context.Context, action, computer string, confirm bool) (any, error) {
	action = strings.TrimSpace(action)
	computer = strings.TrimSpace(computer)
	if action == "" {
		if computer != "" {
			action = "start"
		} else {
			action = "status"
		}
	}
	switch action {
	case "status":
		raw, err := c.callServerAction(ctx, "status", map[string]any{})
		if err != nil {
			return nil, err
		}
		var status map[string]any
		if err := json.Unmarshal(raw, &status); err != nil {
			return nil, err
		}
		return map[string]any{
			"host":     status["host"],
			"member":   status["member"],
			"transfer": status["transfer"],
		}, nil
	case "cancel":
		raw, err := c.callServerAction(ctx, "server-transfer-cancel", map[string]any{})
		if err != nil {
			return nil, err
		}
		var status map[string]any
		_ = json.Unmarshal(raw, &status)
		return map[string]any{
			"status":   "cancelled",
			"transfer": status["transfer"],
		}, nil
	case "start":
		if computer == "" {
			return nil, fmt.Errorf("%w: computer is required to start a server transfer; choose an online paired computer id from list_agents", core.ErrRejected)
		}
		if !confirm {
			return nil, fmt.Errorf("%w: transferring the My Network server moves server hosting to the chosen computer while preserving membership, tasks, and pending messages; connected peers reconnect and offline devices reconnect later, and uncertain results stop safely without retries. Ask the owner for explicit confirmation and call again with confirm: true", core.ErrRejected)
		}
		raw, err := c.callServerAction(ctx, "server-transfer", map[string]any{"device": computer})
		if err != nil {
			return nil, err
		}
		var status map[string]any
		_ = json.Unmarshal(raw, &status)
		return map[string]any{
			"computer": computer,
			"status":   "transfer_started",
			"transfer": status["transfer"],
			"note":     "My Network server transfer started. Membership, tasks, and pending messages are preserved. Poll with action: \"status\" to check progress; do not retry automatically if state becomes uncertain or failed.",
		}, nil
	default:
		return nil, fmt.Errorf("%w: action must be start, status, or cancel", core.ErrRejected)
	}
}

// installAgentCLI implements T-453: initiates or checks non-interactive
// installation of a supported agent CLI on this computer or another online
// computer in My Network, and returns explicit local sign-in steps.
func (c *coordinator) installAgentCLI(ctx context.Context, computer, agent, requestID string) (any, error) {
	if requestID != "" {
		if computer != "" || agent != "" {
			return nil, fmt.Errorf("%w: pass only request_id to check an earlier installation request", core.ErrRejected)
		}
		status, err := c.store.AgentInstallStatus(requestID)
		if err != nil {
			return nil, err
		}
		if status.Update {
			return nil, fmt.Errorf("%w: expected an installation request", core.ErrRejected)
		}
		return status, nil
	}
	if !core.IsAgentCLI(agent) {
		return nil, fmt.Errorf("%w: agent must be claude, codex, grok-build or antigravity", core.ErrRejected)
	}
	if computer == "local" {
		computer = ""
	}
	id, err := c.store.RequestAgentInstall(computer, agent)
	if err != nil {
		return nil, err
	}
	control.NotifyCLIQueues(c.dataRoot)
	// Wait briefly so already-installed or fast local/remote installs can
	// report immediately; longer installs return request_id for polling.
	wait := time.NewTimer(15 * time.Second)
	defer wait.Stop()
	ticker := time.NewTicker(coordinatorPoll)
	defer ticker.Stop()
	for {
		st, err := c.store.AgentInstallStatus(id)
		if err != nil {
			return nil, err
		}
		if st.State != "waiting" && st.State != "running" {
			return st, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-wait.C:
			return c.store.AgentInstallStatus(id)
		case <-ticker.C:
		}
	}
}
