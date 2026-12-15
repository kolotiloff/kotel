package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// The remote process receives a single decision, never a project, a worker
// receipt or permission to invoke a tool. Only the originating worker can
// apply an action, through its existing toolbox, journal and receipt.
type WorkspaceDecision struct {
	Text                  string `json:"text"`
	Tool                  string `json:"tool"`
	Arguments             string `json:"arguments"`
	Input, Cached, Output int64  `json:"-"`
}

var workspaceConfigKey = regexp.MustCompile(`^[a-zA-Z0-9_@-]+$`)

func CodexWorkspaceArgs() []string {
	return []string{"app-server", "--listen", "stdio://", "-c", `web_search="disabled"`, "-c", "notify=[]", "--disable", "apps", "--disable", "hooks", "--disable", "multi_agent", "--disable", "shell_tool"}
}

func CodexWorkspaceStep(ctx context.Context, in io.Writer, out io.Reader, cwd, profile, version, selector, prompt string) (WorkspaceDecision, error) {
	var answer WorkspaceDecision
	model, effort, err := modelcatalog.Resolve("codex", selector)
	if err != nil || model == "" {
		return answer, ErrCodexProtocol
	}
	rpc := NewCodexRPC(in, out)
	defer func() { go func() { _ = rpc.Drain(nil) }() }()
	if _, err = rpc.Call(ctx, "initialize", CodexInitializeParams(version)); err != nil {
		return answer, err
	}
	if err = rpc.Notify("initialized"); err != nil {
		return answer, err
	}
	raw, err := rpc.Call(ctx, "config/read", map[string]any{"includeLayers": false})
	if err != nil {
		return answer, err
	}
	var cfg struct {
		Config *struct {
			Servers map[string]json.RawMessage `json:"mcp_servers"`
			Plugins map[string]json.RawMessage `json:"plugins"`
			Notify  []string                   `json:"notify"`
		}
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.Config == nil || len(cfg.Config.Notify) > 0 {
		return answer, ErrCodexProtocol
	}
	// An empty table merges with the user's config. Disable entries individually.
	overrides := map[string]any{}
	for section, entries := range map[string]map[string]json.RawMessage{"mcp_servers": cfg.Config.Servers, "plugins": cfg.Config.Plugins} {
		for name := range entries {
			if !workspaceConfigKey.MatchString(name) {
				return answer, ErrCodexProtocol
			}
			overrides[section+"."+name+".enabled"] = false
		}
	}
	raw, err = rpc.Call(ctx, "thread/start", map[string]any{"cwd": cwd, "model": model, "approvalPolicy": "never", "sandbox": "read-only", "ephemeral": true, "environments": []any{}, "config": overrides, "allowProviderModelFallback": false})
	if err != nil {
		return answer, err
	}
	var thread struct {
		Thread struct {
			ID        string
			Ephemeral bool
			Status    struct{ Type string }
		}
		Cwd, Model, ApprovalPolicy string
		InstructionSources         []string
		Sandbox                    struct {
			Type          string
			NetworkAccess bool
		}
	}
	if json.Unmarshal(raw, &thread) != nil || !uuidPattern.MatchString(thread.Thread.ID) || thread.Thread.Status.Type != "idle" || !thread.Thread.Ephemeral || !samePath(thread.Cwd, cwd) || thread.Model != model || thread.Sandbox.Type != "readOnly" || thread.Sandbox.NetworkAccess || thread.ApprovalPolicy != "never" {
		return answer, fmt.Errorf("%w: workspace isolation not confirmed", ErrCodexProtocol)
	}
	// Preserve the agent profile's own global rules. Reject any project
	// instructions discovered on the host before submitting a turn.
	for _, src := range thread.InstructionSources {
		if !samePath(filepath.Dir(src), profile) || (filepath.Base(src) != "AGENTS.md" && filepath.Base(src) != "AGENTS.override.md") {
			return answer, fmt.Errorf("%w: unexpected host instruction source", ErrCodexProtocol)
		}
	}
	props := map[string]any{}
	for _, key := range []string{"text", "tool", "arguments"} {
		props[key] = map[string]any{"type": "string"}
	}
	params := map[string]any{"threadId": thread.Thread.ID, "environments": []any{}, "outputSchema": map[string]any{"type": "object", "properties": props, "required": []string{"text", "tool", "arguments"}, "additionalProperties": false},
		"input": []any{map[string]string{"type": "text", "text": "You are deciding the next action for a separate project computer. It alone executes the listed tools. Follow the supplied conversation and tool definitions. Return one tool name and its arguments as a JSON object encoded as a string, or a final answer in text with tool empty and arguments {}. Never claim an unobserved result.\n" + prompt}}}
	if effort != "" {
		params["effort"] = effort
	}
	var pending []codexFrame
	size := 0
	raw, err = rpc.call(ctx, "turn/start", params, func(f codexFrame) error {
		size += len(f.Params)
		if size > 2<<20 || len(pending) > 256 {
			return ErrCodexProtocol
		}
		pending = append(pending, f)
		return nil
	})
	if err != nil {
		return answer, err
	}
	var started struct{ Turn codexTaskTurn }
	if json.Unmarshal(raw, &started) != nil || started.Turn.ID == "" {
		return answer, ErrCodexProtocol
	}
	var final string
	for {
		var frame codexFrame
		if len(pending) > 0 {
			frame, pending = pending[0], pending[1:]
		} else {
			select {
			case <-ctx.Done():
				return answer, ctx.Err()
			case f, ok := <-rpc.frames:
				if !ok || f.hasID() {
					return answer, ErrCodexProtocol
				}
				frame = f
			}
		}
		var event struct {
			ThreadID, TurnID string
			Turn             codexTaskTurn
			Item             struct{ Type, Text, Phase string }
			TokenUsage       struct{ Total codexTokenCounts }
		}
		if json.Unmarshal(frame.Params, &event) != nil || event.ThreadID != thread.Thread.ID {
			continue
		}
		if frame.Method == "turn/completed" {
			if event.Turn.ID != started.Turn.ID || event.Turn.Status != "completed" || json.Unmarshal([]byte(final), &answer) != nil || answer.Text == "" && answer.Tool == "" {
				return answer, errors.New("Codex не подтвердил завершение шага")
			}
			return answer, nil
		}
		if event.TurnID != started.Turn.ID {
			continue
		}
		switch frame.Method {
		case "thread/tokenUsage/updated":
			u := event.TokenUsage.Total
			if _, valid := u.minus(codexTokenCounts{}); valid {
				answer.Input, answer.Cached, answer.Output = u.InputTokens, u.CachedInputTokens, u.OutputTokens
			}
		case "item/completed", "item/started":
			switch event.Item.Type {
			case "agentMessage":
				if frame.Method == "item/completed" && event.Item.Phase != "commentary" {
					final = event.Item.Text
				}
			case "reasoning", "userMessage", "plan":
			default:
				return answer, ErrCodexProtocol
			}
		}
	}
}
