package localagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

var piPackage = harnessPackage{
	Name:           "Pi",
	Pkg:            "@earendil-works/pi-coding-agent",
	Bin:            "pi",
	MinimumNode:    "22.19.0",
	pathHint:       piPathHint,
	lineLimit:      16 << 20,
	harnessAdapter: piAdapter{},
}

type piAdapter struct{}

func (piAdapter) newDecoder() harnessDecoder { return &piDecoder{} }

func (piAdapter) exercise(user string) (string, string) {
	return "write", "<exercise>\n" + user + "\n</exercise>\nCall write now with path set to answer.json and content set to the entire serialized JSON object, including its outer key. Do not print the answer in chat. After the write succeeds reply only Done."
}

func (piAdapter) configure(l *harnessLaunch) error {
	ep := l.opts.Snapshot.Endpoint
	flags, err := piCommand(l.home, l.base, l.model, ep.ContextWindow, datasetHarness(l.opts), ep.isOpenAIRoute() && !l.opts.Benchmark)
	if err != nil {
		return err
	}
	l.env = append(l.env, "PI_CODING_AGENT_DIR="+l.home)
	l.args = append(l.args, flags...)
	return nil
}

// Only load this per-run hook. Automatic extension discovery stays disabled.
// Pi itself owns the timer and process tree. Reject missing budgets before
// spawning a shell, so the model can correct the call without repeating work.
const piShellBudget = `export default function (pi) {
  pi.on("tool_call", event => {
    if (event.toolName !== "bash" && event.toolName !== "powershell") return;
    const timeout = event.input?.timeout;
    if (!Number.isFinite(timeout) || timeout <= 0) {
      return {block: true, reason: "Shell command was not started. Supply a positive timeout in seconds appropriate to the command. Use a finite non-interactive command."};
    }
  });
}
`

// Each child sees only the short-lived loopback key. Never write the
// endpoint credential to its config or import the owner's CLI login.
func piCommand(home, base, model string, window int, dataset, api bool) ([]string, error) {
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
	// The CLI defaults to five minutes for headers and body inactivity.
	// Let the relay finish first, including its response delivery. This
	// settings file lives only in the isolated worker home.
	settings := map[string]any{"retry": map[string]any{"enabled": false}}
	if api {
		settings["httpIdleTimeoutMs"] = (apiResponseWait + 30*time.Second).Milliseconds()
		settings["retry"] = map[string]any{"enabled": false, "provider": map[string]int{"maxRetries": 0}}
	}
	b, err = json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(home, "settings.json"), b, 0600); err != nil {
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
	flags := []string{"--offline", "--print", "--mode", "json", "--no-session", "--no-extensions", "--no-approve", "--no-mcp", "--provider", "kotel", "--model", model, "--tools", tools}
	if api && !dataset {
		hook := filepath.Join(home, "shell-budget.mjs")
		if err := os.WriteFile(hook, []byte(piShellBudget), 0600); err != nil {
			return nil, err
		}
		flags = append(flags, "--extension", hook, "--append-system-prompt", "For every bash or powershell call supply timeout in seconds. Choose a suitable duration for the work, including long builds and tests. Use non-interactive commands and bounded log reads instead of following a live log indefinitely.")
	}
	return flags, nil
}

func piPathHint(mode, dir string) string {
	if prefix := managedDrivePrefix(mode, dir); prefix != "" {
		return "Resolve project-relative file names under " + prefix + ". For file contents call the read tool with the full path in path. Use forward slashes. "
	}
	return ""
}

type piEvent struct {
	Type, ToolName, ToolCallID string
	IsError, Aborted           bool
	DurationMs                 int64
	Message                    json.RawMessage
}

type piDecoder struct {
	event   piEvent
	stopped bool
}

func (d *piDecoder) consume(line []byte, out *harnessOutputState) error {
	e := &d.event
	if decodeHarnessLine(line, e) != nil || e.Type == "" {
		return malformedEvent
	}
	if e.Type == "error" || e.Type == "turn.failed" || e.Aborted {
		return failedEvent
	}
	if out.finished {
		return malformedEvent
	}
	switch e.Type {
	case "message_end":
		var msg struct {
			Role, StopReason, ErrorMessage string
			Content                        json.RawMessage
			Usage                          struct{ Input, Output, CacheRead, CacheWrite int64 }
		}
		if json.Unmarshal(e.Message, &msg) != nil {
			return malformedEvent
		}
		if msg.Role != "assistant" {
			return nil
		}
		switch msg.StopReason {
		case "length":
			return harnessProblem("Ответ модели прерван из-за лимита токенов")
		case "aborted":
			return harnessProblem("Агент прервал запрос к модели")
		case "error":
			// Only recognized diagnostic categories can leave the decoder.
			var d harnessDiagnostics
			_, _ = d.Write([]byte(msg.ErrorMessage))
			if d.problem != "" {
				return d.problem
			}
			return failedEvent
		}
		d.stopped = msg.StopReason == "stop"
		out.Steps++
		u := msg.Usage
		out.Usage.Add(UsageMetrics{PromptTokens: u.Input + u.CacheRead + u.CacheWrite, CachedTokens: u.CacheRead, CompletionTokens: u.Output})
		out.text.Reset()
		var parts []struct{ Type, Text string }
		if json.Unmarshal(msg.Content, &parts) != nil {
			return malformedEvent
		}
		for _, part := range parts {
			if part.Type == "text" {
				out.text.WriteString(part.Text)
			}
		}
	case "tool_execution_end":
		if out.progress != nil {
			action := harnessAction(e.ToolName)
			if e.IsError {
				action += "_error"
			}
			var elapsed time.Duration
			if e.DurationMs > 0 && e.DurationMs <= 86400000 {
				elapsed = time.Duration(e.DurationMs) * time.Millisecond
			}
			out.progress(out.Steps, action, elapsed, e.ToolCallID, nil)
		}
	case "agent_settled":
		out.finished = d.stopped
	}
	return nil
}
