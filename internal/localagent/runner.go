package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

func previousReadVisible(history []Message, output string) bool {
	header, _, ok := strings.Cut(output, "\n")
	if !ok || !strings.HasPrefix(header, "Showing lines ") {
		return false
	}
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		if m.Role == "tool" && m.Name == "read_file" && strings.HasPrefix(m.Content, header+"\n") {
			// A reply hint or pending task note is appended after the numbered
			// file lines. It doesn't change the evidence shown to the model.
			suffix, match := strings.CutPrefix(m.Content, output)
			return match && (suffix == "" || strings.HasPrefix(suffix, "\n\n[Kotel: ") || strings.HasPrefix(suffix, "\n\n[Note: "))
		}
	}
	return false
}

// A review can refer to an immediately preceding write instead of sending
// the whole file twice. Require the exact bytes from a fresh local read and
// an intact call/result pair in the active context, even after compaction.
func visibleWriteMatches(history []Message, readArgs, content string) bool {
	if content == "" {
		return false
	}
	var read struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(readArgs), &read) != nil || read.Path == "" {
		return false
	}
	// A batch of file reads can follow a batch of writes. Only refer back
	// to the nearest complete write batch. Never cross a different mutation.
	lower := max(0, len(history)-24)
	for end := len(history) - 1; end > lower; end-- {
		result := history[end]
		if result.Role != "tool" || result.Name == "read_file" {
			continue
		}
		if result.Name != "write_file" {
			return false
		}
		start := end - 1
		for start > lower && history[start].Role == "tool" {
			start--
		}
		prev := history[start]
		if prev.Role != "assistant" || len(prev.ToolCalls) != end-start {
			return false
		}
		matched := false
		seen := make(map[string]bool, len(prev.ToolCalls))
		budget := 128 << 10 // Bound JSON decoding when the model writes large files together.
		for n, call := range prev.ToolCalls {
			m := history[start+n+1]
			budget -= len(call.Function.Arguments)
			if budget < 0 || call.ID == "" || seen[call.ID] || call.ID != m.ToolCallID {
				return false
			}
			seen[call.ID] = true
			if call.Function.Name != "write_file" || m.Name != "write_file" || !strings.HasPrefix(m.Content, "wrote ") {
				return false
			}
			var in writeFileInput
			if json.Unmarshal([]byte(call.Function.Arguments), &in) != nil || in.Content == nil {
				return false
			}
			if in.Path == read.Path {
				matched = *in.Content == content
			}
		}
		return matched
	}
	return false
}

// Keep the last eight calls, enough to catch short alternating loops.
// A command from an earlier diagnostic phase cannot accumulate strikes.
// Interrupted calls remain guarded until an actual edit (D-567).
type recentCalls struct {
	keys [8]string
	next int
}

func (r *recentCalls) add(key string) int {
	r.keys[r.next] = key
	r.next = (r.next + 1) % len(r.keys)
	n := 0
	for _, prior := range r.keys {
		if prior == key {
			n++
		}
	}
	return n
}

func (r *recentCalls) forgetTools(names ...string) {
	for i, key := range r.keys {
		for _, name := range names {
			if strings.HasPrefix(key, name+"\x00") {
				r.keys[i] = ""
				break
			}
		}
	}
}

func (r *recentCalls) forget(key string) {
	for i, prior := range r.keys {
		if prior == key {
			r.keys[i] = ""
		}
	}
}

func callSignature(tc ToolCall) string {
	// A different wait or an ignored argument does not change the work.
	if tc.Function.Name == "run_command" {
		var in commandInput
		if json.Unmarshal([]byte(tc.Function.Arguments), &in) == nil {
			return commandKey(in)
		}
	}
	if tc.Function.Name == "write_file" {
		var in writeFileInput
		if json.Unmarshal([]byte(tc.Function.Arguments), &in) == nil && in.Content != nil {
			return fmt.Sprintf("write_file\x00%q%q", filepath.Clean(strings.TrimSpace(in.Path)), *in.Content)
		}
	}
	args := strings.TrimSpace(tc.Function.Arguments)
	var obj map[string]any
	decoder := json.NewDecoder(strings.NewReader(args))
	decoder.UseNumber()
	if decoder.Decode(&obj) == nil && obj != nil {
		if tc.Function.Name == "grep" || tc.Function.Name == "list_files" {
			if path, _ := obj["path"].(string); path == "" || path == "." {
				delete(obj, "path")
			}
		}
		if b, err := json.Marshal(obj); err == nil {
			args = string(b)
		}
	}
	return tc.Function.Name + "\x00" + args
}

func commandKey(in commandInput) string {
	return fmt.Sprintf("run_command\x00%q%q", in.Command, in.Stdin)
}

// Only use this for matching an interruption. A successful wrapper
// does not prove its child succeeded.
func interruptedCommand(command string) string {
	// A trailing status print can mask an interrupted child. Match only a
	// literal final command, never a status found in tool output.
	if runtime.GOOS != "windows" {
		for _, suffix := range []string{"\necho $?", "\necho EXIT=$?", "; echo $?", "; echo EXIT=$?"} {
			if cmd, ok := strings.CutSuffix(command, suffix); ok && cmd != "" && !strings.HasSuffix(cmd, "\\") {
				// A semicolon inside a comment or here-document may be data.
				if suffix[0] == ';' && strings.ContainsAny(cmd, "#\r\n") {
					break
				}
				return cmd
			}
		}
	}
	return command
}

// Interrupted commands also match a retry followed by a status print.
func replaySignature(tc ToolCall, signature string) string {
	if tc.Function.Name == "run_command" {
		var in commandInput
		if json.Unmarshal([]byte(tc.Function.Arguments), &in) == nil {
			in.Command = interruptedCommand(in.Command)
			return commandKey(in)
		}
	}
	return signature
}

