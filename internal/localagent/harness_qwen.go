package localagent

import (
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"
)

var qwenPackage = harnessPackage{
	classifyTool:         qwenToolDetails,
	replyObserver:        qwenReplyObserver,
	Name:                 "Qwen Code",
	Pkg:                  "@qwen-code/qwen-code",
	Bin:                  "qwen",
	includeProjectSkills: true,
	pathHint:             qwenPathHint,
	lineLimit:            4 << 20,
	harnessAdapter:       qwenAdapter{},
}

// 0.30.0 can interpret a longer second delta that starts with the first
// as a cumulative snapshot. NInfer emits increments. Only restore a
// duplicated prefix when the CLI confirms the entire remaining answer.
func qwenReplyObserver(opts RunOptions) func() harnessReplyObserver {
	if opts.HarnessVersion != "0.30.0" || !opts.Snapshot.Endpoint.usesNInferRuntime() {
		return nil
	}
	return func() harnessReplyObserver { return &qwenPrefix{} }
}

type qwenPrefix struct {
	parts int
	first string
}

func (q *qwenPrefix) delta(s string) {
	q.parts++
	switch q.parts {
	case 1:
		if len(s) <= 32 && strings.TrimSpace(s) == s {
			q.first = s
		}
	case 2:
		if len(s) <= len(q.first) || !strings.HasPrefix(s, q.first) {
			q.first = ""
		}
	}
}

func (q *qwenPrefix) correction(text string) func(string) string {
	prefix := q.first
	if prefix == "" || q.parts < 2 || len(text) > 1<<20 || !strings.HasPrefix(text, prefix+prefix) || strings.Contains(text, imageMarker) {
		return nil
	}
	// Keep a digest, never a second copy of the response. Reconstruct
	// exclusively from the CLI's own text after its successful exit.
	size := len(prefix)
	want := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return func(answer string) string {
		if len(answer) >= size {
			candidate := answer[:size] + answer
			if sha256.Sum256([]byte(candidate)) == want {
				return candidate
			}
		}
		return answer
	}
}

type qwenAdapter struct{}

func (qwenAdapter) newDecoder() harnessDecoder { return &qwenDecoder{} }

func (qwenAdapter) exercise(user string) (string, string) {
	return "write_file", "Create one file in your current directory. The following describes the file contents.\n<exercise>\n" + user +
		"\n</exercise>\nUse your write_file tool now. Set file_path to the absolute path of answer.json in the current working directory. Set content to the serialized JSON string. Do not return the JSON in chat. After writing the file reply only Done."
}

func (qwenAdapter) configure(l *harnessLaunch) error {
	base, model, opts := l.base, l.model, l.opts

	l.env = append(l.env, "OPENAI_BASE_URL="+base, "OPENAI_MODEL="+model)
	// Headless auto-edit excludes the shell unless the caller explicitly
	// grants it. Honor full access only for a supervised project task.
	// Piped stdin already runs headlessly. An extra --prompt becomes
	// another instruction and can displace the actual user request.
	l.args = append(l.args, "--safe-mode", "--approval-mode", "auto-edit", "--auth-type", "openai", "--model", model, "--openai-base-url", base, "--output-format", "stream-json")
	if opts.Sink != nil && opts.FullAccess && !opts.Snapshot.Agent.ReadOnly && !opts.Messenger && !opts.Benchmark && !opts.BenchmarkAnswerFile {
		l.args = append(l.args, "--allowed-tools", "run_shell_command")
	}
	if compactDatasetHarness(opts, "0.30.0") {
		// Safe mode ignores --core-tools. Exclude unused tools and the
		// deferred tool catalog without bypassing CLI approvals. Excluding
		// edit also removes write_file in this version.
		l.args = append(l.args, "--exclude-tools",
			"notebook_edit", "tool_call", "tool_search", "skill", "agent",
			"cron_create", "cron_delete", "cron_list", "enter_worktree", "exit_worktree",
			"get_goal", "list_agents", "loop_wakeup", "read_mcp_resource", "record_artifact",
			"report_findings", "send_message", "task_stop", "update_goal", "web_fetch",
			"zoom_image", "glob", "grep_search", "run_shell_command", "write_todo", "todo_write")
	}
	return nil
}

