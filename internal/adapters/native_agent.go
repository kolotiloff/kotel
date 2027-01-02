package adapters

import (
	"encoding/json"
	"errors"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

const NativeTaskPrompt = "Before answering, call kotel_task.read_task with {} to receive the task. This is the only source of the assignment. You are the sole agent for a remote project. Its files and commands are available only through kotel_task MCP tools. Read all pages indicated by read_task. Use project-relative paths. " + ProjectDocumentationInstruction + " Avoid interactive cm diff even from scripts. Use cm cat and a non-interactive comparison instead. Run cm operations individually with short timeouts. Set timeout_seconds for commands, including long builds. After a timeout check for partial effects before proceeding. Do not use host files, other tools, shell or subagents. Return your final answer directly. If the project tools are unavailable, stop." + " " + tasknotes.Instructions

const NativeQuestionMarker = "KOTEL_ASK"

// Only the project worker that can record a native blocking question adds this to the brief.
const NativeQuestionInstruction = `If a decision or missing reference picture blocks all further work, ask your coordinator. Send your entire final reply as ` + NativeQuestionMarker + ` "Your question?" with the question as one JSON string. The task will wait. On resumption, read the question and answer in read_task and continue the same task. Otherwise return your final report directly.`

// The agent owns the full interaction. Its only project is on the paired
// worker. Never inherit the project computer's CLI flags or local permissions.
func NativeInvocation(provider, selector, dir, exe string, window int) ([]string, error) {
	model, effort, err := modelcatalog.Resolve(provider, selector)
	if err != nil || model == "" || strings.HasPrefix(model, "-") {
		return nil, errors.New("missing agent model")
	}
	var args []string
	switch provider {
	case "antigravity":
		model, effort = splitAntigravityModelEffort(model, effort)
		settings := `{"permissions":{"allow":["mcp(kotel_task/*)"],"deny":["read_file(*)","write_file(*)","command(*)","read_url(*)","execute_url(*)"]}}`
		args = []string{"--output-format", "stream-json", "--disable-slash-commands", "--sandbox", "--settings", settings, "--model", model}
	case "claude":
		config, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{TaskServerName: map[string]any{"command": exe, "args": []string{"task-mcp", "--from-env"}}}})
		args = []string{"--output-format", "stream-json", "--verbose", "--mcp-config", string(config), "--tools", "", "--strict-mcp-config", "--setting-sources", "", "--settings", `{"disableAllHooks":true}`, "--disable-slash-commands", "--no-chrome", "--permission-mode", "dontAsk", "--allowedTools", "mcp__kotel_task__*", "--model", model}
	case "codex":
		// Non-interactive exec rejects permission prompts. Approve only this
		// task's MCP channel. The project worker still checks each operation.
		args = disableCodexHostTools([]string{"exec", "--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check", "--json", "--sandbox", "read-only"})
		args = append(args,
			"-c", `web_search="disabled"`,
			"-c", "mcp_servers.kotel_task.command="+strconv.Quote(exe),
			"-c", `mcp_servers.kotel_task.args=["task-mcp","--from-env"]`,
			"-c", `mcp_servers.kotel_task.env_vars=["AGENT_MESSENGER_TASK"]`,
			"-c", "mcp_servers.kotel_task.required=true",
			"-c", `mcp_servers.kotel_task.default_tools_approval_mode="approve"`,
			"--model", model)
		if effort != "" {
			args = append(args, "-c", "model_reasoning_effort="+strconv.Quote(effort))
		}
		return append(appendCodexWindow(args, window), NativeTaskPrompt), nil
	case "cursor":
		cfg := filepath.Join(dir, ".cursor")
		if err := os.Mkdir(cfg, 0700); err != nil {
			return nil, err
		}
		for name, body := range map[string]string{"cli.json": `{"permissions":{"allow":["Mcp(kotel_task:*)"],"deny":["Read(**)","Write(**)","Shell(*)","Shell(**)","WebFetch(*)"]}}`, "sandbox.json": `{"readBoundary":"workspace"}`} {
			if err := os.WriteFile(filepath.Join(cfg, name), []byte(body), 0600); err != nil {
				return nil, err
			}
		}
		return []string{"-p", "--output-format", "stream-json", "--sandbox", "enabled", "--trust", "--model", selector, NativeTaskPrompt}, nil
	default:
		return nil, errors.New("unsupported agent")
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	return append(args, "-p", NativeTaskPrompt), nil
}
