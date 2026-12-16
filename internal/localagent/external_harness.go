package localagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// Only a build with the explicit kotel_harness_check tag registers this
// fixed read fixture. It shares the normal access checks and task receipt.
var nativeReadCheck func(context.Context, RunOptions, *SessionJournal, string, string, string, func(Event)) (RunResult, bool, error)

// External tools are outside the built-in toolbox. Never silently weaken
// messenger-only, read-only or project-scoped permissions to run one.
func runExternalHarness(ctx context.Context, opts RunOptions, j *SessionJournal, history []Message, prevSteps []StepTelemetry, sessionID, model string, emit func(Event)) (RunResult, error) {
	r := RunResult{SessionID: sessionID, Model: model}
	fail := func(err error) (RunResult, error) {
		if r.Failure == "" {
			r.Failure = "harness_error"
		}
		if ctx.Err() != nil {
			r.Failure = "cancelled"
		}
		failure := Event{Type: "failed", Failure: r.Failure, Text: err.Error()}
		if r.Usage.PromptTokens > 0 || r.Usage.CompletionTokens > 0 {
			failure.Usage = &r.Usage
		}
		emit(failure)
		return r, err
	}
	agent := opts.Snapshot.Agent
	if opts.Messenger || agent.ReadOnly || !opts.FullAccess {
		return fail(errors.New("внешний harness не поддерживает ограниченный доступ. Выберите Kotel Harness"))
	}
	version, bin := ResolveHarness(opts.HarnessRoot, agent.Harness, opts.HarnessVersion)
	if bin == "" {
		return fail(errors.New("выбранная версия harness не установлена на этом компьютере"))
	}
	opts.HarnessVersion = version
	user := opts.InitialUser
	if opts.Sink != nil {
		// The journal already contains the original request on a resume.
		brief, err := opts.Sink.ReadTask(len(history) == 0)
		if err != nil {
			return fail(err)
		}
		if nativeReadCheck != nil && opts.OwnerChat && !opts.Benchmark && len(history) == 0 {
			result, handled, err := nativeReadCheck(ctx, opts, j, sessionID, model, brief, emit)
			if handled {
				if err != nil {
					r.Usage = result.Usage
					return fail(err)
				}
				return result, nil
			}
		}
		user = opts.formatPrompt(brief, len(history) == 0)
	}
	if strings.TrimSpace(user) == "" {
		return fail(errors.New("пустое задание для harness"))
	}
	prompt, err := externalPrompt(opts, history, user)
	if err != nil {
		return fail(err)
	}
	home, err := os.MkdirTemp("", "kotel-harness-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(home)
	title := HarnessPackages[agent.Harness].Name + " " + version
	call := fmt.Sprintf("harness-%d", len(history))
	monitor := &harnessMonitor{responses: agent.Harness == "codex-cli", call: call, title: title, model: model, metrics: newSessionMetrics(prevSteps), emit: emit, journal: j, window: opts.Snapshot.Endpoint.ContextWindow, workspace: opts.Workspace}
	monitor.ownerCommands = opts.OwnerChat && !opts.Benchmark && !opts.Messenger
	// A benchmark cannot safely resubmit a failed model request. Stop the
	// CLI's own retry loop without cancelling the parent trial or its peers.
	processCtx := ctx
	paired := pairedHarnessLookup(opts)
	var abort context.CancelCauseFunc
	if paired || opts.Benchmark {
		processCtx, abort = context.WithCancelCause(ctx)
		defer abort(nil)
		if opts.Benchmark {
			monitor.abort = abort
		}
	}
	endpoint := opts.Snapshot.Endpoint
	cliModel := model
	if paired {
		cliModel = harnessModelAlias
		monitor.modelReady = make(chan struct{})
		monitor.model = ""
	}
	stop := func() {}
	if ep := &opts.Snapshot.Endpoint; strings.TrimSpace(ep.BaseURL) != "" {
		stop, err = monitor.start(processCtx, ep)
		if err != nil {
			return fail(errors.New("Не удалось запустить локальное подключение к модели"))
		}
		defer stop()
	}
	cmd, err := externalCommand(opts, cliModel, bin, home)
	if err != nil {
		return fail(err)
	}
	cmd.Stdin = strings.NewReader(prompt)
	if err := j.append(
		JournalEntry{Kind: "message", Message: &Message{Role: "user", Content: user}},
		JournalEntry{Kind: "intent", CallID: call, Tool: title, Args: "{}"},
	); err != nil {
		return fail(err)
	}
	emit(Event{Type: "command_start", Title: call, Text: title, Model: model})
	var stderr harnessDiagnostics
	cmd.Stderr = &stderr
	// Qwen Code 0.30 stops reading an empty pipe after 500 ms. Give the CLI
	// stdin immediately and hold its HTTP requests until discovery completes.
	var lookupErr error
	if paired {
		go func() {
			defer close(monitor.modelReady)
			id, err := NewOpenAIClient(endpoint).RuntimeModel(processCtx, endpoint, model)
			if err != nil || id == "" || strings.ContainsAny(id, "\x00\r\n") || processCtx.Err() != nil {
				lookupErr = errors.New("Не удалось определить загруженную модель NInfer")
				abort(lookupErr)
				return
			}
			monitor.model = id
		}()
	}
	answer, readErr, waitErr := runHarnessProcess(processCtx, cmd, agent.Harness, monitor.progress)
	if paired {
		if waitErr != nil || readErr != nil {
			abort(nil)
		}
		<-monitor.modelReady
	}
	stop()
	monitor.mu.Lock()
	defer monitor.mu.Unlock()
	// Some CLIs run their own tools outside model requests. Keep those
	// confirmations when there is no corresponding proxy observation.
	for _, tool := range monitor.earlyTools {
		monitor.complete(tool.step, 0, tool.action, tool.elapsed)
	}
	if runtime.GOOS == "windows" && agent.Harness == "codex-cli" && !opts.Benchmark && ctx.Err() == nil {
		monitor.diagnoseShell(func() string { return checkCodexReadiness(ctx, opts, cliModel, bin) })
	}
	// The CLI can exit before reporting its final turn count. Keep the
	// same observed requests as the step timeline, including on failure.
	r.StreamTimedOut = monitor.interruptedStream
	r.Steps = monitor.calls
	if r.Steps == 0 {
		r.Steps = answer.Steps
	}
	failCommand := func(err error) (RunResult, error) {
		emit(Event{Type: "command_end", Title: call, Text: "failed", Description: title, Model: model})
		return fail(err)
	}
	if paired {
		if lookupErr != nil && (ctx.Err() != nil || context.Cause(processCtx) == lookupErr) {
			// No inference was forwarded.
			if err := j.RecordResult(call, title, "", "model lookup failed before inference"); err != nil {
				return failCommand(err)
			}
			r.Failure = "provider_error"
			return failCommand(lookupErr)
		}
		if monitor.model != "" {
			model = monitor.model
			r.Model = model
		}
	}
	if monitor.journalErr != nil {
		return failCommand(monitor.journalErr)
	}
	if monitor.usage.PromptTokens > 0 || monitor.usage.CompletionTokens > 0 {
		r.Usage = monitor.usage
	} else if answer.Usage.PromptTokens > 0 || answer.Usage.CompletionTokens > 0 {
		r.Usage = answer.Usage
	}
	if problem, ok := context.Cause(processCtx).(harnessProblem); ok && ctx.Err() == nil {
		return failCommand(fmt.Errorf("%s — %s", title, problem))
	}
	if waitErr != nil && platform.NeverRan(cmd, waitErr) {
		if err := j.RecordResult(call, title, "", "not started"); err != nil {
			return failCommand(err)
		}
		return failCommand(errors.New("не удалось запустить " + title))
	}
	if waitErr != nil || readErr != nil || monitor.problem != "" {
		reason := harnessFailure(readErr, waitErr)
		if errors.Is(readErr, incompleteAnswer) && monitor.calls > 0 {
			reason = "Нет итогового события от агента. Проверьте последний шаг и журнал запуска"
			if monitor.lastTool {
				reason = "Агент остановился после запроса инструмента. Проверьте его результат перед продолжением"
			}
			if monitor.lastReply {
				reason = "Модель ответила, но агент не подтвердил завершение. Проверьте журнал запуска"
			}
		}
		if stderr.problem != "" && (readErr == nil || errors.Is(readErr, incompleteAnswer)) {
			reason = stderr.problem.Error()
		}
		if monitor.problem != "" && (readErr == nil || errors.Is(readErr, incompleteAnswer)) {
			reason = monitor.problem.Error()
		}
		// A caller deadline also interrupts the response stream. Preserve the
		// known cause instead of suggesting a model connection failure.
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return failCommand(fmt.Errorf("%s — превышено время выполнения: %w", title, ctx.Err()))
		}
		return failCommand(fmt.Errorf("%s — %s", title, reason))
	}
	text, usage := answer.Text, answer.Usage
	if r.Usage.PromptTokens > 0 || r.Usage.CompletionTokens > 0 {
		usage = r.Usage
	}
	var images []string
	if reportAttachments(opts) {
		text, images, err = splitHarnessImages(text)
		if err != nil {
			return failCommand(err)
		}
	}
	if err := j.append(
		JournalEntry{Kind: "message", Message: &Message{Role: "assistant", Content: text}},
		JournalEntry{Kind: "tool_result", CallID: call, Tool: title, Output: "completed"},
	); err != nil {
		return failCommand(err)
	}
	emit(Event{Type: "command_end", Title: call, Text: title, Model: model})
	if opts.Sink != nil && !opts.OwnerChat {
		if err := opts.Sink.Report(text, "", "", nil, images); err != nil {
			return fail(err)
		}
	}
	r.Completed = true
	r.Usage = usage
	r.FinalText = text
	emit(Event{Type: "completed", Model: model, Text: text, Usage: &usage})
	return r, nil
}

