package localagent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

var codexPackage = harnessPackage{
	classifyTool:   codexToolDetails,
	Name:           "Codex CLI",
	Pkg:            "@openai/codex",
	Bin:            "codex",
	VersionPrefix:  "codex-cli ",
	responses:      true,
	lineLimit:      16 << 20,
	harnessAdapter: codexAdapter{},
	childNames: map[string]string{
		"powershell.exe": "PowerShell", "pwsh.exe": "PowerShell", "cmd.exe": "cmd",
		"python.exe": "Python", "python3.exe": "Python", "node.exe": "Node.js",
		"codex.exe": "Codex CLI", "codex-command-runner.exe": "Command runner",
	},
}

type codexAdapter struct{}

// The Windows workspace helper can inherit both output handles past CLI
// exit. Bound the wait for actual EOF, without delaying clean exits.
const codexWindowsOutputWait = 8 * time.Second

func (codexAdapter) newDecoder() harnessDecoder { return &codexDecoder{} }

func (codexAdapter) exercise(user string) (string, string) {
	return "apply_patch", "<exercise>\n" + user + "\n</exercise>\nUse apply_patch to add the file answer.json now. Write the entire requested JSON object, including its outer key. An array or a value on its own is not an object. After the patch succeeds reply only Done."
}

func (codexAdapter) configure(l *harnessLaunch) error {
	l.env = append(l.env, "CODEX_HOME="+l.home)
	if runtime.GOOS == "windows" {
		l.outputWait = codexWindowsOutputWait
		// MXC needs the host drive in addition to SystemRoot and the
		// isolated LOCALAPPDATA. Do not inherit the owner's profile.
		drive := os.Getenv("SystemDrive")
		if drive == "" {
			drive = filepath.VolumeName(os.Getenv("SystemRoot"))
		}
		if drive != "" {
			l.env = append(l.env, "SystemDrive="+drive)
		}
	}
	l.args = append(l.args, codexCommand(l.base, l.model, l.opts.Snapshot.Endpoint.ContextWindow, runtime.GOOS)...)
	return nil
}

// The disposable home has no saved Windows sandbox selection. Request MXC
// explicitly, keeping workspace-write and managed policy. Never retry with
// a less restrictive mode if Windows cannot start the container.
const codexWindowsSandbox = "windows.sandbox=mxc"

func codexCommand(base, model string, window int, goos string) []string {
	// The loopback endpoint is generated locally. Keep the model out of TOML.
	provider := `model_providers.kotel={name="Kotel",base_url=` + strconv.Quote(base) + `,env_key="OPENAI_API_KEY",wire_api="responses",request_max_retries=0,stream_max_retries=0}`
	args := []string{"exec", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check", "--sandbox", "workspace-write", "--json", "--model", model, "-c", `model_provider="kotel"`, "-c", provider}
	// A fresh harness home has no installed plugins. Avoid starting a
	// marketplace clone that can outlive the CLI and race home cleanup.
	args = append(args, "-c", "features.plugins=false")
	if window > 0 {
		args = append(args, "-c", "model_context_window="+strconv.Itoa(window))
	}
	if goos == "windows" {
		args = append(args, "-c", codexWindowsSandbox)
	}
	return append(args, "-")
}

func (codexAdapter) shellReadiness(ctx context.Context, opts RunOptions, model, bin string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	return checkCodexReadiness(ctx, opts, model, bin)
}

type codexEvent struct {
	Type    string
	Aborted bool
	Item    struct {
		ID, Type, Text, Status, Phase string
		CallID                        string `json:"call_id"`
		ExitCode                      *int   `json:"exit_code"`
	}
	Usage struct {
		Input  int64 `json:"input_tokens"`
		Cached int64 `json:"cached_input_tokens"`
		Output int64 `json:"output_tokens"`
	}
}

type codexDecoder struct {
	event  codexEvent
	starts map[string]time.Time
}

func (d *codexDecoder) consume(line []byte, out *harnessOutputState) error {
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
	case "item.started":
		if e.Item.ID != "" && len(d.starts) < maxPendingHarnessTools {
			if d.starts == nil {
				d.starts = make(map[string]time.Time)
			}
			d.starts[e.Item.ID] = time.Now()
		}
	case "item.completed":
		var elapsed time.Duration
		if start, ok := d.starts[e.Item.ID]; ok {
			elapsed = time.Since(start)
			delete(d.starts, e.Item.ID)
		}
		switch e.Item.Type {
		case "agent_message":
			// Older providers omit phase. A completed progress item alone
			// cannot establish a final answer, even if the turn ended.
			if e.Item.Phase != "" && e.Item.Phase != "final_answer" {
				return nil
			}
			out.text.Reset()
			out.text.WriteString(e.Item.Text)
		case "command_execution", "file_change", "mcp_tool_call":
			action := "tool"
			if e.Item.Type == "command_execution" {
				action = "bash"
			} else if e.Item.Type == "file_change" {
				action = "edit"
			}
			if action == "bash" && e.Item.Status == "declined" {
				action = "bash_declined"
			} else if e.Item.Status == "failed" || e.Item.Status == "declined" || (e.Item.ExitCode != nil && *e.Item.ExitCode != 0) {
				action += "_error"
			}
			if out.progress != nil {
				out.progress(0, action, elapsed, e.Item.CallID, e.Item.ExitCode)
			}
		}
	case "turn.completed":
		out.finished = true
		out.Usage = UsageMetrics{PromptTokens: e.Usage.Input, CachedTokens: e.Usage.Cached, CompletionTokens: e.Usage.Output}
	}
	return nil
}

// A write_stdin request polls an existing command. The CLI emits only
// one command completion, even if the model polls multiple times.
func codexToolDetails(f ToolFunction) (string, string) {
	if f.Name == "functions.exec" || f.Name == "functions.wait" {
		return "script", ""
	}
	if f.Name == "write_stdin" {
		return "stdin", ""
	}
	return harnessAction(f.Name), f.Arguments
}
