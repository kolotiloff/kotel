package adapters

import (
	"errors"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// BenchmarkArgs creates a fresh, non-resuming invocation without the task
// receipt or coordinator tools. The caller sets the isolated working directory.
func BenchmarkArgs(provider, cli, selection, prompt string, window int) ([]string, error) {
	model, effort, err := modelcatalog.Resolve(provider, selection)
	if err != nil {
		return nil, err
	}
	var args []string
	switch provider {
	case "codex":
		args = []string{cli, "exec", "--json", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--sandbox", "workspace-write"}
		return append(appendCodexWindow(appendCodexModel(args, model, effort), window), prompt), nil
	case "claude":
		args = []string{cli, "-p", "--output-format", "stream-json", "--verbose", "--strict-mcp-config", "--no-session-persistence", "--permission-mode", "acceptEdits"}
	case "cursor":
		args = append(CursorProgram(cli), "-p", "--output-format", "stream-json", "--sandbox", "enabled", "--trust")
	case "antigravity":
		args = []string{cli, "--output-format", "stream-json", "--disable-slash-commands", "--sandbox"}
		model, effort = splitAntigravityModelEffort(model, effort)
	default:
		return nil, errors.New("этот агент не поддерживает бенчмарки")
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	if provider == "antigravity" {
		args = append(args, "-p")
	}
	return append(args, prompt), nil
}
