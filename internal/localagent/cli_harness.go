package localagent

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Each child sees only the short-lived loopback key. Never write the
// endpoint credential to its config or import the owner's CLI login.
func piCommand(home, base, model string, window int, dataset bool) ([]string, error) {
	m := map[string]any{"id": model, "name": model}
	if window > 0 {
		m["contextWindow"] = window
	}
	cfg := map[string]any{"providers": map[string]any{"kotel": map[string]any{
		"api": "openai-completions", "apiKey": "$OPENAI_API_KEY", "baseUrl": base, "models": []any{m},
		"compat": map[string]any{"supportsStore": false, "maxTokensField": "max_tokens"},
	}}}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(home, "models.json"), b, 0600); err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(home, "settings.json"), []byte(`{"retry":{"enabled":false}}`), 0600); err != nil {
		return nil, err
	}
	tools := "read,write,edit,grep,find,ls,bash"
	if dataset {
		// A file submission needs only the supplied input and the answer file.
		// This limits the advertised tools, not filesystem permissions.
		tools = "read,write"
	} else if runtime.GOOS == "windows" {
		tools = "read,write,edit,grep,find,ls,powershell"
	}
	return []string{"--offline", "--print", "--mode", "json", "--no-session", "--no-extensions", "--no-approve", "--no-mcp", "--provider", "kotel", "--model", model, "--tools", tools}, nil
}

// The disposable home has no saved Windows sandbox selection. Request MXC
// explicitly, keeping workspace-write and managed policy. Never retry with
// a less restrictive mode if Windows cannot start the container.
const codexWindowsSandbox = "windows.sandbox=mxc"