func datasetHarness(opts RunOptions) bool {
	return opts.Benchmark && opts.BenchmarkAnswerFile && opts.FullAccess && !opts.Messenger && !opts.Snapshot.Agent.ReadOnly
}

// Older installed CLIs keep their original command line and configuration.
func compactDatasetHarness(opts RunOptions, minimum string) bool {
	order, known := buildinfo.CompareVersions(opts.HarnessVersion, minimum)
	return datasetHarness(opts) && known && order >= 0
}

// Keep the current request separate from previous JSON messages. Each
// invocation runs in an isolated home, so the CLI needs the previous turns.
func reportAttachments(opts RunOptions) bool {
	return opts.Sink != nil && !opts.OwnerChat && !opts.Benchmark && !opts.Messenger
}

const imageMarker = "KOTEL_IMAGES "

func splitHarnessImages(text string) (string, []string, error) {
	trimmed := strings.TrimSpace(text)
	n := strings.LastIndexByte(trimmed, '\n') + 1
	raw, ok := strings.CutPrefix(trimmed[n:], imageMarker)
	if !ok {
		return text, nil, nil
	}
	var images []string
	body := strings.TrimSpace(trimmed[:n])
	if body == "" || json.Unmarshal([]byte(raw), &images) != nil || len(images) == 0 || len(images) > 4 {
		return "", nil, errors.New("expected report text followed by KOTEL_IMAGES and a JSON array of 1 to 4 image paths")
	}
	return body, images, nil
}