func qwenPathHint(mode, dir string) string {
	if prefix := managedDrivePrefix(mode, dir); prefix != "" {
		return "Use absolute paths with forward slashes for Windows file tools. For file_path copy this exact directory prefix and append the requested relative path: " + prefix + ". "
	}
	return "File tools require absolute paths. Use the exact current working directory from your environment as the prefix. Never guess a directory. "
}

// Streamed assistant messages declare tools. Only a corresponding user
// tool_result is evidence that the call finished. Keep the untrusted payload
// out of progress descriptions, including paths, tool IDs and provider text.
type pendingQwenCall struct {
	action string
	start  time.Time
}

type qwenCalls struct {
	step    int
	pending map[string]pendingQwenCall
}

func (h *qwenCalls) observe(kind, subtype string, raw json.RawMessage, progress harnessProgress) {
	if progress == nil {
		return
	}
	if kind == "system" && subtype == "init" && h.step == 0 {
		h.step = 1
		progress(h.step, "start", 0, "", nil)
		return
	}
	if kind != "assistant" && kind != "user" {
		return
	}
	var msg struct {
		Content []struct {
			Type, ID, Name string
			Input          json.RawMessage
			ToolUseID      string `json:"tool_use_id"`
			IsError        bool   `json:"is_error"`
		}
	}
	if json.Unmarshal(raw, &msg) != nil {
		return
	}
	if h.step == 0 {
		h.step = 1
	}
	for _, part := range msg.Content {
		if kind == "assistant" && part.Type == "tool_use" && part.ID != "" && len(h.pending) < maxPendingHarnessTools {
			if h.pending == nil {
				h.pending = make(map[string]pendingQwenCall)
			}
			action := harnessAction(part.Name)
			if part.Name == "tool_call" {
				action, _ = qwenToolDetails(ToolFunction{Name: part.Name, Arguments: string(part.Input)})
			}
			h.pending[part.ID] = pendingQwenCall{action, time.Now()}
		}
		if kind == "user" && part.Type == "tool_result" {
			call, found := h.pending[part.ToolUseID]
			if !found {
				continue
			}
			delete(h.pending, part.ToolUseID)
			action := call.action
			if part.IsError {
				action += "_error"
			}
			progress(h.step, action, time.Since(call.start), part.ToolUseID, nil)
			if len(h.pending) == 0 {
				h.step++
				progress(h.step, "start", 0, "", nil)
			}
		}
	}
}

type qwenEvent struct {
	Type, Result, Subtype string
	IsError               bool `json:"is_error"`
	Turns                 int  `json:"num_turns"`
	Error, Message        json.RawMessage
	Usage                 struct {
		Input  int64 `json:"input_tokens"`
		Output int64 `json:"output_tokens"`
		Cached int64 `json:"cache_read_input_tokens"`
	}
}

type qwenDecoder struct {
	event qwenEvent
	calls qwenCalls
}

func (d *qwenDecoder) consume(line []byte, out *harnessOutputState) error {
	ev := &d.event
	if decodeHarnessLine(line, ev) != nil {
		return malformedEvent
	}
	if err := out.checkEvent(ev.Type, ev.IsError, ev.Error); err != nil {
		return err
	}
	if ev.Type != "result" {
		if !out.finished {
			d.calls.observe(ev.Type, ev.Subtype, ev.Message, out.progress)
		}
		return nil
	}
	if ev.Subtype != "" && ev.Subtype != "success" {
		return failedEvent
	}
	out.finished = true
	out.Steps = ev.Turns
	out.text.WriteString(ev.Result)
	// Input already includes cache reads.
	out.Usage = UsageMetrics{PromptTokens: ev.Usage.Input, CompletionTokens: ev.Usage.Output, CachedTokens: ev.Usage.Cached}
	return nil
}

// Qwen Code can defer tool definitions. Unwrap them on both sides
// of the proxy so confirmations match the action seen by the CLI.
func qwenToolDetails(f ToolFunction) (string, string) {
	if f.Name == "tool_call" {
		var wrapped struct {
			Name      string
			Arguments json.RawMessage
		}
		if json.Unmarshal([]byte(f.Arguments), &wrapped) == nil {
			return harnessAction(wrapped.Name), string(wrapped.Arguments)
		}
	}
	return harnessAction(f.Name), f.Arguments
}
