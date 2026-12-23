package localagent

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
)

// reviewTracker monitors file edits and verification commands during a run so
// the configured checks can prompt a bounded self-review before
// completing or calling report.
type reviewTracker struct {
	enabled        bool
	answerFile     bool
	requireTests   bool
	requireDiffRev bool
	maxReminders   int
	remindersSent  int
	editedFiles    map[string]struct{}
	dirtySinceEdit bool
	ranCheckAfter  bool
	timedOutCheck  bool
	unknownExit    bool
	failedChecks   map[[32]byte]struct{}
	ranDiffAfter   bool
	lastReminder   string
	deliveryHint   string
	reviewHint     string
}

func newReviewTracker(opts RunOptions, profile EffortProfile) *reviewTracker {
	enabled := !opts.Messenger && !opts.Snapshot.Agent.ReadOnly && (profile.RequireTests || profile.RequireDiffRev)
	maxReminders := 0
	if profile.RequireDiffRev {
		maxReminders = 2
	} else if profile.RequireTests {
		maxReminders = 1
	}
	return &reviewTracker{
		enabled:        enabled,
		answerFile:     opts.Benchmark && opts.BenchmarkAnswerFile,
		requireTests:   profile.RequireTests,
		requireDiffRev: profile.RequireDiffRev,
		maxReminders:   maxReminders,
		editedFiles:    make(map[string]struct{}),
	}
}