func externalPrompt(opts RunOptions, history []Message, user string) (string, error) {
	var b strings.Builder
	if instructions := strings.TrimSpace(opts.Snapshot.Agent.Instructions); instructions != "" {
		b.WriteString(instructions + "\n")
	}
	if datasetHarness(opts) {
		tool := "write"
		switch opts.Snapshot.Agent.Harness {
		case "codex-cli":
			tool = "apply_patch"
			user = "<exercise>\n" + user + "\n</exercise>\nUse apply_patch to add the file answer.json now. Write the entire requested JSON object, including its outer key. An array or a value on its own is not an object. After the patch succeeds reply only Done."
		case "pi":
			user = "<exercise>\n" + user + "\n</exercise>\nCall write now with path set to answer.json and content set to the entire serialized JSON object, including its outer key. Do not print the answer in chat. After the write succeeds reply only Done."
		case "opencode":
			user = "Create exactly one file named answer.json in the current working directory. The exercise below specifies its contents.\n<exercise>\n" + user +
				"\n</exercise>\nUse the write tool now. Put the absolute path to answer.json in filePath and the serialized JSON object in content. Do not answer with JSON in chat. After the write succeeds reply only Done."
		case "qwen-code":
			tool = "write_file"
			// This CLI requires absolute paths. Refer to the directory it
			// already knows without adding a host path to the exercise.
			user = "Create one file in your current directory. The following describes the file contents.\n<exercise>\n" + user +
				"\n</exercise>\nUse your write_file tool now. Set file_path to the absolute path of answer.json in the current working directory. Set content to the serialized JSON string. Do not return the JSON in chat. After writing the file reply only Done."
		}
		b.WriteString("Submit the requested JSON by calling the " + tool + " tool to create answer.json in the current working directory. Use the exact directory from your environment. A chat reply alone is not a submission. After the write succeeds, reply briefly.\n")
	}
	if reportAttachments(opts) {
		b.WriteString("Kotel sends your final reply as the task report. Only when requested, attach up to 4 project images (5 MB each) by adding a final line with KOTEL_IMAGES followed by a JSON array of project-relative paths, e.g. KOTEL_IMAGES [\"out/view.png\"].\n")
	}
	if (opts.Snapshot.Agent.Harness == "qwen-code" || opts.OwnerChat) && !opts.Benchmark && !opts.Messenger {
		// Keep safe mode. Describe project skills as files within the workspace,
		// without importing configuration, hooks or user-global directories.
		if skills := projectSkillPrompt(opts.Workspace); skills != "" {
			b.WriteString(skills + "\n")
		}
	}
	if opts.OwnerChat && !opts.Benchmark && !opts.Messenger {
		dir := filepath.ToSlash(opts.Workspace)
		mode := opts.Snapshot.Endpoint.Mode
		if opts.Snapshot.Agent.Harness == "qwen-code" {
			b.WriteString(qwenPathHint(mode, dir))
		} else if prefix := managedDrivePrefix(mode, dir); opts.Snapshot.Agent.Harness == "pi" && prefix != "" {
			b.WriteString("Resolve project-relative file names under " + prefix + ". For file contents call the read tool with the full path in path. Use forward slashes. ")
		} else {
			b.WriteString("Use the current working directory as the project root. Pass relative paths to file tools. Do not invent an absolute path. ")
		}
		b.WriteString("Follow the owner's output format. Omit tool-added line numbers when quoting file contents.\n")
	}
	if len(history) > 0 {
		prior, err := json.Marshal(history)
		if err != nil {
			return "", err
		}
		b.WriteString("Previous conversation for context only:\n")
		b.Write(prior)
		b.WriteString("\nRespond to the current request. Follow the latest follow_up, answer or owner_notes.\n")
	}
	b.WriteString(user)
	return b.String(), nil
}

