package localagent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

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
	adapter := HarnessPackages[agent.Harness]
	title := adapter.Name + " " + version
	call := fmt.Sprintf("harness-%d", len(history))
	monitor := &harnessMonitor{adapter: adapter, call: call, title: title, model: model, metrics: newSessionMetrics(prevSteps), emit: emit, journal: j, window: opts.Snapshot.Endpoint.ContextWindow, workspace: opts.Workspace}
	monitor.ownerCommands = opts.OwnerChat && !opts.Benchmark && !opts.Messenger
	if adapter.replyObserver != nil && !opts.Benchmark {
		monitor.newReplyObserver = adapter.replyObserver(opts)
	}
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
	// Some CLIs stop reading an empty pipe after 500 ms. Give the CLI
	// stdin immediately and hold its HTTP requests until discovery completes.
	var lookupErr error
	if paired {
		go func() {
			defer close(monitor.modelReady)
			id, err := NewOpenAIClient(endpoint).RuntimeModel(processCtx, endpoint, model)
			if err != nil || id == "" || strings.ContainsAny(id, "\x00\r\n") || processCtx.Err() != nil {
				lookupErr = errors.New("Не удалось определить загруженную модель NInfer")
				var failure modelHTTPFailure
				if errors.As(err, &failure) {
					lookupErr = failure
				}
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
		monitor.complete(tool.step, 0, tool.action, tool.elapsed, tool.exitCode)
	}
	if probe, ok := adapter.harnessAdapter.(shellProbe); ok && !opts.Benchmark && ctx.Err() == nil {
		monitor.diagnoseShell(func() string { return probe.shellReadiness(ctx, opts, cliModel, bin) })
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
		if monitor.problem != "" && (readErr == nil || errors.Is(readErr, incompleteAnswer) || errors.Is(readErr, failedEvent)) {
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
	if monitor.lastReply && monitor.correctReply != nil {
		text = monitor.correctReply(text)
	}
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
