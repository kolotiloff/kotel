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
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func (c *coordinator) callLocalModelControl(ctx context.Context, cmd, alias string, payload any, timeout time.Duration) (json.RawMessage, error) {
	if c.dataRoot == "" {
		return nil, errors.New("local Kotel client is unavailable from this coordinator")
	}
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := control.CallContext(callCtx, c.dataRoot, control.Request{
		Cmd:     cmd,
		Alias:   strings.TrimSpace(alias),
		Payload: raw,
	})
	if err != nil {
		return nil, err
	}
	if !resp.OK {
		if resp.Error == "" {
			return nil, errors.New("local model command failed")
		}
		return nil, errors.New(resp.Error)
	}
	return resp.Overview, nil
}

// listLocalModels returns local models configured or loaded on this computer
// and/or paired computers in My Network (T-455 Stage 4).
func (c *coordinator) listLocalModels(ctx context.Context, computer string) (any, error) {
	raw, err := c.callLocalModelControl(ctx, "local-models-network", computer, nil, 15*time.Second)
	if err != nil {
		return nil, err
	}
	var models []map[string]any
	if err := json.Unmarshal(raw, &models); err != nil {
		return nil, err
	}
	if models == nil {
		models = []map[string]any{}
	}
	return map[string]any{
		"models": models,
		"count":  len(models),
	}, nil
}

// unloadLocalModel unloads a loaded local model to free VRAM on this computer
// or any paired computer in My Network, setting auto_load_blocked=true so new
// tasks do not automatically reload it while the GPU is busy (e.g. Unity).
func (c *coordinator) unloadLocalModel(ctx context.Context, computer, modelID string, force bool) (any, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, fmt.Errorf("%w: model_id is required; get it from list_local_models", core.ErrRejected)
	}
	raw, err := c.callLocalModelControl(ctx, "local-model-remote-unload", "", map[string]any{
		"computer": strings.TrimSpace(computer),
		"model_id": modelID,
		"force":    force,
	}, 55*time.Second)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// loadLocalModel clears auto_load_blocked and loads a local model back into
// VRAM on this computer or any paired computer in My Network.
func (c *coordinator) loadLocalModel(ctx context.Context, computer, modelID string) (any, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, fmt.Errorf("%w: model_id is required; get it from list_local_models", core.ErrRejected)
	}
	raw, err := c.callLocalModelControl(ctx, "local-model-remote-load", "", map[string]any{
		"computer": strings.TrimSpace(computer),
		"model_id": modelID,
	}, 105*time.Second)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *coordinator) setLocalModelAccess(ctx context.Context, computer, modelID, scope string) (any, error) {
	computer, modelID = strings.TrimSpace(computer), strings.TrimSpace(modelID)
	if computer == "" || modelID == "" || !localagent.ValidShareScope(scope) {
		return nil, fmt.Errorf("%w: specify computer, model_id and share_scope (local, my_network, team or all)", core.ErrRejected)
	}
	raw, err := c.callLocalModelControl(ctx, "local-model-remote-access", "", map[string]string{
		"computer": computer, "model_id": modelID, "share_scope": scope,
	}, 35*time.Second)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (c *coordinator) installHarness(ctx context.Context, computer, harness string, progress json.RawMessage) (any, error) {
	computer = strings.TrimSpace(computer)
	if _, ok := localagent.HarnessPackages[harness]; computer == "" || !ok {
		return nil, fmt.Errorf("%w: specify computer and harness (%s)", core.ErrRejected, strings.Join(localagent.ExternalHarnessIDs, ", "))
	}
	if len(progress) > 0 && string(progress) != "null" {
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			start := time.Now()
			tick := time.NewTicker(coordinatorProgress)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					return
				case <-ctx.Done():
					return
				case <-tick.C:
					c.notify("notifications/progress", map[string]any{"progressToken": progress, "progress": int(time.Since(start).Seconds()), "message": "Waiting for " + harness + " installation on " + computer})
				}
			}
		}()
	}
	raw, err := c.callLocalModelControl(ctx, "harness-remote-install", "", map[string]string{"computer": computer, "harness": harness}, 6*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("%s (%s): %w", harness, computer, err)
	}
	return raw, nil
}