// A drive path with forward slashes can be copied into tool JSON without
// backslash escapes. Only give the extra prefix to a local managed server.
func managedDrivePrefix(mode, dir string) string {
	if mode == EndpointModeManaged && len(dir) >= 3 && dir[1:3] == ":/" && !strings.ContainsAny(dir, "\r\n") {
		prefix, _ := json.Marshal(strings.TrimRight(dir, "/") + "/")
		return string(prefix)
	}
	return ""
}

func qwenPathHint(mode, dir string) string {
	if prefix := managedDrivePrefix(mode, dir); prefix != "" {
		return "Use absolute paths with forward slashes for Windows file tools. For file_path copy this exact directory prefix and append the requested relative path: " + prefix + ". "
	}
	return "File tools require absolute paths. Use the exact current working directory from your environment as the prefix. Never guess a directory. "
}

func externalCommand(opts RunOptions, model, bin, home string) (*exec.Cmd, error) {
	ep := opts.Snapshot.Endpoint
	base := NewOpenAIClient(ep).BaseURL
	if base == "" || model == "" || strings.ContainsAny(model, "\x00\r\n") {
		return nil, errors.New("не указан сервер или ID модели")
	}
	key := ep.APIKey
	if key == "" {
		key = "kotel-local"
	}
	// Do not inherit cloud credentials, MCP receipts or user CLI preferences.
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home, "XDG_CACHE_HOME=" + home, "APPDATA=" + home, "LOCALAPPDATA=" + home, "NO_COLOR=1", "CI=1", "OPENAI_API_KEY=" + key}
	for _, name := range []string{"SystemRoot", "WINDIR", "PATHEXT", "ComSpec", "TMP", "TEMP", "TMPDIR", "LANG", "LC_ALL"} {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	args := HarnessProgram(opts.HarnessRoot, opts.Snapshot.Agent.Harness, bin)
	if len(args) == 0 {
		return nil, errors.New("для запуска harness требуется Node.js")
	}
	switch opts.Snapshot.Agent.Harness {
	case "pi":
		flags, err := piCommand(home, base, model, ep.ContextWindow, datasetHarness(opts))
		if err != nil {
			return nil, err
		}
		env = append(env, "PI_CODING_AGENT_DIR="+home)
		args = append(args, flags...)
	case "codex-cli":
		env = append(env, "CODEX_HOME="+home)
		if runtime.GOOS == "windows" {
			// MXC needs the host drive in addition to SystemRoot and the
			// isolated LOCALAPPDATA. Do not inherit the owner's profile.
			drive := os.Getenv("SystemDrive")
			if drive == "" {
				drive = filepath.VolumeName(os.Getenv("SystemRoot"))
			}
			if drive != "" {
				env = append(env, "SystemDrive="+drive)
			}
		}
		args = append(args, codexCommand(base, model, ep.ContextWindow, runtime.GOOS)...)
	case "opencode":
		// A fresh OpenCode config otherwise downloads its optional plugin
		// dependencies on every run. Scope npm's offline setting to that
		// directory only. Project commands must keep their own npm settings.
		configDir := filepath.Join(home, "opencode")
		if err := os.Mkdir(configDir, 0700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(configDir, ".npmrc"), []byte("offline=true\n"), 0600); err != nil {
			return nil, err
		}
		if opts.Benchmark || opts.OwnerChat {
			// Changing HOME alone does not stop ancestor skill discovery.
			// Ordinary chats get the bounded project catalog above.
			env = append(env, "OPENCODE_DISABLE_EXTERNAL_SKILLS=1")
		}
		cfg := map[string]any{"enabled_providers": []string{"kotel"}, "autoupdate": false, "share": "disabled", "provider": map[string]any{"kotel": map[string]any{
			"npm": "@ai-sdk/openai-compatible", "name": "Kotel", "options": map[string]string{"baseURL": base, "apiKey": "{env:OPENAI_API_KEY}"}, "models": map[string]any{model: map[string]string{"name": model}},
		}}}
		if compactDatasetHarness(opts, "1.19.6") {
			const prompt = "You are a file submission agent. Create the single requested JSON file using the write tool. For filePath use the absolute path in your current working directory. Put serialized JSON in content. The exercise only describes what goes into the file. Never execute simulated functions. Submit the file, then reply Done."
			cfg["agent"] = map[string]any{"build": map[string]string{"prompt": prompt}}
			// OpenCode groups write and edit under its edit permission.
			cfg["permission"] = map[string]string{"*": "deny", "read": "allow", "edit": "allow", "external_directory": "deny"}
		}
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return nil, err
		}
		env = append(env, "OPENCODE_CONFIG_CONTENT="+string(encoded), "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_MODELS_FETCH=1")
		// The session is private and discarded. Without a title the runner
		// requests another inference just to name it.
		args = append(args, "run", "--format", "json", "--model", "kotel/"+model, "--title", "Kotel")
	case "qwen-code":
		env = append(env, "OPENAI_BASE_URL="+base, "OPENAI_MODEL="+model)
		// Headless auto-edit excludes the shell unless the caller explicitly
		// grants it. Honor full access only for a supervised project task.
		// Piped stdin already runs headlessly. An extra --prompt becomes
		// another instruction and can displace the actual user request.
		args = append(args, "--safe-mode", "--approval-mode", "auto-edit", "--auth-type", "openai", "--model", model, "--openai-base-url", base, "--output-format", "stream-json")
		if opts.Sink != nil && opts.FullAccess && !opts.Snapshot.Agent.ReadOnly && !opts.Messenger && !opts.Benchmark && !opts.BenchmarkAnswerFile {
			args = append(args, "--allowed-tools", "run_shell_command")
		}
		if compactDatasetHarness(opts, "0.30.0") {
			// Safe mode ignores --core-tools. Exclude unused tools and the
			// deferred tool catalog without bypassing CLI approvals. Excluding
			// edit also removes write_file in this version.
			args = append(args, "--exclude-tools",
				"notebook_edit", "tool_call", "tool_search", "skill", "agent",
				"cron_create", "cron_delete", "cron_list", "enter_worktree", "exit_worktree",
				"get_goal", "list_agents", "loop_wakeup", "read_mcp_resource", "record_artifact",
				"report_findings", "send_message", "task_stop", "update_goal", "web_fetch",
				"zoom_image", "glob", "grep_search", "run_shell_command", "write_todo", "todo_write")
		}
	default:
		return nil, errors.New("неизвестный harness")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = opts.Workspace
	cmd.Env = append(env, "PATH="+filepath.Dir(args[0])+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

type harnessAnswer struct {
	Text  string
	Steps int
	Usage UsageMetrics
}

// Let os/exec own the pipe so WaitDelay also bounds inherited stdout.
// Parse the stream concurrently. Closing the reader on failure also unblocks
// the copier in os/exec. Always join the reader, including on a failed start.
func runHarnessProcess(ctx context.Context, cmd *exec.Cmd, id string, progress harnessProgress) (answer harnessAnswer, readErr, waitErr error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer reader.Close()
		answer, readErr = readHarnessOutput(reader, id, progress)
		if readErr != nil {
			cancel()
		}
	}()
	waitErr = platform.RunChildGroup(ctx, cmd)
	_ = writer.Close()
	<-done
	return
}

// Only locally assigned descriptions and numeric status codes may leave
// the parser. Provider messages, stderr and HTTP bodies can contain secrets.
type harnessProblem string

const incompleteAnswer harnessProblem = "Ответ прервался до завершения работы"

func (p harnessProblem) Error() string { return string(p) }

func harnessFailure(readErr, waitErr error) string {
	var problem harnessProblem
	if errors.As(readErr, &problem) && problem != incompleteAnswer {
		return problem.Error()
	}
	var exit *exec.ExitError
	if errors.As(waitErr, &exit) && exit.ExitCode() > 0 {
		return fmt.Sprintf("Программа завершилась с кодом %d без подтверждённого ответа", exit.ExitCode())
	}
	if problem == incompleteAnswer {
		return "Ответ прервался до завершения работы. Проверьте последний шаг и доступность модели"
	}
	if problem != "" {
		return problem.Error()
	}
	// A CLI can emit a complete turn and exit while a child still holds a
	// pipe. Never accept that answer or expose paths and raw process errors.
	switch {
	case errors.Is(waitErr, exec.ErrWaitDelay):
		return "Программа завершилась, но потоки вывода не закрылись вовремя"
	case readErr != nil:
		return "Не удалось прочитать поток событий агента"
	case waitErr != nil:
		return "Не удалось подтвердить завершение программы"
	}
	return "Не удалось подтвердить ответ"
}

// The last argument is used only to correlate local events. It never
// becomes part of the activity text or network payload.
type harnessProgress func(step int, action string, elapsed time.Duration, callID string)

func harnessAction(tool string) string {
	switch tool {
	case "read", "edit", "write", "grep", "glob", "bash", "list", "skill":
		return tool
	case "find":
		return "glob"
	case "tool_search":
		return "lookup"
	case "read_file", "read_many_files":
		return "read"
	case "write_file":
		return "write"
	case "apply_patch", "edit_file", "replace":
		return "edit"
	case "ls", "list_directory":
		return "list"
	case "grep_search", "search_file_content":
		return "grep"
	case "run_shell_command", "powershell", "exec_command", "write_stdin", "shell_command":
		return "bash"
	}
	return "tool"
}

// Streamed assistant messages declare tools. Only a corresponding user
// tool_result is evidence that the call finished. Keep the untrusted payload
// out of progress descriptions, including paths, tool IDs and provider text.
type pendingHarnessCall struct {
	action string
	start  time.Time
}
type harnessCalls struct {
	step    int
	pending map[string]pendingHarnessCall
}

func (h *harnessCalls) observe(kind, subtype string, raw json.RawMessage, progress harnessProgress) {
	if progress == nil {
		return
	}
	if kind == "system" && subtype == "init" && h.step == 0 {
		h.step = 1
		progress(h.step, "start", 0, "")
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
				h.pending = make(map[string]pendingHarnessCall)
			}
			name := part.Name
			if name == "tool_call" {
				// Deferred tools have their actual name inside the wrapper.
				var call struct{ Name string }
				if json.Unmarshal(part.Input, &call) == nil {
					name = call.Name
				}
			}
			h.pending[part.ID] = pendingHarnessCall{harnessAction(name), time.Now()}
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
			progress(h.step, action, time.Since(call.start), part.ToolUseID)
			if len(h.pending) == 0 {
				h.step++
				progress(h.step, "start", 0, "")
			}
		}
	}
}

