package localagent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
)

// RunOptions configures one execution of Kotel's built-in local harness.
type RunOptions struct {
	HarnessRoot, HarnessVersion string
	SessionID                   string
	Snapshot                    TaskSnapshot
	Workspace                   string
	FullAccess                  bool
	OwnerChat                   bool
	Messenger                   bool
	Benchmark                   bool
	SkillRoots                  []string // optional override; defaults to <workspace>/.agents/skills + ~/.agents/skills
	InitialUser                 string
	JournalPath                 string
	Client                      LLMClient
	Sink                        TaskSink
	Emit                        func(Event)
}

// RunResult summarizes the outcome of one harness run.
type RunResult struct {
	SessionID       string
	Model           string
	Usage           UsageMetrics
	FinalText       string
	Steps           int
	Compactions     int
	ReviewReminders int
	Completed       bool
	Failure         string
}

// BuildSystemPrompt returns a deterministic, KV-cache-friendly system prompt
// with no dynamic timestamps so prefix caching hits across every step.
func BuildSystemPrompt(opts RunOptions, profile EffortProfile) string {
	return buildSystemPrompt(opts, profile, skillPrompt(opts.skillRoots()))
}

// Benchmarks must be repeatable across computers without sending a local
// skill inventory and private paths to the inference endpoint.
func (opts RunOptions) skillRoots() []string {
	if opts.Messenger || opts.Benchmark {
		return nil
	}
	if len(opts.SkillRoots) > 0 {
		return opts.SkillRoots
	}
	return DefaultSkillRoots(opts.Workspace)
}

func skillPrompt(roots []string) string {
	return FormatSkillsPrompt(DiscoverSkills(roots...))
}

func buildSystemPrompt(opts RunOptions, profile EffortProfile, skillsBlock string) string {
	var b strings.Builder
	if opts.Messenger {
		b.WriteString("You are a Kotel test worker. Use ONLY the Kotel tools: call read_task first, then call exactly one of report, ask or ask_owner, then stop.")
		return b.String()
	}
	if opts.OwnerChat {
		b.WriteString("You are a local coding agent replying directly to the owner inside Kotel. ")
		if opts.Sink != nil {
			b.WriteString("First call read_task to read the request and project rules. ")
		}
		b.WriteString("Use the available tools carefully and answer in the owner's language.")
	} else {
		b.WriteString("You are a local coding agent started by Kotel for one task in this project folder. ")
		if opts.Sink != nil {
			b.WriteString("First call read_task to get your task brief and project rules. ")
		}
		b.WriteString("Explore only the files you need, read files before editing, and verify code changes with project tests when available. ")
		if !opts.Benchmark {
			if opts.Sink != nil {
				b.WriteString("Finish with exactly one of report, ask, or ask_owner, then stop.")
			}
			b.WriteString("\n")
			b.WriteString(adapters.WorkerProtocolRules)
		} else {
			b.WriteString("Return your final answer as text.")
		}
	}
	if opts.Snapshot.Agent.ReadOnly {
		b.WriteString("\nYou are running in strict read-only mode: do not attempt to modify files or run shell commands.")
	} else if profile.RequireDiffRev {
		b.WriteString("\nBefore finishing after code changes, review git diff and verify relevant tests pass. If tests were already failing before your edit, report that evidence clearly.")
	} else if profile.RequireTests {
		b.WriteString("\nAfter editing code, run relevant project tests before reporting.")
	}
	if extra := strings.TrimSpace(opts.Snapshot.Agent.Instructions); extra != "" {
		b.WriteString("\n\nAgent instructions:\n")
		b.WriteString(extra)
	}
	if skillsBlock != "" {
		b.WriteString("\n\n")
		b.WriteString(skillsBlock)
	}
	return b.String()
}