// RunOptions configures one execution of Kotel's built-in local harness.
type TeamRun func(context.Context, TaskSnapshot, string, string, func(Event)) NativeReply

type RunOptions struct {
	TeamRun                     TeamRun
	BenchmarkImage              []byte
	BenchmarkAnswerFile         bool
	WaitSession                 func(context.Context) error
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

// Keep the read_task protocol intact. Only a fresh, unambiguous owner
// message can be presented outside its JSON envelope.
func (opts RunOptions) readPrompt(first bool) (string, error) {
	brief, err := opts.Sink.ReadTask(first)
	if err != nil {
		return "", err
	}
	return opts.formatPrompt(brief, first), nil
}

func (opts RunOptions) formatPrompt(brief string, first bool) string {
	if first && opts.OwnerChat && !opts.Messenger && !opts.Benchmark {
		if prompt, ok := initialOwnerPrompt(brief); ok {
			return prompt
		}
	}
	if h := opts.Snapshot.Agent.Harness; h != "" && h != "kotel" {
		return brief
	}
	if strings.TrimSpace(brief) == "" {
		return ""
	}
	return "The read_task result is already included below. Start with the requested work. Call read_task again only for missing information or newer instructions. Follow the latest owner_notes, follow_up or answer. A held_report is only a prior draft.\n" + brief
}

func initialOwnerPrompt(brief string) (string, bool) {
	var fields map[string]json.RawMessage
	var task, title string
	if json.Unmarshal([]byte(brief), &fields) != nil || string(fields["run"]) != "1" ||
		json.Unmarshal(fields["task"], &task) != nil || strings.TrimSpace(task) == "" {
		return "", false
	}
	for _, key := range []string{"owner_notes", "follow_up", "answer", "question", "held_report"} {
		if fields[key] != nil {
			return "", false
		}
	}
	// A generated title repeats the first line, sometimes truncated. Keep
	// distinct titles and all other task metadata.
	delete(fields, "task")
	if json.Unmarshal(fields["title"], &title) == nil {
		line, _, _ := strings.Cut(task, "\n")
		line = strings.TrimSpace(line)
		prefix, truncated := strings.CutSuffix(title, "…")
		if title == line || (truncated && prefix != "" && strings.HasPrefix(line, prefix)) {
			delete(fields, "title")
		}
	}
	meta, err := json.Marshal(fields)
	if err != nil {
		return "", false
	}
	return "Task context and project rules: " + string(meta) + "\n\nOwner request (follow the requested output format exactly):\n" + task, true
}

// Ordinary work has no automatic step cutoff. Keep explicit limits,
// including custom legacy presets. Benchmarks retain their frozen budgets.
func (opts RunOptions) stepLimit(profile EffortProfile) int {
	if opts.Benchmark || opts.Messenger {
		return profile.MaxSteps
	}
	a := opts.Snapshot.Agent
	if a.StepLimitSet {
		return a.MaxSteps
	}
	if a.MaxSteps > 0 {
		if a.MaxSteps == 50 {
			return 0
		}
		return a.MaxSteps
	}
	for _, pr := range opts.Snapshot.Endpoint.EffortPresets {
		if strings.EqualFold(strings.TrimSpace(pr.ID), NormalizeEffort(a.Effort)) && pr.MaxSteps > 0 && pr.MaxSteps != 50 {
			return pr.MaxSteps
		}
	}
	return 0
}

// Separate inherited execution policy from model inactivity. Honor custom
// presets and explicit task limits, including frozen benchmarks.
func (opts RunOptions) standardTimeouts() bool {
	if opts.Benchmark || opts.Messenger || opts.Snapshot.Agent.StepTimeoutS != 0 || opts.splitWorkspace() {
		return false
	}
	effort := NormalizeEffort(opts.Snapshot.Agent.Effort)
	for _, p := range opts.Snapshot.Endpoint.EffortPresets {
		if strings.EqualFold(strings.TrimSpace(p.ID), effort) && p.StepTimeoutS > 0 {
			return time.Duration(p.StepTimeoutS)*time.Second == ProfileForEffort(effort, 0, 0).StepTimeout
		}
	}
	return true
}

// Allow the broker's full modelStreamTimeout for a cold API response.
const apiResponseWait = 10 * time.Minute

func (opts RunOptions) modelClient() *OpenAIClient {
	c := NewOpenAIClient(opts.Snapshot.Endpoint)
	c.IdleTimeout = ResolveEffortProfile(opts.Snapshot).StepTimeout
	if c.apiRoute && opts.standardTimeouts() {
		c.StartTimeout = max(apiResponseWait, c.IdleTimeout)
	}
	return c
}

// RunResult summarizes the outcome of one harness run.
type RunResult struct {
	StreamTimedOut  bool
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
func (opts RunOptions) splitWorkspace() bool {
	ep := opts.Snapshot.Endpoint
	_, id, ok := ParseNetworkEndpointID(ep.ID)
	switch ep.Engine {
	case "codex", "cursor", "claude", "antigravity":
		return ok && ep.Mode == EndpointModeNetworkProxy && strings.HasPrefix(id, WorkspaceEndpoint(ep.Engine, ""))
	}
	return false
}

func (opts RunOptions) skillRoots() []string {
	if opts.splitWorkspace() {
		return nil
	}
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
	// Dataset trials submit a file. The endpoint edit probe has its own
	// instructions and still expects a text reply.
	if opts.Benchmark && opts.BenchmarkAnswerFile && !opts.Snapshot.Agent.ReadOnly {
		return `Solve the supplied exercise in this isolated workspace. Submit your answer by calling write_file with path "answer.json" and content containing the JSON object requested in the exercise. A text reply alone is not a submission. Use only the supplied data and files. There is no project to explore or test. Your first successful write ends this exercise. Submit the complete file in one call.`
	}
	editing := !opts.Benchmark && !opts.Snapshot.Agent.ReadOnly && !(opts.splitWorkspace() && !opts.FullAccess)
	if editing {
		b.WriteString("When editing an existing file, first read the relevant section when permitted, unless you already have it. If you need a known file, call read_file immediately and wait for its result before designing the solution. Make the smallest complete change. Verify using the successful edit. Reread only for missing evidence.\n")
	}
	if opts.OwnerChat {
		b.WriteString("You are a local coding agent replying directly to the owner inside Kotel. ")
		if opts.Sink != nil {
			b.WriteString("The current task brief includes the request and project rules. ")
		}
		b.WriteString("Use the available tools carefully and answer in the owner's language. For a simple lookup, call the relevant tool directly, then give the requested result. Omit tool-added line numbers when quoting file contents.")
	} else {
		b.WriteString("You are a local coding agent started by Kotel for one task in this project folder. ")
		if opts.Sink != nil {
			b.WriteString("Follow the current task brief and project rules. ")
		}
		if opts.Sink != nil && !opts.Benchmark {
			b.WriteString("Explore only the files you need. Finish with exactly one of report_answer, report, ask, or ask_owner, then stop. For verified exact-format or answer-only requests use report_answer, even after editing. Keep reports concise. Disclose unresolved failures. Do not repeat your report in chat.\n")
			b.WriteString(adapters.WorkerProjectRules)
		} else {
			b.WriteString("Explore only the files you need and read files before editing. ")
			if opts.Benchmark {
				b.WriteString("Return your final answer as text.")
			} else {
				b.WriteString("\n" + adapters.WorkerProtocolRules)
			}
		}
	}
	b.WriteString("\nFollow the requested output format exactly. Base your answer on tool results. For file changes, use the editing tools. Printing a tool call or file contents in the reply does not write a file. Task restrictions take precedence over default verification advice. Verify changes using only permitted checks before claiming success.")
	if opts.Sink != nil && !opts.Benchmark {
		if opts.OwnerChat {
			b.WriteString("\nDeliver the answer once. Reply directly in chat unless a report or attachments are required.")
		}
		if _, ok := opts.Sink.(taskNoteSink); ok {
			b.WriteString("\n" + tasknotes.Instructions)
		}
		if chat, ok := opts.Sink.(projectChatSink); ok && chat.HasProjectChat() && !opts.OwnerChat {
			b.WriteString("\n" + adapters.BuiltinProjectChatInstructions)
		}
		if opts.OwnerChat {
			b.WriteString("\nIf using report, give the complete answer in report.text without a second version in chat. For an answer-only request use just the text field and omit commentary, checks and other optional fields.")
		}
	}
	if !opts.Benchmark {
		b.WriteString("\n" + adapters.ProjectDocumentationInstruction)
		b.WriteString("\nUnless the user requests only the result, for multi-step work briefly tell the user what you are checking and share concrete findings as you go, in their language. Do not expose private reasoning. Prefer narrow searches. If a scan stops early, change the scope or method. A later user message can redirect the task.")
	}
	if editing {
		b.WriteString("\nFor calculations, bound loops and cross-check the result on a small case or by a different method. If checks disagree, isolate the first difference. When using a calculation tool for exact answers, have it print a single final line in the requested format after verification. Check it against the request and copy it exactly. Keep scratch work out of the answer.")
	}
	if opts.Snapshot.Agent.ReadOnly {
		b.WriteString("\nYou are running in strict read-only mode: do not attempt to modify files or run shell commands.")
	} else {
		if profile.RequireTests || !opts.OwnerChat {
			b.WriteString("\nAfter editing code, run relevant project tests when permitted and available.")
		}
		if profile.RequireDiffRev {
			b.WriteString("\nReview git diff after code changes when permitted and available.")
		}
		if profile.RequireTests || profile.RequireDiffRev {
			b.WriteString(" If tests or commands are prohibited, silently review the edit using available evidence. Never claim unperformed checks passed. Disclose unresolved failures.")
		}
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

const skippedToolResult = "Skipped because the current plan was interrupted."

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
	team := strings.HasPrefix(opts.Snapshot.Agent.ID, "team-project-")
	if team && (opts.TeamRun == nil || opts.FullAccess || opts.Benchmark || opts.Messenger) {
		return RunResult{}, errors.New("недоступен агент для проекта команды")
	}
	if client == nil && !team && !opts.nativeWorkspace() && !pairedHarnessLookup(opts) {
		transport := opts.modelClient()
		client = transport
		var err error
		model, err = transport.RuntimeModel(ctx, opts.Snapshot.Endpoint, model)
		if err != nil {
			emit(Event{Type: "failed", Failure: "provider_error", Text: err.Error()})
			return RunResult{SessionID: sessionID, Model: model, Failure: "provider_error"}, err
		}
	}
	if model == "" {
		return RunResult{Failure: "missing_model"}, errors.New("local agent model is required")
	}

	profile := ResolveEffortProfile(opts.Snapshot)
	profile.MaxSteps = opts.stepLimit(profile)
	journal, err := OpenJournal(opts.JournalPath)
	if err != nil {
		return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
	}

	emit(Event{Type: "session_init", SessionID: sessionID, Model: model})

	if opts.WaitSession != nil {
		if err := opts.WaitSession(ctx); err != nil {
			emit(Event{Type: "failed", Failure: "session_error", Text: err.Error()})
			return RunResult{SessionID: sessionID, Model: model, Failure: "session_error"}, err
		}
	}
	history, prevSteps, unresolved, err := journal.restore()
	if err != nil {
		emit(Event{Type: "failed", Failure: "journal_error", Text: err.Error()})
		return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
	}
	if unresolved != nil {
		msg := unresolved.Error()
		emit(Event{Type: "failed", Failure: "uncertain_tool_outcome", Text: msg})
		return RunResult{SessionID: sessionID, Model: model, Failure: "uncertain_tool_outcome"}, unresolved
	}

	if team || opts.nativeWorkspace() {
		return runNativeWorkspace(ctx, opts, journal, history, sessionID, model, emit)
	}
	if !opts.Benchmark && IsDustModel(opts.Snapshot.EffectiveModel()) {
		return runDust(ctx, opts, client, journal, prevSteps, sessionID, model, emit)
	}
	if h := opts.Snapshot.Agent.Harness; h != "" && h != "kotel" {
		return runExternalHarness(ctx, opts, journal, history, prevSteps, sessionID, model, emit)
	}
	toolbox := NewToolbox(opts.Workspace, opts.Snapshot.Agent.ReadOnly, opts.FullAccess, opts.Messenger, opts.Sink, profile.StepTimeout)
	toolbox.outputs.spillDir = journal.spillDirectory()
	defer toolbox.outputs.close()
	steer, _ := opts.Sink.(steerSink)
	if steer != nil && !opts.Messenger && !opts.Benchmark {
		toolbox.steerPending = steer.SteerPending
	}
	if opts.standardTimeouts() {
		toolbox.commandLimit = 0
	}
	toolbox.splitWorkspace = opts.splitWorkspace()
	toolbox.ExtraReadRoots = opts.skillRoots()
	skillsBlock := skillPrompt(toolbox.ExtraReadRoots)
	toolbox.dataset = opts.Benchmark && opts.BenchmarkAnswerFile && !opts.Messenger
	needsSubmission := toolbox.dataset && !toolbox.ReadOnly
	// A plain response cannot submit a dataset file. Require a native call
	// without forcing a write before the model has read any supplied inputs.
	toolChoice := ""
	if ep := opts.Snapshot.Endpoint; needsSubmission && ep.Mode == EndpointModeManaged && ep.Engine == EngineLlamaCpp && !ep.AllowTextToolCalls {
		toolChoice = "required"
	}
	needsDisposition := opts.Sink != nil && !opts.OwnerChat && !opts.Benchmark && !opts.Messenger
	toolbox.allowReportAnswer = needsDisposition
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
	if initialUser == "" && opts.Sink != nil && !opts.Messenger && !opts.Benchmark {
		// A resumed model may otherwise answer its previous turn before it
		// calls read_task. Resolve the current brief with the same receipt.
		brief, err := opts.Sink.ReadTask(len(history) == 1)
		if err != nil {
			emit(Event{Type: "failed", Failure: "read_task", Text: err.Error()})
			return RunResult{SessionID: sessionID, Model: model, Failure: "read_task"}, err
		}
		if nativeReadCheck != nil && opts.OwnerChat && len(history) == 1 {
			if result, handled, e := nativeReadCheck(ctx, opts, journal, sessionID, model, brief, emit); handled {
				if e != nil {
					result.Failure = "project_check"
					emit(Event{Type: "failed", Failure: result.Failure, Text: e.Error()})
				}
				return result, e
			}
		}
		initialUser = opts.formatPrompt(brief, len(history) == 1)
	}
	if initialUser == "" {
		initialUser = "Begin by calling read_task."
	}
	userMsg := Message{Role: "user", Content: initialUser}
	if err := journal.AppendMessage(userMsg); err != nil {
		return RunResult{SessionID: sessionID, Model: model, Failure: "journal_error"}, err
	}
	history = append(history, userMsg)

	var reads fileReadView
	var totalUsage UsageMetrics
	var finalText string
	var lastPromptTokens int64
	metrics := newSessionMetrics(prevSteps)
	// Auxiliary inferences consume tokens but do not grant more tool steps.
	recordUsage := func(usage UsageMetrics, action string, runSteps int, entries ...JournalEntry) error {
		totalUsage.Add(usage)
		step, snapshot := metrics.observe(usage, action, reads.project(history), len(skillsBlock), opts.Snapshot.Endpoint.ContextWindow)
		snapshot.RunSteps, snapshot.StepLimit = runSteps, profile.MaxSteps
		if len(entries) == 0 {
			// No completed message entered the context.
			snapshot.ContextUsed, snapshot.ContextCapacity, snapshot.Breakdown = 0, 0, nil
		}
		batch := append([]JournalEntry{{Kind: "step_telemetry", StepTelemetry: &step}}, entries...)
		if err := journal.append(batch...); err != nil {
			return err
		}
		emit(Event{Type: "usage", Model: model, Usage: &usage, Telemetry: snapshot})
		return nil
	}
	recordInterrupted := func(u UsageMetrics, steps int) error {
		if u.PromptTokens <= 0 && u.CompletionTokens <= 0 {
			return nil
		}
		return recordUsage(u, interruptedRequest, steps)
	}
	var failures toolFailureStreak
	repeatRejects := 0
	blockedRepeats := 0
	var calls recentCalls
	replayBlocks := make(map[string]string)
	loopBreakReason, blockedTool := "", ""
	compactions := 0
	stepsUsed := 0
	reviewer := newReviewTracker(opts, profile)
	protectDrafts := reviewer.enabled && opts.OwnerChat && !opts.Benchmark && !opts.Messenger
	if protectDrafts {
		toolbox.savedDrafts = make(map[string]*reviewRead)
	}
	correctionHintSent := false
	replyRequest := initialUser
	if reviewer.enabled && !reviewer.answerFile {
		toolbox.requestedCalls = requestedCalls(initialUser)
	}
	initialProgress := commandProgress{workerReport: toolbox.allowReportAnswer}
	progress := initialProgress
	failed := func(steps int, failure string, err error) (RunResult, error) {
		emit(Event{Type: "failed", Failure: failure, Text: err.Error()})
		return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, Steps: steps, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: failure}, err
	}
	journalFailure := func(steps int, err error) (RunResult, error) {
		return failed(steps, "journal_error", err)
	}

	var images, chatPictures [][]byte
	if len(opts.BenchmarkImage) > 0 {
		images = [][]byte{opts.BenchmarkImage}
	}
	var steering []string
	var ownerUpdate string
	updateCompacted := false
stepLoop:
	for step := 1; profile.MaxSteps == 0 || step <= profile.MaxSteps; step++ {
		stepsUsed = step
		if ctx.Err() != nil {
			return failed(step-1, "cancelled", ctx.Err())
		}

		// Compact older middle steps if approaching the endpoint's context window,
		// preserving the deterministic system prefix and recent tool pairs.
		if len(steering) == 0 && ShouldCompact(reads.project(history), lastPromptTokens, opts.Snapshot.Endpoint.ContextWindow) {
			compacted, summary, ok, usage := compactHistory(ctx, client, model, history, DefaultCompactionKeepTail, ownerUpdate)
			if ok {
				toolbox.outputs.remindAfterCompaction(&compacted[compactRecapIndex])
				var err error
				if usage != nil {
					err = recordUsage(*usage, "Сжатие истории", step-1, JournalEntry{Kind: "compaction", Messages: compacted})
				} else {
					err = journal.RecordCompaction(compacted)
				}
				if err != nil {
					return journalFailure(step-1, err)
				}
				history = compacted
				reads = fileReadView{}
				calls.forgetTools("read_file")
				updateCompacted = ownerUpdate != "" && len(ownerUpdate) <= maxOwnerUpdateBytes
				compactions++
				lastPromptTokens = 0
				emit(Event{Type: "compaction", Model: model, Text: summary})
			}
		}

		// Claim only explicit send-now requests. Never consume the ordinary queue.
		if toolbox.steerPending != nil && toolbox.steerPending() {
			for n := 0; n < 8; n++ {
				id, text, err := steer.ClaimSteerNote()
				if err != nil {
					return journalFailure(step-1, err)
				}
				if id == "" {
					break
				}
				msg := Message{Role: "user", Content: text}
				if err := journal.AppendMessage(msg); err != nil {
					return journalFailure(step-1, err)
				}
				history = append(history, msg)
				steering = append(steering, id)
				if opts.OwnerChat {
					ownerUpdate = text
					updateCompacted = false
				}
			}
			if len(steering) > 0 {
				replyRequest, reviewer.deliveryHint, toolbox.reviewFiles = "", "", nil
				calls = recentCalls{}
				progress = initialProgress
				failures = toolFailureStreak{}
				blockedRepeats, repeatRejects = 0, 0
			}
		}
		var interrupt func() bool
		if profile.MaxSteps == 0 || step < profile.MaxSteps {
			interrupt = toolbox.steerPending
		}
		thinkingOpen := false
		turnRes, err := redirectableChat(ctx, client, ChatRequest{
			Model:    model,
			Messages: reads.project(history), Images: images, ChatPictures: chatPictures,
			ToolChoice:      toolChoice,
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
		}, interrupt)
		if thinkingOpen {
			emit(Event{Type: "thinking_end", Title: fmt.Sprintf("step-%d", step)})
		}
		if errors.Is(err, errRedirect) {
			continue
		}
		chatPictures = nil
		if err != nil {
			if usageErr := recordInterrupted(turnRes.Usage, step); usageErr != nil {
				return journalFailure(step, usageErr)
			}
			failure := "provider_error"
			if ctx.Err() != nil {
				failure = "cancelled"
			}
			result, err := failed(step, failure, err)
			result.StreamTimedOut = turnRes.interruptedStream && errors.Is(ctx.Err(), context.DeadlineExceeded)
			return result, err
		}

		lastPromptTokens = turnRes.Usage.PromptTokens

		parsed := ParseAssistantOutput(
			turnRes.Text,
			turnRes.Reasoning,
			turnRes.ToolCalls,
			known,
			opts.Snapshot.Endpoint.AllowTextToolCalls,
		)

		assistantMsg := Message{
			Role:      "assistant",
			Content:   parsed.Text,
			ToolCalls: parsed.ToolCalls,
		}
		if err := recordUsage(turnRes.Usage, summarizeStepAction(parsed.ToolCalls), step, JournalEntry{Kind: "message", Message: &assistantMsg}); err != nil {
			return journalFailure(step, err)
		}
		history = append(history, assistantMsg)
		for _, id := range steering {
			if err := steer.ConfirmSteerNote(id); err != nil {
				return journalFailure(step, err)
			}
		}
		steering = nil
		redirect := func() bool { return interrupt != nil && interrupt() }

		if parsed.Text != "" {
			finalText = parsed.Text
		}

		if len(parsed.ToolCalls) == 0 {
			blockedRepeats = 0
			if redirect() {
				continue
			}
			if len(parsed.Rejected) > 0 {
				repeatRejects++
				if repeatRejects >= 3 {
					loopBreakReason = "repeated_rejected_tool_calls"
					break stepLoop
				}
				note := "Your previous tool call was rejected (" + strings.Join(parsed.Rejected, "; ") + "). Use only allowed tools with valid JSON arguments."
				errMsg := Message{Role: "user", Content: note}
				if err := journal.AppendMessage(errMsg); err != nil {
					return journalFailure(stepsUsed, err)
				}
				history = append(history, errMsg)
				continue
			}
			repeatRejects = 0
			if reviewer.enabled && opts.OwnerChat && !opts.Benchmark && !opts.Messenger {
				reviewer.deliveryHint = reviewer.replyHint(replyRequest, parsed.Text)
			}
			reminder, review := reviewer.needsAnotherStep(step, profile.MaxSteps)
			if needsSubmission && (profile.MaxSteps == 0 || step < profile.MaxSteps) && strings.TrimSpace(parsed.Text) != "" {
				// A completed text turn is a known outcome. Remind once, within
				// the same budget, without inspecting or grading its content.
				needsSubmission = false
				reminder = "No file was written. Call write_file now with path answer.json and the complete JSON object as the content string."
				review = true
			}
			// A coordinator cannot receive a plain assistant message as a report.
			// Ask once before the first delivery attempt, within the same budget.
			if needsDisposition && review {
				reminder += " " + workerDeliveryHint
			} else if needsDisposition && (profile.MaxSteps == 0 || step < profile.MaxSteps) && strings.TrimSpace(parsed.Text) != "" {
				needsDisposition = false
				reminder = "Your plain reply was not delivered. Use ask or ask_owner if blocked. " + workerDeliveryHint
				review = true
			}
			if review {
				// A read of one edited file cannot authorize replacing the
				// others. Keep targeted edits available during review.
				if protectDrafts && (len(reviewer.editedFiles) > 1 || reviewer.deliveryHint != "" && reviewer.deliveryHint != conditionalReply) {
					toolbox.reviewFiles = make(map[string]*reviewRead, len(reviewer.editedFiles))
					for path := range reviewer.editedFiles {
						if target, err := toolbox.resolvePath(path); err == nil {
							toolbox.reviewFiles[target] = toolbox.savedDrafts[target]
						}
					}
				}
				emit(Event{Type: "self_review", Model: model, Text: reminder})
				// A stale draft can outweigh a correction in a long multi-file
				// review. Keep all conditions together, out of the public event.
				// Failure instructions must retain the last word.
				if len(reviewer.editedFiles) > 1 && !reviewer.timedOutCheck && !reviewer.unknownExit && len(reviewer.failedChecks) == 0 {
					changed := toolbox.changedDrafts()
					if len(changed) > 0 {
						reminder += "\n\nChanged since your last write: " + strings.Join(changed, ", ") + ". Where permitted, re-read these files first and check their dependencies. Preserve valid changes. Correct only verified errors."
					}
					if updateCompacted || len(changed) > 0 && ownerUpdate != "" && len(ownerUpdate) <= maxOwnerUpdateBytes {
						reminder += "\n\nLatest owner update (apply its conditions; do not infer success):\n" + ownerUpdate
					}
				}
				remMsg := Message{Role: "user", Content: reminder}
				if err := journal.AppendMessage(remMsg); err != nil {
					return journalFailure(stepsUsed, err)
				}
				history = append(history, remMsg)
				continue
			}
			// Never substitute a previous tool preamble for a missing answer.
			if strings.TrimSpace(parsed.Text) == "" {
				msg := "модель не вернула итоговый ответ"
				return failed(step, "empty_answer", errors.New(msg))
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
		// The model sees all results of one batch together. Count a single
		// strike until it has actually seen the feedback and can change plans.
		blockedThisTurn, executedThisTurn := false, false
		for _, tc := range parsed.ToolCalls {
			if ctx.Err() != nil {
				return failed(step, "cancelled", ctx.Err())
			}

			// Guard against identical non-terminal tool calls looping indefinitely
			// when the workspace has not changed between calls.
			if redirect() {
				// Keep the provider history paired even when a correction supersedes
				// the remaining calls, including writes and terminal reports.
				msg := Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name, Content: skippedToolResult}
				if err := journal.AppendMessage(msg); err != nil {
					return journalFailure(step, err)
				}
				history = append(history, msg)
				continue
			}
			callSig := callSignature(tc)
			count := 0
			isReport := tc.Function.Name == "report" || tc.Function.Name == "report_answer"
			isTerminalCall := isReport || tc.Function.Name == "ask" || tc.Function.Name == "ask_owner"
			if !isTerminalCall {
				count = calls.add(callSig)
				var blockMsg string
				if len(replayBlocks) > 0 {
					blockMsg = replayBlocks[replaySignature(tc, callSig)]
				}
				if count >= 3 || blockMsg != "" {
					blockedThisTurn = true
					blockedTool = ""
					switch tc.Function.Name {
					case "run_command", "read_task", tasknotes.Tool, "list_files", "grep", "read_file", "edit_file", "write_file":
						blockedTool = tc.Function.Name
					}
					if blockMsg == "" {
						blockMsg = fmt.Sprintf("Duplicate tool call blocked: you already called %s with these arguments. Review the previous results and use a different approach if needed.", tc.Function.Name)
					}
					if toolbox.allowReportAnswer {
						blockMsg += " If blocked, ask for guidance. If verified, deliver your report. Another fully blocked turn may stop the run."
					}
					toolMsg := Message{
						Role:       "tool",
						ToolCallID: tc.ID,
						Name:       tc.Function.Name,
						Content:    blockMsg,
					}
					if err := journal.AppendMessage(toolMsg); err != nil {
						return journalFailure(step, err)
					}
					history = append(history, toolMsg)
					continue
				}
			}

			// Apply the same review rule to terminal reports and direct answers.
			if isReport {
				if reminder, ok := reviewer.needsAnotherStep(step, profile.MaxSteps); ok {
					executedThisTurn = true
					if toolbox.allowReportAnswer {
						reminder += " " + workerDeliveryHint
					}
					emit(Event{Type: "self_review", Model: model, Text: reminder})
					toolMsg := Message{
						Role:       "tool",
						ToolCallID: tc.ID,
						Name:       tc.Function.Name,
						Content:    reminder,
					}
					if err := journal.AppendMessage(toolMsg); err != nil {
						return journalFailure(step, err)
					}
					history = append(history, toolMsg)
					continue
				}
			}

			mutating := IsMutating(tc.Function.Name)
			if mutating {
				if err := journal.RecordIntent(tc.ID, tc.Function.Name, tc.Function.Arguments); err != nil {
					return journalFailure(step, err)
				}
			}

			var command string
			if !isKotelOp(tc.Function.Name) {
				command = adapters.LocalCommandText(tc.Function.Name, tc.Function.Arguments)
				emit(Event{Type: "command_start", Title: tc.ID, Text: command})
			}

			toolbox.onProgress = func(detail string) {
				emit(Event{Type: "command_progress", Title: tc.ID, Text: command, Description: detail})
			}
			if isTerminalCall {
				// A failed delivery may have an uncertain outcome. Never prompt a retry.
				needsDisposition = false
			}
			outcome := toolbox.Execute(ctx, tc)
			executedThisTurn = true
			if tc.Function.Name != "read_task" && !outcome.IsError && !outcome.unchanged {
				calls.forgetTools("read_task")
			}
			if outcome.invalidDraft && toolbox.allowReportAnswer {
				needsDisposition = true
				outcome.Output += " No report was sent. Correct or omit optional fields and call report again."
			}
			if tc.Function.Name == "read_file" && reviewer.remindersSent > 0 && !outcome.IsError && visibleWriteMatches(history, tc.Function.Arguments, outcome.fullRead) {
				header, _, _ := strings.Cut(outcome.Output, "\n")
				outcome.Output = header + "\nThe entire file matches write_file above byte for byte. Use that content. "
				// Matching bytes confirm the write, not correctness. Retain the
				// concrete check before repeating the requested acknowledgement.
				if reviewer.deliveryHint != "" && reviewer.deliveryHint != conditionalReply && len(reviewer.editedFiles) == 1 {
					outcome.Output += reviewer.reviewHint
				}
				outcome.Output += "Preserve working code. If you verified a mismatch, use edit_file on just the failing lines. Otherwise finish without rewriting."
			} else if tc.Function.Name == "read_file" && count == 2 && !outcome.IsError {
				// The real read still runs: shell commands and other editors
				// can change a file without a harness edit event.
				if !previousReadVisible(history, outcome.Output) {
					calls.forget(callSig)
					count = calls.add(callSig)
				}
			}
			if toolbox.dataset && tc.Function.Name == "write_file" && !outcome.IsError {
				// The isolated tool accepts only answer.json. The verifier owns
				// grading. Do not request another turn to acknowledge the file
				// or expose an earlier draft as the final answer.
				outcome.Terminal = true
				finalText = ""
			}
			switch {
			case strings.HasPrefix(outcome.Detail, "local:timeout:"):
				replayBlocks[callSig] = "This scan already timed out. Narrow the search path or choose another method."
			case outcome.commandTimedOut():
				replayBlocks[replaySignature(tc, callSig)] = "This command already timed out. Check its effects and choose a bounded alternative."
			case outcome.commandExitUnknown():
				replayBlocks[replaySignature(tc, callSig)] = "The previous command has no confirmed exit code. Check for partial effects and use a different bounded check."
			}
			reviewer.ObserveTool(tc.Function.Name, tc.Function.Arguments, outcome)

			// Even failed commands can change files. Allow fresh observations
			// without resetting command limits or retrying a timed-out scan.
			if tc.Function.Name == "run_command" && (strings.HasPrefix(outcome.Detail, "local:exec:") || outcome.commandTimedOut()) {
				calls.forgetTools("read_file", "list_files", "grep")
			}
			// Clear duplicate-call history only after an actual file change so
			// subsequent reads/tests reflect the updated workspace.
			if mutating && tc.Function.Name != "run_command" && !outcome.IsError && !outcome.unchanged {
				calls = recentCalls{}
				clear(replayBlocks)
				progress = initialProgress
				blockedRepeats = 0
				blockedThisTurn = false
			}

			toolMsg := Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    outcome.Output,
			}
			if tc.Function.Name == adapters.ProjectChatTool && outcome.image != nil {
				chatPictures = append(chatPictures, outcome.image.Data)
				toolMsg.Content = "The requested project chat image is attached for this turn."
			}
			if tc.Function.Name == "read_task" {
				ownerUpdate = ""
				updateCompacted = false
				replyRequest, reviewer.deliveryHint, toolbox.reviewFiles = "", "", nil
			} else if outcome.IsError || tc.Function.Name == "run_command" {
				reviewer.deliveryHint = ""
			} else if reviewer.deliveryHint == conditionalReply && tc.Function.Name == "read_file" {
				toolMsg.Content += "\n\n[Kotel: File read succeeded. Check its contents against the task. When done, copy only the exact reply for the actual outcome from the user's request. No review notes.]"
			} else if reviewer.deliveryHint != "" && (tc.Function.Name == "read_file" || tc.Function.Name == "edit_file" || tc.Function.Name == "write_file") {
				hint := reviewer.deliveryHint
				if !correctionHintSent && hint != conditionalReply && len(reviewer.editedFiles) == 1 &&
					!outcome.unchanged && tc.Function.Name != "read_file" {
					hint = "Before undoing this edit, check a concrete case where the previous version works and this one fails. " + hint
					correctionHintSent = true
				}
				toolMsg.Content += "\n\n[Kotel: " + hint + "]"
			}
			if !isTerminalCall && !outcome.Terminal && count == 2 {
				toolMsg.Content += "\n\n[Note: You already ran this exact tool call. Do not repeat it again; use the information you already have or finish your answer.]"
			}

			if !isKotelOp(tc.Function.Name) && !outcome.Terminal {
				if tc.Function.Name != adapters.ProjectChatTool && toolbox.projectChatPending(ctx) {
					toolMsg.Content += "\n\n" + adapters.ProjectChatPendingHint
				}
				calls.forgetTools(tasknotes.Tool)
				if toolbox.taskNotesPending() {
					toolMsg.Content += "\n\n" + tasknotes.PendingHint
				}
			}

			newFailure := failures.observe(step, tc.Function.Name, outcome)
			// Keep the observed result intact for the journal, error detection
			// and review. Only the model gets the progress reminder.
			if tc.Function.Name == "run_command" && !opts.Benchmark && !outcome.Terminal {
				if hint := progress.reminder(step, profile, outcome, newFailure, failures.turns); hint != "" {
					toolMsg.Content += "\n\n[Kotel: " + hint + "]"
				}
			}
			// Publish command completion only after its message is replayable.
			// The pre-execution intent still has its own durable write.
			if mutating {
				result := JournalEntry{Kind: "tool_result", CallID: tc.ID, Tool: tc.Function.Name, Output: outcome.Output}
				if outcome.IsError {
					result.Err = outcome.Output
				}
				if err := journal.append(result, JournalEntry{Kind: "message", Message: &toolMsg}); err != nil {
					return journalFailure(step, err)
				}
			} else if err := journal.AppendMessage(toolMsg); err != nil {
				return journalFailure(step, err)
			}
			history = append(history, toolMsg)

			if command != "" {
				end := Event{Type: "command_end", Title: tc.ID, Text: command, Description: outcome.Detail}
				if outcome.IsError {
					end.Text = "failed"
					if end.Description == "" {
						end.Description = command
					}
				}
				emit(end)
			}

			if outcome.Terminal {
				// A report-only turn has no assistant text. Keep its accepted
				// body as the final answer instead of an earlier progress note.
				if outcome.reportText != "" && strings.TrimSpace(parsed.Text) == "" {
					finalText = outcome.reportText
				}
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

			if outcome.IsError && failures.turns >= profile.MaxRepeats {
				msg := fmt.Sprintf("stopped after %d identical tool errors (%s)", failures.turns, tc.Function.Name)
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
		}
		// A batch with a usable result is progress. Process every call,
		// including a report after a duplicate, before deciding to stop.
		if blockedThisTurn && !executedThisTurn {
			blockedRepeats++
			if blockedRepeats >= 2 {
				loopBreakReason = "repeated_tool_calls"
				break
			}
		} else {
			blockedRepeats = 0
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
		return failed(stepsUsed, failure, errors.New(msg))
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
		if err := journal.AppendMessage(wrapMsg); err != nil {
			return journalFailure(stepsUsed, err)
		}
		history = append(history, wrapMsg)

		thinkingOpen := false
		turnRes, sumErr := client.StreamChat(ctx, ChatRequest{
			Model:           model,
			Messages:        reads.project(history),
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
			parsed := ParseAssistantOutput(turnRes.Text, turnRes.Reasoning, nil, nil, false)
			summary := strings.TrimSpace(parsed.Text)
			if summary == "" {
				summary = strings.TrimSpace(finalText)
			}
			limitNote := fmt.Sprintf("Достигнут лимит шагов (%d).", profile.MaxSteps)
			if loopBreakReason != "" {
				limitNote = "Остановлено из-за повтора одинаковых вызовов инструментов."
				if loopBreakReason == "repeated_rejected_tool_calls" {
					limitNote = "Модель повторила недопустимые вызовы инструментов."
				} else if blockedTool != "" {
					limitNote += " Последний заблокированный инструмент — " + blockedTool + "."
				}
			}
			if summary != "" {
				summary = summary + "\n\n" + limitNote
			} else {
				summary = limitNote
			}
			if err := recordUsage(turnRes.Usage, "Итог без инструментов", stepsUsed, JournalEntry{Kind: "message", Message: &Message{Role: "assistant", Content: summary}}); err != nil {
				return journalFailure(stepsUsed, err)
			}
			// A partial summary is useful to a coordinator but cannot stand
			// in for a verified report. Preserve the stop reason separately.
			if opts.Sink != nil && !opts.OwnerChat {
				reason := "max_steps"
				if loopBreakReason != "" {
					reason = "loop_detected"
				}
				emit(Event{Type: "text", Text: summary})
				emit(Event{Type: "failed", Model: model, Failure: reason, Usage: &totalUsage})
				return RunResult{SessionID: sessionID, Model: model, Usage: totalUsage, FinalText: summary, Steps: stepsUsed, Compactions: compactions, ReviewReminders: reviewer.remindersSent, Failure: reason}, errors.New(limitNote)
			}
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
		} else if usageErr := recordInterrupted(turnRes.Usage, stepsUsed); usageErr != nil {
			return journalFailure(stepsUsed, usageErr)
		}
	}

	failure, msg := "max_steps", fmt.Sprintf("reached step limit (%d steps)", profile.MaxSteps)
	if loopBreakReason != "" {
		failure, msg = "loop_detected", "stopped after repeated tool calls"
	}
	if ctx.Err() != nil {
		failure, msg = "cancelled", ctx.Err().Error()
	}
	emit(Event{Type: "failed", Failure: failure, Text: msg, Usage: &totalUsage})
	return RunResult{
		SessionID:       sessionID,
		Model:           model,
		Usage:           totalUsage,
		Steps:           stepsUsed,
		Compactions:     compactions,
		ReviewReminders: reviewer.remindersSent,
		Failure:         failure,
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