func harnessOutput(reader io.Reader, id string) (harnessAnswer, error) {
	return readHarnessOutput(reader, id, nil)
}

func readHarnessOutput(reader io.Reader, id string, progress harnessProgress) (harnessAnswer, error) {
	if id == "pi" || id == "codex-cli" {
		return readCLIOutput(reader, id, progress)
	}
	var text strings.Builder
	complete := false
	var result harnessAnswer
	var calls harnessCalls
	usage := &result.Usage
	limited := &io.LimitedReader{R: reader, N: (16 << 20) + 1}
	scan := bufio.NewScanner(limited)
	scan.Buffer(make([]byte, 64<<10), 4<<20)
	for scan.Scan() {
		var ev struct {
			Type, Result, Subtype string
			IsError               bool `json:"is_error"`
			Turns                 int  `json:"num_turns"`
			Error                 json.RawMessage
			Message               json.RawMessage
			Part                  struct {
				Text, Reason, Tool, CallID string
				State                      struct {
					Status string
					Time   struct{ Start, End int64 }
				}
				Tokens struct {
					Input, Output int64
					Cache         struct{ Read, Write int64 }
				}
			}
			Usage struct {
				Input  int64 `json:"input_tokens"`
				Output int64 `json:"output_tokens"`
				Cached int64 `json:"cache_read_input_tokens"`
			}
		}
		if json.Unmarshal(scan.Bytes(), &ev) != nil {
			if strings.TrimSpace(scan.Text()) == "" {
				continue
			}
			return harnessAnswer{}, harnessProblem("Не удалось прочитать формат ответа")
		}
		if ev.Type == "" || ev.Type == "error" || ev.IsError {
			var failure struct {
				Name string
				Data struct{ StatusCode int }
			}
			_ = json.Unmarshal(ev.Error, &failure)
			if code := failure.Data.StatusCode; code >= 400 && code <= 599 {
				return harnessAnswer{}, harnessProblem(fmt.Sprintf("Сервер модели вернул ошибку HTTP %d", code))
			}
			switch failure.Name {
			case "ContextOverflowError":
				return harnessAnswer{}, harnessProblem("Запрос не поместился в контекст модели")
			case "ProviderAuthError":
				return harnessAnswer{}, harnessProblem("Сервер модели отклонил авторизацию")
			case "APIError":
				return harnessAnswer{}, harnessProblem("Не удалось получить ответ от сервера модели")
			}
			return harnessAnswer{}, harnessProblem("Агент сообщил об ошибке при выполнении задания")
		}
		if complete && (ev.Type == "step_finish" || ev.Type == "result" || ev.Type == "step_start" || ev.Type == "text" || ev.Type == "assistant" || ev.Type == "tool_use") {
			return harnessAnswer{}, harnessProblem("Получено несколько завершений одного ответа")
		}
		if id == "opencode" {
			switch ev.Type {
			case "step_start":
				text.Reset()
				if progress != nil {
					progress(result.Steps+1, "start", 0, "")
				}
			case "tool_use":
				if progress != nil {
					action := harnessAction(ev.Part.Tool)
					var elapsed time.Duration
					if span := ev.Part.State.Time; span.Start > 0 && span.End > span.Start && span.End-span.Start <= 86400000 {
						elapsed = time.Duration(span.End-span.Start) * time.Millisecond
					}
					switch ev.Part.State.Status {
					case "completed":
						progress(result.Steps+1, action, elapsed, ev.Part.CallID)
					case "error":
						progress(result.Steps+1, action+"_error", elapsed, ev.Part.CallID)
					}
				}
			case "text":
				text.WriteString(ev.Part.Text)
			case "step_finish":
				result.Steps++
				switch ev.Part.Reason {
				case "stop", "":
					complete = true
				case "length":
					return harnessAnswer{}, harnessProblem("Модель исчерпала лимит токенов ответа")
				case "tool-calls":
					complete = false
					text.Reset()
				default:
					return harnessAnswer{}, harnessProblem("Модель не завершила шаг")
				}
				// This runner reports uncached input separately. The shared
				// prompt count includes both reads and writes to the cache.
				tok := ev.Part.Tokens
				usage.PromptTokens += tok.Input + tok.Cache.Read + tok.Cache.Write
				usage.CachedTokens += tok.Cache.Read
				usage.CompletionTokens += tok.Output
			}
		} else if id == "qwen-code" {
			if ev.Type != "result" {
				if !complete {
					calls.observe(ev.Type, ev.Subtype, ev.Message, progress)
				}
				continue
			}
			if ev.Subtype != "" && ev.Subtype != "success" {
				return harnessAnswer{}, harnessProblem("Агент сообщил об ошибке при выполнении задания")
			}
			complete = true
			result.Steps = ev.Turns
			text.Reset()
			text.WriteString(ev.Result)
			// The result event already includes cache reads in input_tokens.
			usage.PromptTokens, usage.CompletionTokens = ev.Usage.Input, ev.Usage.Output
			usage.CachedTokens = ev.Usage.Cached
		}
		if text.Len() > 1<<20 {
			return harnessAnswer{}, harnessProblem("Ответ превысил допустимый размер")
		}
	}
	if err := scan.Err(); err != nil {
		return harnessAnswer{}, err
	}
	if limited.N == 0 {
		return harnessAnswer{}, harnessProblem("Поток данных превысил допустимый размер")
	}
	if !complete {
		return harnessAnswer{}, incompleteAnswer
	}
	result.Text = strings.TrimSpace(text.String())
	if result.Text == "" {
		// A valid final event can include usage even when it lacks an answer.
		return result, harnessProblem("Модель вернула пустой ответ")
	}
	return result, nil
}

// Keep fixed diagnostic categories only. Child stderr can contain credentials,
// project contents and provider payloads.
type harnessDiagnostics struct{ problem harnessProblem }

func (d *harnessDiagnostics) Write(p []byte) (int, error) {
	if d.problem == "" {
		line := strings.ToLower(string(p))
		switch {
		case strings.Contains(line, "context_length_exceeded"), strings.Contains(line, "contextoverflowerror"):
			d.problem = "Запрос не поместился в контекст модели"
		case strings.Contains(line, "econnrefused"), strings.Contains(line, "econnreset"), strings.Contains(line, "socket hang up"):
			d.problem = "Не удалось подключиться к модели. Проверьте доступность сервера"
		case strings.Contains(line, "heap out of memory"):
			d.problem = "Агенту не хватило памяти. Закройте лишние приложения и повторите запуск"
		}
	}
	return len(p), nil
}