// Run executes the local agent loop until completion, cancellation, unresolved
// crash intent, loop limit, or step limit.
func Run(ctx context.Context, opts RunOptions) (RunResult, error) {
	emit := opts.Emit
	if emit == nil {
		emit = func(Event) {}
	}
	model := opts.Snapshot.EffectiveModel()
	sessionID := strings.TrimSpace(opts.SessionID)
	if sessionID == "" {
		sessionID = "local-session"
	}

	client := opts.Client
	if client == nil {
		client = NewOpenAIClient(opts.Snapshot.Endpoint)
		if opts.Snapshot.Endpoint.usesNInferRuntime() {
			// Resolve once per run, including resumes, before sending any chat.
			listCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			models, err := client.ListModels(listCtx)
			cancel()
			if err == nil {
				model, err = selectNInferModel(model, models)
			}
			if err != nil {
				emit(Event{Type: "failed", Failure: "provider_error", Text: err.Error()})
				return RunResult{SessionID: sessionID, Failure: "provider_error"}, err
			}
		}
	}
	if model == "" {
		return RunResult{Failure: "missing_model"}, errors.New("local agent model is required")
	}

	profile := ResolveEffortProfile(opts.Snapshot)
	journal, err := OpenJournal(opts.JournalPath)
	if err != nil {
		return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
	}

	emit(Event{Type: "session_init", SessionID: sessionID, Model: model})

	history, unresolved, err := journal.Load()
	if err != nil {
		emit(Event{Type: "failed", Failure: "journal_error", Text: err.Error()})
		return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
	}
	if unresolved != nil {
		msg := unresolved.Error()
		emit(Event{Type: "failed", Failure: "uncertain_tool_outcome", Text: msg})
		return RunResult{SessionID: sessionID, Model: model, Failure: "uncertain_tool_outcome"}, unresolved
	}

	if h := opts.Snapshot.Agent.Harness; h != "" && h != "kotel" {
		return runExternalHarness(ctx, opts, journal, history, sessionID, model, emit)
	}
	toolbox := NewToolbox(opts.Workspace, opts.Snapshot.Agent.ReadOnly, opts.FullAccess, opts.Messenger, opts.Sink, profile.StepTimeout)
	toolbox.ExtraReadRoots = opts.skillRoots()
	skillsBlock := skillPrompt(toolbox.ExtraReadRoots)
	tools := toolbox.Definitions()
	known := toolbox.KnownToolMap()

	// Initialize append-only history on first run, keeping a fixed prefix.
	if len(history) == 0 {
		sysMsg := Message{Role: "system", Content: buildSystemPrompt(opts, profile, skillsBlock)}
		if err := journal.AppendMessage(sysMsg); err != nil {
			return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
		}
		history = append(history, sysMsg)
	}
	initialUser := strings.TrimSpace(opts.InitialUser)
	if initialUser == "" {
		initialUser = "Begin by calling read_task."
	}
	userMsg := Message{Role: "user", Content: initialUser}
	if err := journal.AppendMessage(userMsg); err != nil {
		return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
	}
	history = append(history, userMsg)

	var totalUsage UsageMetrics
	var finalText string
	var lastErrSig string
	var lastPromptTokens int64
	var speedSum float64
	var speedCount int
	var stepTelemetry []StepTelemetry
	var priorPromptTokens, priorCachedTokens, priorOutputTokens int64
	if prevSteps, sErr := journal.LoadStepTelemetry(); sErr == nil && len(prevSteps) > 0 {
		stepTelemetry = append(stepTelemetry, prevSteps...)
		for _, ps := range prevSteps {
			if ps.TokensPerSec > 0 {
				speedSum += ps.TokensPerSec
				speedCount++
			}
			priorPromptTokens += ps.PromptTokens
			priorCachedTokens += ps.CachedTokens
			priorOutputTokens += ps.OutputTokens
		}
	}
	skillsChars := len(skillsBlock)
	repeatErrs, lastErrStep := 0, 0
	repeatRejects := 0
	blockedRepeats := 0
	callCounts := make(map[string]int)
	loopBreakReason := ""
	compactions := 0
	stepsUsed := 0
	reviewer := newReviewTracker(opts, profile)

stepLoop:
	for step := 1; step <= profile.MaxSteps; step++ {
		stepsUsed = step
		if ctx.Err() != nil {
			emit(Event{Type: "failed", Failure: "cancelled", Text: ctx.Err().Error()})
			return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step - 1, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "cancelled"}, ctx.Err()
		}

		// Compact older middle steps if approaching the endpoint's context window,
		// preserving the deterministic system prefix and recent tool pairs.
		if ShouldCompact(history, lastPromptTokens, opts.Snapshot.Endpoint.ContextWindow) {
			compacted, summary, ok := CompactHistory(ctx, client, model, history, DefaultCompactionKeepTail)
			if ok {
				if err := journal.RecordCompaction(compacted); err != nil {
					emit(Event{Type: "failed", Failure: "journal_error", Text: err.Error()})
					return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step - 1, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "journal_error"}, err
				}
				history = compacted
				compactions++
				lastPromptTokens = 0
				emit(Event{Type: "compaction", Model: model, Text: summary})
			}
		}

		thinkingOpen := false
		turnRes, err := client.StreamChat(ctx, ChatRequest{
			Model:           model,
			Messages:        history,
			Tools:           tools,
			ReasoningEffort: profile.Effort,
		}, StreamCallbacks{
			OnReasoningDelta: func(delta string) {
				if !thinkingOpen {
					thinkingOpen = true
					emit(Event{Type: "thinking_start", Title: fmt.Sprintf("step-%d", step)})
				}
			},
			OnTextDelta: func(delta string) {
				if thinkingOpen {
					thinkingOpen = false
					emit(Event{Type: "thinking_end", Title: fmt.Sprintf("step-%d", step)})
				}
				emit(Event{Type: "text_delta", Text: delta})
			},
		})
		if thinkingOpen {
			emit(Event{Type: "thinking_end", Title: fmt.Sprintf("step-%d", step)})
		}
		if err != nil {
			failure := "provider_error"
			if ctx.Err() != nil {
				failure = "cancelled"
			}
			emit(Event{Type: "failed", Failure: failure, Text: err.Error()})
			return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Failure: failure}, err
		}

		totalUsage.Add(turnRes.Usage)
		if turnRes.Usage.PromptTokens > 0 {
			lastPromptTokens = turnRes.Usage.PromptTokens
		}

		parsed := ParseAssistantOutput(
			turnRes.Text,
			turnRes.Reasoning,
			turnRes.ToolCalls,
			known,
			opts.Snapshot.Endpoint.AllowTextToolCalls,
		)

		if turnRes.Usage.TokensPerSec > 0 {
			speedSum += turnRes.Usage.TokensPerSec
			speedCount++
		}
		var stepCachePct float64
		if turnRes.Usage.PromptTokens > 0 {
			stepCachePct = float64(turnRes.Usage.CachedTokens) * 100 / float64(turnRes.Usage.PromptTokens)
		}
		stepEntry := StepTelemetry{
			Step:            len(stepTelemetry) + 1,
			Action:          summarizeStepAction(parsed.ToolCalls),
			TokensPerSec:    turnRes.Usage.TokensPerSec,
			TTFTMs:          turnRes.Usage.TTFTMs,
			PromptTokens:    turnRes.Usage.PromptTokens,
			CachedTokens:    turnRes.Usage.CachedTokens,
			OutputTokens:    turnRes.Usage.CompletionTokens,
			CacheHitPercent: stepCachePct,
		}
		stepTelemetry = append(stepTelemetry, stepEntry)
		_ = journal.RecordStepTelemetry(stepEntry)
		var avgSpeed float64
		if speedCount > 0 {
			avgSpeed = speedSum / float64(speedCount)
		}
		accPrompt := priorPromptTokens + totalUsage.PromptTokens
		accCached := priorCachedTokens + totalUsage.CachedTokens
		accOutput := priorOutputTokens + totalUsage.CompletionTokens
		var totalCachePct float64
		if accPrompt > 0 {
			totalCachePct = float64(accCached) * 100 / float64(accPrompt)
		}
		ctxUsed := lastPromptTokens + turnRes.Usage.CompletionTokens
		telemetrySnap := &TaskTelemetry{
			TokensPerSec:    turnRes.Usage.TokensPerSec,
			AvgTokensPerSec: avgSpeed,
			TTFTMs:          turnRes.Usage.TTFTMs,
			CacheHitPercent: totalCachePct,
			Calls:           len(stepTelemetry),
			PromptTokens:    accPrompt,
			CachedTokens:    accCached,
			OutputTokens:    accOutput,
			ContextUsed:     ctxUsed,
			ContextCapacity: int64(EffectiveContextWindow(opts.Snapshot.Endpoint.ContextWindow)),
			Breakdown:       estimateContextBreakdown(history, skillsChars, ctxUsed),
			Steps:           append([]StepTelemetry(nil), stepTelemetry...),
		}
		emit(Event{Type: "usage", Model: model, Usage: &turnRes.Usage, Telemetry: telemetrySnap})

		assistantMsg := Message{
			Role:      "assistant",
			Content:   parsed.Text,
			ToolCalls: parsed.ToolCalls,
		}
		if err := journal.AppendMessage(assistantMsg); err != nil {
			return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Failure: "journal_error"}, err
		}
		history = append(history, assistantMsg)

		if parsed.Text != "" {
			finalText = parsed.Text
		}

		if len(parsed.ToolCalls) == 0 {
			if len(parsed.Rejected) > 0 {
				repeatRejects++
				if repeatRejects >= 3 {
					loopBreakReason = "repeated_rejected_tool_calls"
					break stepLoop
				}
				note := "Your previous tool call was rejected (" + strings.Join(parsed.Rejected, "; ") + "). Use only allowed tools with valid JSON arguments."
				errMsg := Message{Role: "user", Content: note}
				_ = journal.AppendMessage(errMsg)
				history = append(history, errMsg)
				continue
			}
			repeatRejects = 0
			if reminder, ok := reviewer.NeedsVerification(); ok && step < profile.MaxSteps {
				emit(Event{Type: "self_review", Model: model, Text: reminder})
				remMsg := Message{Role: "user", Content: reminder}
				_ = journal.AppendMessage(remMsg)
				history = append(history, remMsg)
				continue
			}
			// A previous tool preamble is never the answer to a benchmark.
			if opts.Benchmark && parsed.Text == "" {
				msg := "модель не вернула итоговый ответ"
				emit(Event{Type: "failed", Failure: "empty_answer", Text: msg})
				return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Failure: "empty_answer"}, errors.New(msg)
			}
			// Direct final answer without tool calls completes the turn.
			emit(Event{Type: "completed", Model: model, Text: finalText, Usage: &totalUsage})
			return RunResult{
				SessionID:       sessionID,
				Model:           model,
				Usage:           totalUsage,
				FinalText:       finalText,
				Steps:           step,
				Compactions:     compactions,
				ReviewReminders: reviewer.remindersSent,
				Completed:       true,
			}, nil
		}

		repeatRejects = 0
		for _, tc := range parsed.ToolCalls {
			if ctx.Err() != nil {
				emit(Event{Type: "failed", Failure: "cancelled", Text: ctx.Err().Error()})
				return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "cancelled"}, ctx.Err()
			}

			// Guard against identical non-terminal tool calls looping indefinitely
			// when the workspace has not changed between calls.
			callSig := tc.Function.Name + "\x00" + strings.TrimSpace(tc.Function.Arguments)
			isTerminalCall := tc.Function.Name == "report" || tc.Function.Name == "ask" || tc.Function.Name == "ask_owner"
			if !isTerminalCall {
				callCounts[callSig]++
				if callCounts[callSig] >= 3 {
					blockedRepeats++
					blockMsg := fmt.Sprintf("Duplicate tool call blocked: you already called %s with these exact arguments %d times without changing any files. Use the results you already have or provide your final answer now.", tc.Function.Name, callCounts[callSig]-1)
					toolMsg := Message{
						Role:       "tool",
						ToolCallID: tc.ID,
						Name:       tc.Function.Name,
						Content:    blockMsg,
					}
					if err := journal.AppendMessage(toolMsg); err != nil {
						return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "journal_error"}, err
					}
					history = append(history, toolMsg)
					if blockedRepeats >= 2 {
						loopBreakReason = "repeated_tool_calls"
						break stepLoop
					}
					continue
				}
			}

			// Gate Kotel's terminal report call when medium/high effort requires
			// verification after code edits.
			if tc.Function.Name == "report" && step < profile.MaxSteps {
				if reminder, ok := reviewer.NeedsVerification(); ok {
					emit(Event{Type: "self_review", Model: model, Text: reminder})
					toolMsg := Message{
						Role:       "tool",
						ToolCallID: tc.ID,
						Name:       tc.Function.Name,
						Content:    reminder,
					}
					if err := journal.AppendMessage(toolMsg); err != nil {
						return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "journal_error"}, err
					}
					history = append(history, toolMsg)
					continue
				}
			}

			mutating := IsMutating(tc.Function.Name)
			if mutating {
				if err := journal.RecordIntent(tc.ID, tc.Function.Name, tc.Function.Arguments); err != nil {
					emit(Event{Type: "failed", Failure: "journal_error", Text: err.Error()})
					return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "journal_error"}, err
				}
			}

			var command string
			if !isKotelOp(tc.Function.Name) {
				command = adapters.LocalCommandText(tc.Function.Name, tc.Function.Arguments)
				emit(Event{Type: "command_start", Title: tc.ID, Text: command})
			}

			outcome := toolbox.Execute(ctx, tc)
			reviewer.ObserveTool(tc.Function.Name, tc.Function.Arguments, outcome)

			// If a file-mutating tool succeeded, clear duplicate-call history so
			// subsequent reads/tests reflect the updated workspace.
			if mutating && tc.Function.Name != "run_command" && !outcome.IsError {
				clear(callCounts)
				blockedRepeats = 0
			} else if !isTerminalCall && !outcome.Terminal && callCounts[callSig] == 2 {
				outcome.Output += "\n\n[Note: You already ran this exact tool call with no file changes since. Do not repeat it again; use the information you already have or finish your answer.]"
			}

			if mutating {
				errText := ""
				if outcome.IsError {
					errText = outcome.Output
				}
				if err := journal.RecordResult(tc.ID, tc.Function.Name, outcome.Output, errText); err != nil {
					emit(Event{Type: "failed", Failure: "journal_error", Text: err.Error()})
					return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "journal_error"}, err
				}
			}

			if command != "" {
				end := Event{Type: "command_end", Title: tc.ID, Text: command}
				if outcome.IsError {
					end.Text, end.Description = "failed", command
				}
				emit(end)
			}

			toolMsg := Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    outcome.Output,
			}
			if err := journal.AppendMessage(toolMsg); err != nil {
				return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: step, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: "journal_error"}, err
			}
			history = append(history, toolMsg)

			if outcome.Terminal {
				emit(Event{Type: "completed", Model: model, Text: finalText, Usage: &totalUsage})
				return RunResult{
					SessionID:       sessionID,
					Model:           model,
					Usage:           totalUsage,
					FinalText:       finalText,
					Steps:           step,
					Compactions:     compactions,
					ReviewReminders: reviewer.remindersSent,
					Completed:       true,
				}, nil
			}

			if outcome.IsError {
				sig := tc.Function.Name + ":" + outcome.Output
				if sig == lastErrSig {
					// Batched calls precede feedback. Count a repeated failure
					// only once per turn in which the model could correct it.
					if step != lastErrStep {
						repeatErrs++
					}
				} else {
					lastErrSig = sig
					repeatErrs = 1
				}
				lastErrStep = step
				if repeatErrs >= profile.MaxRepeats {
					msg := fmt.Sprintf("stopped after %d identical tool errors (%s)", repeatErrs, tc.Function.Name)
					emit(Event{Type: "failed", Failure: "loop_detected", Text: msg})
					return RunResult{
						SessionID:       sessionID,
						Model:           model,
						Usage:           totalUsage,
						Steps:           step,
						Compactions:     compactions,
						ReviewReminders: reviewer.remindersSent,
						Failure:         "loop_detected",
					}, errors.New(msg)
				}
			} else {
				lastErrSig = ""
				repeatErrs = 0
			}
		}
	}

	// A limit summary helps a person in chat, but isn't a completed trial.
	if opts.Benchmark {
		failure, msg := "max_steps", fmt.Sprintf("достигнут лимит шагов (%d)", profile.MaxSteps)
		if loopBreakReason != "" {
			failure, msg = "loop_detected", "повторяются одинаковые или недопустимые вызовы инструментов"
		}
		if ctx.Err() != nil {
			failure, msg = "cancelled", ctx.Err().Error()
		}
		emit(Event{Type: "failed", Failure: failure, Text: msg})
		return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: stepsUsed, Failure: failure}, errors.New(msg)
	}

	// Reached profile.MaxSteps or broke out of a repeated-call loop: run one
	// final tool-free turn so the user receives a graceful summary instead of
	// an abrupt exit-code-1 failure with no text.
	if ctx.Err() == nil {
		wrapPrompt := fmt.Sprintf(
			"You reached the step limit (%d steps). Do not call any tools. Summarize clearly what you found or completed so far, and what prevented you from finishing.",
			profile.MaxSteps,
		)
		if loopBreakReason != "" {
			wrapPrompt = "Tool execution was stopped because you repeated identical or invalid tool calls. Do not call any tools. Using the information you already gathered, provide your clearest final answer now."
		}
		wrapMsg := Message{
			Role:    "user",
			Content: wrapPrompt,
		}
		_ = journal.AppendMessage(wrapMsg)
		history = append(history, wrapMsg)

		thinkingOpen := false
		turnRes, sumErr := client.StreamChat(ctx, ChatRequest{
			Model:           model,
			Messages:        history,
			Tools:           nil,
			ReasoningEffort: profile.Effort,
		}, StreamCallbacks{
			OnReasoningDelta: func(delta string) {
				if !thinkingOpen {
					thinkingOpen = true
					emit(Event{Type: "thinking_start", Title: "final-summary"})
				}
			},
			OnTextDelta: func(delta string) {
				if thinkingOpen {
					thinkingOpen = false
					emit(Event{Type: "thinking_end", Title: "final-summary"})
				}
				emit(Event{Type: "text_delta", Text: delta})
			},
		})
		if thinkingOpen {
			emit(Event{Type: "thinking_end", Title: "final-summary"})
		}
		if sumErr == nil {
			totalUsage.Add(turnRes.Usage)
			parsed := ParseAssistantOutput(turnRes.Text, turnRes.Reasoning, nil, nil, false)
			summary := strings.TrimSpace(parsed.Text)
			if summary == "" {
				summary = strings.TrimSpace(finalText)
			}
			limitNote := fmt.Sprintf("Достигнут лимит шагов (%d).", profile.MaxSteps)
			if loopBreakReason != "" {
				limitNote = "Остановлено из-за повтора одинаковых вызовов инструментов."
			}
			if summary != "" {
				summary = summary + "\n\n" + limitNote
			} else {
				summary = limitNote
			}
			_ = journal.AppendMessage(Message{Role: "assistant", Content: summary})
			emit(Event{Type: "completed", Model: model, Text: summary, Usage: &totalUsage})
			return RunResult{
				SessionID:       sessionID,
				Model:           model,
				Usage:           totalUsage,
				FinalText:       summary,
				Steps:           stepsUsed,
				Compactions:     compactions,
				ReviewReminders: reviewer.remindersSent,
				Completed:       true,
			}, nil
		}
	}

	msg := fmt.Sprintf("reached step limit (%d steps)", profile.MaxSteps)
	emit(Event{Type: "failed", Failure: "max_steps", Text: msg})
	return RunResult{
		SessionID:       sessionID,
		Model:           model,
		Usage:           totalUsage,
		Steps:           profile.MaxSteps,
		Compactions:     compactions,
		ReviewReminders: reviewer.remindersSent,
		Failure:         "max_steps",
	}, errors.New(msg)
}