// ObserveTool records the effect of an executed tool call.
func (r *reviewTracker) ObserveTool(name, rawArgs string, outcome ToolOutcome) {
	if r == nil || !r.enabled || outcome.unchanged || (outcome.IsError && name != "run_command") {
		return
	}
	switch name {
	case "edit_file", "write_file":
		var a struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &a)
		path := strings.TrimSpace(a.Path)
		// The independent grader verifies the submission. Only edits to
		// actual project files need a diff or project test reminder.
		if r.answerFile && (path == "answer.json" || path == "./answer.json") {
			return
		}
		if path == "" {
			path = "(edited file)"
		}
		r.editedFiles[path] = struct{}{}
		r.reviewHint = outcome.reviewHint
		r.dirtySinceEdit = true
		r.ranCheckAfter = false
		r.timedOutCheck = false
		r.unknownExit = false
		clear(r.failedChecks)
		r.lastReminder = ""
		r.ranDiffAfter = false
	case "run_command":
		r.reviewHint = ""
		if !r.dirtySinceEdit {
			return
		}
		var a struct {
			Stdin   string `json:"stdin"`
			Command string `json:"command"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &a)
		var check, executed, diff bool
		var commands []string
		timedOut := outcome.IsError && outcome.commandTimedOut()
		unknownExit := outcome.commandExitUnknown()
		if timedOut || unknownExit {
			commands = reviewSuccessChain(interruptedCommand(a.Command))
		} else if outcome.IsError {
			// Keep existing failure identities even for compound commands.
			commands = strings.Split(a.Command, "&&")
		} else {
			commands = reviewSuccessChain(a.Command)
		}
		for _, command := range commands {
			exe, args := reviewWords(command)
			c, d := reviewEntry(exe, args)
			check, diff = check || c, diff || d
			executed = executed || (c && !outcome.IsError && !checkPreview(exe, args))
		}
		// A passing lint cannot clear a failed test. Keep only the identity
		// of each failed check since the last edit. Never replay a command.
		if r.requireTests && check {
			// No exit code is known. A different passing check cannot settle
			// an interruption, and repeating the command is blocked until an edit.
			if timedOut || unknownExit {
				r.timedOutCheck = r.timedOutCheck || timedOut
				r.unknownExit = r.unknownExit || unknownExit
				return
			}
			key := sha256.Sum256([]byte(strings.TrimSpace(a.Command) + "\x00" + a.Stdin))
			if outcome.IsError {
				if outcome.failedCommandExit() {
					if r.failedChecks == nil {
						r.failedChecks = make(map[[32]byte]struct{})
					}
					r.failedChecks[key] = struct{}{}
				}
				return
			}
			delete(r.failedChecks, key)
			r.ranCheckAfter = r.ranCheckAfter || executed
		}
		if !outcome.IsError && diff {
			r.ranDiffAfter = true
		}
	}
}

// Only reinforce a short, explicit final acknowledgement that the owner
// requested and the model already proposed. Never generate the reply here.
var acknowledgement = regexp.MustCompile(`(?i)(?:^|[.!?\n])\s*(?:(?:after saving,|после сохранения)\s+)?(?:reply (?:exactly|only)|ответь (?:только|ровно))\s+([\pL\pN_-]{1,48})[.!]?$`)

// A separate reply for a blocked or unsuccessful task takes precedence.
// With competing instructions leave all alternatives in the user's words.
var replyDirective = regexp.MustCompile(`(?i)(?:^|[^\pL\pN_])(?:reply|respond|answer|ответь|(?:верни|напиши)\s+(?:только|ровно))\s+`)

const conditionalReply = "Verify each prerequisite for success against tool results now. Inspect any required input you have not checked, if permitted. If a prerequisite is missing or unverified, do not claim success. Follow the user's exact reply for the actual outcome."

func (r *reviewTracker) replyHint(request, draft string) string {
	if r.timedOutCheck || r.unknownExit || len(r.failedChecks) != 0 {
		return ""
	}
	m := acknowledgement.FindStringSubmatch(request)
	if m == nil || m[1] != strings.TrimSpace(draft) {
		return ""
	}
	if len(replyDirective.FindAllStringIndex(request, 2)) > 1 {
		return conditionalReply
	}
	return fmt.Sprintf("If blocked, report the problem. Once complete, even after edits, reply only with %q without quotes or commentary.", m[1])
}

func (r *reviewTracker) needsAnotherStep(step, limit int) (string, bool) {
	if limit > 0 && step >= limit {
		return "", false
	}
	return r.NeedsVerification()
}

// A paired insertion and removal is a reason to check membership, not
// evidence of a defect. Keep only line numbers, never source text.
// Match standalone calls and simple list comprehensions on one line.
// Groups are the target name, the method or the filter's input name.
var collectionMutation = regexp.MustCompile(`(?m)^[ \t]*([A-Za-z_][A-Za-z_0-9]{0,79})` +
	`(?:\.(append|pop|popleft|remove)\(` +
	`|[ \t]*=[ \t]*\[[^\n\]]{1,100}\bfor[ \t]+\w+[ \t]+in[ \t]+([A-Za-z_][A-Za-z_0-9]{0,79})[ \t]+if\b)`)

// A prepended element can move a position stored next to the sequence.
// Restrict the hint to simple tuple/list prefixes and a sibling value.
var sequencePrefix = regexp.MustCompile(`(?m)^[ \t]*[^#\n]*?(?:^|[ \t=(,])(?:\(\w+,[ \t]*\)|\[\w+\])[ \t]*\+[ \t]*\w+(?:\[\w+\])?[ \t]*,`)

func editReview(path, content string) string {
	if len(content) > 64<<10 || !strings.HasSuffix(path, ".py") {
		return ""
	}
	if hint := pythonStateReview(content); hint != "" {
		return hint
	}
	if strings.Contains(content, ".append(") {
		if hint := collectionReview(content); hint != "" {
			return hint
		}
	}
	if strings.Contains(content, "+") {
		if loc := sequencePrefix.FindStringIndex(content); loc != nil {
			line := 1 + strings.Count(content[:loc[0]], "\n")
			return fmt.Sprintf("Check terminal validity first. Is the action required or optional? Test skipping it and saving it for later as independent alternatives. At line %d, is the position relative or absolute after prepending? ", line)
		}
	}
	return ""
}

func collectionReview(content string) string {
	added := make(map[string]int)
	for _, m := range collectionMutation.FindAllStringSubmatchIndex(content, 64) {
		name := content[m[2]:m[3]]
		if m[4] >= 0 && content[m[4]:m[5]] == "append" {
			added[name] = m[0]
			continue
		}
		at, ok := added[name]
		if !ok || (m[6] >= 0 && content[m[6]:m[7]] != name) {
			continue
		}
		first := 1 + strings.Count(content[:at], "\n")
		last := first + strings.Count(content[at:m[0]], "\n")
		if m[6] >= 0 {
			return fmt.Sprintf("Check the collection at lines %d and %d. Can a completed item that passes the filter run twice? ", first, last)
		}
		if guardedAppend(content, at, name) {
			return fmt.Sprintf("Check the collection at lines %d and %d. Membership is guarded. ", first, last) + queueProgress(content, at)
		}
		// A no-argument pop removes the last item. It can restore a
		// branch rather than dequeue work.
		if content[m[4]:m[5]] == "pop" && strings.HasPrefix(strings.TrimLeft(content[m[1]:], " \t"), ")") {
			return fmt.Sprintf("Check lines %d and %d. Does pop mutate a saved result? Flat or nested? At zero choices or the target count, can required input or steps remain? ", first, last)
		}
		return fmt.Sprintf("Check the collection at lines %d and %d. Can a waiting item enter twice before removal? ", first, last)
	}
	return ""
}

// NeedsVerification returns a non-empty self-review prompt if the agent edited
// files and has not yet satisfied the effort profile's verification gate.
// It is strictly bounded by maxReminders so broken pre-existing builds can
// always finish with a partial report and evidence.
func (r *reviewTracker) NeedsVerification() (string, bool) {
	if r == nil || !r.enabled || !r.dirtySinceEdit || r.remindersSent >= r.maxReminders {
		return "", false
	}
	missingTests := r.requireTests && (!r.ranCheckAfter || r.timedOutCheck || r.unknownExit || len(r.failedChecks) > 0)
	missingDiff := r.requireDiffRev && !r.ranDiffAfter
	if !missingTests && !missingDiff {
		return "", false
	}

	files := make([]string, 0, len(r.editedFiles))
	for f := range r.editedFiles {
		files = append(files, f)
	}
	sort.Strings(files)
	fileList := strings.Join(files, ", ")

	var parts []string
	if missingDiff {
		parts = append(parts, "inspect your changes with git diff")
	}
	if len(r.failedChecks) > 0 {
		parts = append(parts, "review the failed verification after your edit, fix any regression and verify it, or report the remaining failure with evidence")
	}
	if r.timedOutCheck || r.unknownExit {
		var reasons []string
		if r.timedOutCheck {
			reasons = append(reasons, "timed out")
		}
		if r.unknownExit {
			reasons = append(reasons, "had no confirmed exit code")
		}
		parts = append(parts, "account for checks that "+strings.Join(reasons, " or ")+", check for partial effects and use a different bounded check if permitted or report the uncertainty without repeating the command")
	} else if missingTests && len(r.failedChecks) == 0 {
		parts = append(parts, "run relevant project tests or build checks")
	}
	// A repeated answer without new edits or checks needs no duplicate request.
	request := strings.Join(parts, " and ")
	if request == r.lastReminder {
		return "", false
	}
	r.lastReminder = request
	r.remindersSent++
	prefix := fmt.Sprintf("Self-review check before finishing: you modified %s. Respect the task restrictions. ", fileList)
	// A missing check can be intentional. An observed failure or interruption
	// still needs to be addressed, even for an answer-only task.
	if r.timedOutCheck || r.unknownExit || len(r.failedChecks) > 0 {
		return prefix + "If the task requires stopping on failure, stop now without further tool calls. " +
			"Otherwise, use only allowed tools to " + request + ". " +
			"Disclose unresolved failures or uncertainty with evidence. Follow the requested failure format and length. " +
			"If the previous answer already reports the failure correctly in the requested format, repeat it verbatim. Otherwise correct it without a review summary or a success claim.", true
	}
	hint := ""
	if len(files) == 1 {
		hint = r.reviewHint
	}
	if r.deliveryHint != "" {
		if strings.HasPrefix(hint, entryReviewPrefix) && r.deliveryHint != conditionalReply {
			return prefix + "Silently " + request + " only if permitted and available. " + hint + "Check the return shape. Without a concrete mismatch leave the code alone. Otherwise use the smallest edit_file fix. No review summary. " + r.deliveryHint, true
		}
		if hint == "" && len(files) == 1 && r.deliveryHint != conditionalReply {
			return prefix + "Do the checks silently. If commands are forbidden, do not call run_command. Otherwise " + request + " only if permitted and available. " +
				"Trace a small boundary case across two transitions. Check the return shape and nesting, the strictest condition and the terminal state. Can you postpone a choice on a tie? " +
				"Without a concrete counterexample leave the file alone. Otherwise verify the smallest edit_file fix. No review summary. " + r.deliveryHint, true
		}
		if hint == "" {
			hint = "Trace a small boundary case across two transitions. Can one item reach the terminal state? Check tie order. Can you postpone an eligible action? "
		}
		const shape = "For code, compare the actual return shape, nesting and each field with the requested output on one tiny input. "
		checks := shape + hint
		// A stale outer value can be returned with the correct shape.
		if strings.HasPrefix(hint, scopeReviewPrefix) {
			checks = hint + shape
		}
		if r.deliveryHint != conditionalReply {
			prefix += "Do the checks silently. "
		}
		return prefix + "If commands are forbidden, do not call run_command. Otherwise, where permitted and available, " + request + ". " +
			"Check prerequisites from the visible edit. " + checks +
			"Before editing, silently trace a concrete counterexample or failure. Compare expected, current and proposed results. Without a mismatch leave the file alone. Otherwise use the smallest edit_file fix. No review summary. " + r.deliveryHint, true
	}
	prefix += hint
	return prefix + "Where allowed and available, " + request + ". " +
		"If tests or commands are prohibited, silently review the saved edit using available evidence. " +
		"For code, check the exact public names, argument order and return shape against the request. " +
		"Then trace a supplied example if available and a boundary case that takes a different path. " +
		"Derive the expected result from the request. Trace the edited code as written, tracking actual values across branches, including values that stay unchanged. " +
		"For state changes, compare the state before and after each event, especially when two events coincide. " +
		"Check each loop for progress toward termination and that partial work is accounted for exactly once. " +
		"Only edit again for a concrete mismatch. Check the proposed fix on the same case before applying it with allowed tools, then recheck affected boundary cases. " +
		"If the evidence supports the saved edit, leave it alone. Never claim unperformed checks passed. " +
		"If the task is complete, return exactly the requested answer without adding a review summary. Report any unresolved failure.", true
}

// A zero exit from a shell can come from a later command even when a test
// failed. Credit only simple invocations and chains joined by unquoted &&.
// Uncertain syntax leaves the bounded review reminder available. Never
// alter commands or reinterpret their output as an exit status.
func reviewSuccessChain(command string) []string {
	const windows = runtime.GOOS == "windows"
	command = strings.TrimSpace(command)
	var parts []string
	var quote byte
	start := 0
	for i := 0; i < len(command); i++ {
		c := command[i]
		if (!windows && c == '\\' && quote != '\'') || (windows && c == '^' && quote == 0) {
			i++
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			if c == '"' || !windows {
				quote = c
			}
		case '>':
			// A descriptor redirection such as 2>&1 keeps the exit status.
			if i+2 < len(command) && command[i+1] == '&' && command[i+2] >= '0' && command[i+2] <= '9' {
				i++
			}
		case '&':
			if !strings.HasPrefix(command[i:], "&&") {
				return nil
			}
			parts = append(parts, command[start:i])
			i++
			start = i + 1
		case '<':
			if strings.HasPrefix(command[i:], "<<") {
				// A final inline script may follow a project check. Only accept
				// one literal delimiter and no commands after its closing line.
				marker, body, ok := strings.Cut(command[i+2:], "\n")
				if windows || !ok || !reviewHereDoc.MatchString(marker) {
					return nil
				}
				marker = strings.Trim(marker, " '")
				if _, tail, found := strings.Cut("\n"+body+"\n", "\n"+marker+"\n"); !found || tail != "" {
					return nil
				}
				return append(parts, command[start:i])
			}
		case '|', ';', '\n', '\r', '#', '`', '(', ')':
			return nil
		}
	}
	if quote != 0 {
		return nil
	}
	return append(parts, command[start:])
}

var reviewHereDoc = regexp.MustCompile(`^ *(?:'[a-zA-Z0-9_]+'|[a-zA-Z0-9_]+)$`)

// A successful listing or help command can identify a check without
// exercising it. Apply this only to verification credit. Keep command
// identity, failures and interruptions independent of these hints.
func checkPreview(exe string, args []string) bool {
	goTest := exe == "go" && len(args) > 0 && strings.Trim(args[0], "'\"") == "test"
	pytest := exe == "pytest" || slices.Contains(args, "pytest")
	binaryArgs := false
	for _, word := range args {
		arg := strings.Trim(word, "'\"")
		if goTest {
			// -args forwards flags directly to the generated test binary.
			// It still recognizes -test.list, while -- ends flag parsing.
			if arg == "--" {
				return false
			}
			if arg == "-args" {
				binaryArgs = true
				continue
			}
			flag, value, assigned := strings.Cut(arg, "=")
			if strings.HasPrefix(flag, "--") {
				flag = flag[1:]
			}
			switch flag {
			case "-list", "-test.list":
				if (!binaryArgs || flag == "-test.list") && (!assigned || value != "") {
					return true
				}
			case "-n":
				if !binaryArgs && (!assigned || value == "true" || value == "1" || value == "t") {
					return true
				}
			case "-h":
				if !binaryArgs {
					return true
				}
			}
			if binaryArgs {
				continue
			}
		}
		switch arg {
		case "--help", "--version", "--dry-run", "--listtests":
			return true
		case "--collect-only", "--co":
			if pytest {
				return true
			}
		}
	}
	return false
}

// An advisory reminder is not proof of a passing suite. Recognize common
// test/build entry points, including scripts. Unknown commands leave the
// bounded reminder in place. Do not search arbitrary arguments or output.
var checkEntry = regexp.MustCompile(`(^|[./:_-])(tests?|verify|check|build|lint|typecheck|pytest|vitest|jest|ctest|unittest)([.:_-]|$)`)

func reviewWords(command string) (string, []string) {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(command)))
	if len(words) == 0 {
		return "", nil
	}
	exe := strings.TrimSuffix(strings.Trim(words[0], "'\""), ".exe")
	if i := strings.LastIndexAny(exe, "/\\"); i >= 0 {
		exe = exe[i+1:]
	}
	return exe, words[1:]
}

func reviewCommand(command string) (check, diff bool) {
	return reviewEntry(reviewWords(command))
}

func reviewEntry(exe string, args []string) (check, diff bool) {
	switch exe {
	case "git":
		return false, len(args) > 0 && args[0] == "diff"
	case "go", "cargo", "dotnet", "swift", "make", "mvn", "mvnw", "gradle", "gradlew", "npm", "pnpm", "yarn", "bun", "deno", "npx", "uv", "python", "python3", "bash", "sh", "node", "ruby":
		for _, w := range args {
			if w == "run" || strings.HasPrefix(w, "-") {
				continue
			}
			return checkEntry.MatchString(strings.Trim(w, "'\"")), false
		}
	}
	return checkEntry.MatchString(exe), false
}

// A removed declaration is evidence for review, not proof of a bad edit.
// Use only names the user called out and declarations observed in this run.
var callName = regexp.MustCompile(`\b([A-Za-z_][A-Za-z_0-9]{0,79})\(`)
var declaration = regexp.MustCompile(`(?m)^[ \t]*(?:(?:async|export|pub)[ \t]+)*(?:def|function|func|fn)[ \t]+([A-Za-z_][A-Za-z_0-9]{0,79})[ \t]*\(`)

func requestedCalls(prompt string) map[string]bool {
	names := make(map[string]bool)
	for _, m := range callName.FindAllStringSubmatch(prompt, 32) {
		names[m[1]] = true
	}
	return names
}

func (t *Toolbox) rememberDeclarations(path, content string) {
	if len(t.requestedCalls) == 0 {
		return
	}
	if t.declarations == nil {
		t.declarations = make(map[string][]string)
	}
	delete(t.declarations, path)
	for _, m := range declaration.FindAllStringSubmatch(content, 128) {
		if t.requestedCalls[m[1]] {
			t.declarations[path] = append(t.declarations[path], strings.Clone(m[1]))
		}
	}
}

func (t *Toolbox) reviewDeclarations(path, content string) string {
	previous := t.declarations[path]
	// A successful write can introduce or restore a requested declaration
	// even without a preceding read. Track it for subsequent edits.
	t.rememberDeclarations(path, content)
	for _, name := range previous {
		if !slices.Contains(t.declarations[path], name) {
			return fmt.Sprintf("\nThe request mentions %s(). Its previous declaration is no longer visible in this file. Check whether the change was intended before finishing.", name)
		}
	}
	if strings.HasSuffix(path, ".py") && len(content) <= 64<<10 && strings.Contains(content, "nonlocal") {
		return nonlocalReview(content)
	}
	return ""
}