func codexCommand(base, model string, window int, goos string) []string {
	// The loopback endpoint is generated locally. Keep the model out of TOML.
	provider := `model_providers.kotel={name="Kotel",base_url=` + strconv.Quote(base) + `,env_key="OPENAI_API_KEY",wire_api="responses",request_max_retries=0,stream_max_retries=0}`
	args := []string{"exec", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check", "--sandbox", "workspace-write", "--json", "--model", model, "-c", `model_provider="kotel"`, "-c", provider}
	if window > 0 {
		args = append(args, "-c", "model_context_window="+strconv.Itoa(window))
	}
	if goos == "windows" {
		args = append(args, "-c", codexWindowsSandbox)
	}
	return append(args, "-")
}

// Consume only public assistant text and the status of executed tools.
// Provider error details, reasoning, IDs and command output stay private.
func readCLIOutput(reader io.Reader, id string, progress harnessProgress) (harnessAnswer, error) {
	var answer harnessAnswer
	var finished, stopped bool
	var text strings.Builder
	starts := make(map[string]time.Time)
	limited := io.LimitedReader{R: reader, N: 64<<20 + 1}
	scan := bufio.NewScanner(&limited)
	scan.Buffer(make([]byte, 64<<10), 16<<20)
	malformed := harnessProblem("Не удалось прочитать формат ответа")
	failed := harnessProblem("Агент сообщил об ошибке при выполнении задания")
	for scan.Scan() {
		if len(strings.TrimSpace(scan.Text())) == 0 {
			continue
		}
		var e struct {
			Type, ToolName, ToolCallID string
			IsError, Aborted           bool
			DurationMs                 int64
			Message                    json.RawMessage
			Item                       struct {
				ID, Type, Text, Status string
				ExitCode               *int `json:"exit_code"`
			}
			Usage struct {
				Input  int64 `json:"input_tokens"`
				Cached int64 `json:"cached_input_tokens"`
				Output int64 `json:"output_tokens"`
			}
		}
		if json.Unmarshal(scan.Bytes(), &e) != nil || e.Type == "" {
			return harnessAnswer{}, malformed
		}
		if e.Type == "error" || e.Type == "turn.failed" || e.Aborted {
			return harnessAnswer{}, failed
		}
		if finished {
			return harnessAnswer{}, malformed
		}
		if id == "pi" {
			switch e.Type {
			case "message_end":
				var msg struct {
					Role, StopReason string
					Content          json.RawMessage
					Usage            struct{ Input, Output, CacheRead, CacheWrite int64 }
				}
				if json.Unmarshal(e.Message, &msg) != nil {
					return harnessAnswer{}, malformed
				}
				if msg.Role != "assistant" {
					continue
				}
				if msg.StopReason == "error" || msg.StopReason == "aborted" || msg.StopReason == "length" {
					return harnessAnswer{}, failed
				}
				stopped = msg.StopReason == "stop"
				answer.Steps++
				u := msg.Usage
				answer.Usage.Add(UsageMetrics{PromptTokens: u.Input + u.CacheRead + u.CacheWrite, CachedTokens: u.CacheRead, CompletionTokens: u.Output})
				text.Reset()
				var parts []struct{ Type, Text string }
				if json.Unmarshal(msg.Content, &parts) != nil {
					return harnessAnswer{}, malformed
				}
				for _, part := range parts {
					if part.Type == "text" {
						text.WriteString(part.Text)
					}
				}
			case "tool_execution_end":
				if progress != nil {
					action := harnessAction(e.ToolName)
					if e.IsError {
						action += "_error"
					}
					var d time.Duration
					if e.DurationMs > 0 && e.DurationMs <= 86400000 {
						d = time.Duration(e.DurationMs) * time.Millisecond
					}
					progress(answer.Steps, action, d, e.ToolCallID)
				}
			case "agent_settled":
				finished = stopped
			}
		} else {
			switch e.Type {
			case "item.started":
				if e.Item.ID != "" && len(starts) < maxPendingHarnessTools {
					starts[e.Item.ID] = time.Now()
				}
			case "item.completed":
				var elapsed time.Duration
				if start, ok := starts[e.Item.ID]; ok {
					elapsed = time.Since(start)
					delete(starts, e.Item.ID)
				}
				switch e.Item.Type {
				case "agent_message":
					text.Reset()
					text.WriteString(e.Item.Text)
				case "command_execution", "file_change", "mcp_tool_call":
					action := map[string]string{"command_execution": "bash", "file_change": "edit", "mcp_tool_call": "tool"}[e.Item.Type]
					if action == "bash" && e.Item.Status == "declined" {
						action = "bash_declined"
					} else if e.Item.Status == "failed" || e.Item.Status == "declined" || (e.Item.ExitCode != nil && *e.Item.ExitCode != 0) {
						action += "_error"
					}
					if progress != nil {
						progress(0, action, elapsed, "")
					}
				}
			case "turn.completed":
				finished = true
				answer.Usage = UsageMetrics{PromptTokens: e.Usage.Input, CachedTokens: e.Usage.Cached, CompletionTokens: e.Usage.Output}
			}
		}
		if text.Len() > 1<<20 {
			return harnessAnswer{}, harnessProblem("Ответ превысил допустимый размер")
		}
	}
	if err := scan.Err(); err != nil {
		return harnessAnswer{}, err
	}
	if limited.N == 0 || !finished {
		return harnessAnswer{}, incompleteAnswer
	}
	answer.Text = strings.TrimSpace(text.String())
	if answer.Text == "" {
		return harnessAnswer{}, harnessProblem("Модель вернула пустой ответ")
	}
	return answer, nil
}

// Responses streams end with response.completed. Do not retain text or
// private reasoning. The terminal response carries all items and usage.
func decodeHarnessResponses(source io.Reader, started time.Time) (ChatResult, error) {
	scan := bufio.NewScanner(source)
	scan.Buffer(make([]byte, 64<<10), 16<<20)
	var first time.Time
	for scan.Scan() {
		raw, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		var e struct {
			Type     string
			Response struct {
				Status string
				Output []struct{ Type, Name, Arguments string }
				Usage  struct {
					Input   int64 `json:"input_tokens"`
					Output  int64 `json:"output_tokens"`
					Details struct {
						Cached int64 `json:"cached_tokens"`
					} `json:"input_tokens_details"`
				}
			}
		}
		if json.Unmarshal([]byte(raw), &e) != nil {
			return ChatResult{}, errors.New("invalid response event")
		}
		var r ChatResult
		u := e.Response.Usage
		r.Usage = UsageMetrics{PromptTokens: u.Input, CachedTokens: u.Details.Cached, CompletionTokens: u.Output}
		switch e.Type {
		case "response.failed", "response.incomplete", "error":
			return r, incompleteAnswer
		case "response.completed":
			if e.Response.Status != "completed" {
				return r, incompleteAnswer
			}

			for _, item := range e.Response.Output {
				if item.Type == "function_call" || item.Type == "custom_tool_call" {
					r.ToolCalls = append(r.ToolCalls, ToolCall{Function: ToolFunction{Name: item.Name, Arguments: item.Arguments}})
				}
			}
			if !first.IsZero() {
				r.Usage.TTFTMs = first.Sub(started).Milliseconds()
			} else {
				first = started
			}
			if sec := time.Since(first).Seconds(); sec > 0.001 {
				r.Usage.TokensPerSec = float64(u.Output) / sec
			}
			return r, nil
		default:
			if strings.HasSuffix(e.Type, ".delta") && first.IsZero() {
				first = time.Now()
			}
		}
	}
	partial := ChatResult{interruptedStream: !first.IsZero()}
	if err := scan.Err(); err != nil {
		return partial, err
	}
	return partial, incompleteAnswer
}