func summarizeStepAction(calls []ToolCall) string {
	if len(calls) == 0 {
		return "Ответ модели"
	}
	tc := calls[0]
	name := tc.Function.Name
	if len(calls) > 1 {
		return fmt.Sprintf("%s (+%d)", name, len(calls)-1)
	}
	return name
}

func estimateContextBreakdown(history []Message, skillsChars int, totalTokens int64) *ContextBreakdown {
	var toolsC, assistantC, skillsC, systemC, userC int64
	for _, m := range history {
		n := int64(len(m.Content))
		for _, tc := range m.ToolCalls {
			n += int64(len(tc.Function.Name) + len(tc.Function.Arguments))
		}
		switch m.Role {
		case "tool":
			toolsC += n
		case "assistant":
			assistantC += n
		case "system":
			if int64(skillsChars) > 0 && int64(skillsChars) < n {
				skillsC += int64(skillsChars)
				systemC += n - int64(skillsChars)
			} else {
				systemC += n
			}
		default:
			userC += n
		}
	}
	sumC := toolsC + assistantC + skillsC + systemC + userC
	if sumC <= 0 {
		return nil
	}
	if totalTokens <= 0 {
		totalTokens = sumC / 4
		if totalTokens < 1 {
			totalTokens = 1
		}
	}
	scale := func(c int64) int64 {
		if c <= 0 {
			return 0
		}
		v := (c * totalTokens) / sumC
		if v == 0 {
			v = 1
		}
		return v
	}
	return &ContextBreakdown{
		Tools:     scale(toolsC),
		Assistant: scale(assistantC),
		Skills:    scale(skillsC),
		System:    scale(systemC),
		User:      scale(userC),
	}
}
