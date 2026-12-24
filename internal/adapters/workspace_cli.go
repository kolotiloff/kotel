package adapters

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// Legacy releases predate the embedded server. Later stable releases
// must also pass the CLI capability check before a new paired launch.
var stableAntigravity = regexp.MustCompile(`^1\.(?:[6-9]|[1-9][0-9]+)\.(?:0|[1-9][0-9]*)$`)

func AntigravityEmbedded(version string) bool {
	return version != "1.6.0" && stableAntigravity.MatchString(version)
}

// Check the option names, not prose mentioning a removed flag.
func AntigravityWorkspaceFlags(help string) bool {
	required := map[string]bool{"--no-server": true, "--sandbox": true, "--settings": true, "--disable-slash-commands": true, "--output-format": true, "--model": true, "--effort": true, "-p": true}
	for line := range strings.SplitSeq(help, "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			delete(required, f[0])
		}
	}
	return len(required) == 0
}

func WorkspaceVersion(provider, version string) bool {
	switch provider {
	case "codex":
		return version == "0.177.3"
	case "antigravity":
		return version == "1.5.31" || version == "1.6.0" || AntigravityEmbedded(version)
	case "cursor":
		return version == "2026.12.10-bbb5732"
	case "claude":
		return version == "2.1.346"
	}
	return false
}

const decisionPrompt = "Decide one action for a separate project computer. Do not use any of your own tools. The other computer alone executes the listed tools. Follow the supplied conversation and tool definitions. Return ONLY a single JSON object, without markdown, with these three string fields: text (your final answer or empty), tool (one exact tool name, or empty for a final answer), arguments (JSON object encoded as a string, or \"{}\"). Never claim an unobserved result.\n"

var errWorkspaceCLI = errors.New("cloud agent did not return a single tool-free decision")

// The caller supplies a fresh private empty directory. Never put the request
// in argv, a project configuration, or an existing conversation.
func WorkspaceInvocation(provider, selector, dir, prompt string) ([]string, []byte, error) {
	model, effort, err := modelcatalog.Resolve(provider, selector)
	if err != nil || model == "" {
		return nil, nil, errWorkspaceCLI
	}
	input := []byte(decisionPrompt + prompt)
	var args []string
	switch provider {
	case "claude":
		args = []string{"-p", "--safe-mode", "--tools", "", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence", "--output-format", "stream-json", "--verbose", "--model", model}
	case "antigravity":
		model, effort = splitAntigravityModelEffort(model, effort)
		settings := `{"permissions":{"deny":["read_file(*)","write_file(*)","command(*)","read_url(*)","execute_url(*)","mcp(*)"]}}`
		args = []string{"--output-format", "stream-json", "--disable-slash-commands", "--sandbox", "--settings", settings, "--model", model, "--input-format", "stream-json", "-p", ""}
		input, err = json.Marshal(map[string]any{"event": "user", "message": map[string]string{"role": "user", "content": string(input), "text": string(input)}})
		if err != nil {
			return nil, nil, err
		}
		input = append(input, '\n')
	case "cursor":
		cfg := filepath.Join(dir, ".cursor")
		if err := os.Mkdir(cfg, 0700); err != nil {
			return nil, nil, err
		}
		for name, body := range map[string]string{
			"cli.json":     `{"permissions":{"allow":[],"deny":["Read(**)","Write(**)","Shell(*)","Shell(**)","WebFetch(*)","Mcp(*:*)"]}}`,
			"sandbox.json": `{"readBoundary":"workspace"}`,
		} {
			if err := os.WriteFile(filepath.Join(cfg, name), []byte(body), 0600); err != nil {
				return nil, nil, err
			}
		}
		args = []string{"-p", "--output-format", "stream-json", "--sandbox", "enabled", "--trust", "--mode", "ask", "--model", selector}
		effort = ""
	default:
		return nil, nil, errWorkspaceCLI
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	return args, input, nil
}

// Accept the terminal provider record only. Progress text and diagnostic
// output cannot be interpreted as instructions for the project worker.
func WorkspaceOutput(provider string, out io.Reader) (WorkspaceDecision, error) {
	var zero, d WorkspaceDecision
	var result TaskEventResult
	scan := bufio.NewScanner(io.LimitReader(out, 8<<20))
	scan.Buffer(nil, 2<<20)
	var raw string
	var usage struct {
		Input  int64 `json:"input_tokens"`
		Output int64 `json:"output_tokens"`
		Cache  int64 `json:"cache_read_tokens"`
	}
	for scan.Scan() {
		line := bytes.TrimSpace(scan.Bytes())
		if len(line) == 0 {
			continue
		}
		var e map[string]any
		if raw != "" || json.Unmarshal(line, &e) != nil || e == nil {
			return zero, errWorkspaceCLI
		}
		if e["type"] == "tool_call" || e["type"] == "tool_result" || e["type"] == "error" {
			return zero, errWorkspaceCLI
		}
		if msg, ok := e["message"].(map[string]any); ok {
			blocks, _ := msg["content"].([]any)
			for _, b := range blocks {
				block, _ := b.(map[string]any)
				if block["type"] == "tool_use" || block["type"] == "tool_result" {
					return zero, errWorkspaceCLI
				}
			}
		}
		if provider == "antigravity" {
			if e["event"] == "step_update" {
				step, _ := e["step_update"].(map[string]any)
				switch step["step_type"] {
				case "user_input", "agent_response", "thinking":
				default:
					return zero, errWorkspaceCLI
				}
			}
			if e["event"] == "result" {
				data, _ := e["result"].(map[string]any)
				raw, _ = data["response"].(string)
				if n, ok := data["usage"]; ok {
					u, _ := json.Marshal(n)
					if json.Unmarshal(u, &usage) != nil {
						return zero, errWorkspaceCLI
					}
				}
			}
		} else if e["type"] == "result" {
			raw, _ = e["result"].(string)
		}
		ParseTaskEvent(provider, line, &result)
	}
	if scan.Err() != nil || !result.Completed || result.Session == "" || result.Conflicting || result.Failure != "" {
		return zero, errWorkspaceCLI
	}
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json\n") && strings.HasSuffix(raw, "\n```") {
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "```json\n"), "\n```")
	}
	if json.Unmarshal([]byte(raw), &d) != nil || d.Tool == "" && strings.TrimSpace(d.Text) == "" {
		return zero, errWorkspaceCLI
	}
	if result.Usage != nil {
		d.Input, d.Cached, d.Output = result.Usage.Input, result.Usage.Cached, result.Usage.Output
	} else if provider == "antigravity" {
		d.Input, d.Cached, d.Output = usage.Input, usage.Cache, usage.Output
	}
	return d, nil
}
