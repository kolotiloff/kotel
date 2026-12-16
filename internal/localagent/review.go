package localagent

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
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
	failedChecks   map[[32]byte]struct{}
	ranDiffAfter   bool
	lastReminder   string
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
	if r == nil || !r.enabled || (outcome.IsError && name != "run_command") {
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
		r.dirtySinceEdit = true
		r.ranCheckAfter = false
		clear(r.failedChecks)
		r.lastReminder = ""
		r.ranDiffAfter = false
	case "run_command":
		if !r.dirtySinceEdit {
			return
		}
		var a struct {
			Stdin   string `json:"stdin"`
			Command string `json:"command"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &a)
		var check, diff bool
		for _, command := range strings.Split(a.Command, "&&") {
			c, d := reviewCommand(command)
			check, diff = check || c, diff || d
		}
		// A passing lint cannot clear a failed test. Keep only the identity
		// of each failed check since the last edit. Never replay a command.
		if r.requireTests && check {
			key := sha256.Sum256([]byte(strings.TrimSpace(a.Command) + "\x00" + a.Stdin))
			if outcome.IsError {
				code, known := strings.CutPrefix(outcome.Detail, "local:exec:")
				exit, err := strconv.Atoi(code)
				if known && err == nil && exit > 0 {
					if r.failedChecks == nil {
						r.failedChecks = make(map[[32]byte]struct{})
					}
					r.failedChecks[key] = struct{}{}
				}
				return
			}
			delete(r.failedChecks, key)
			r.ranCheckAfter = true
		}
		if !outcome.IsError && diff {
			r.ranDiffAfter = true
		}
	}
}

func (r *reviewTracker) needsAnotherStep(step, limit int) (string, bool) {
	if limit > 0 && step >= limit {
		return "", false
	}
	return r.NeedsVerification()
}

// NeedsVerification returns a non-empty self-review prompt if the agent edited
// files and has not yet satisfied the effort profile's verification gate.
// It is strictly bounded by maxReminders so broken pre-existing builds can
// always finish with a partial report and evidence.
func (r *reviewTracker) NeedsVerification() (string, bool) {
	if r == nil || !r.enabled || !r.dirtySinceEdit || r.remindersSent >= r.maxReminders {
		return "", false
	}
	missingTests := r.requireTests && (!r.ranCheckAfter || len(r.failedChecks) > 0)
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
	} else if missingTests {
		parts = append(parts, "run relevant project tests or build checks")
	}
	// A repeated answer without new edits or checks needs no duplicate request.
	request := strings.Join(parts, " and ")
	if request == r.lastReminder {
		return "", false
	}
	r.lastReminder = request
	r.remindersSent++
	return fmt.Sprintf(
		"Self-review check before finishing: you modified %s. I could not confirm all checks after the last edit. "+
			"Please %s. If the project has no tests or the build was already failing before your edit, "+
			"state that evidence clearly and then finish.",
		fileList, request,
	), true
}

// An advisory reminder is not proof of a passing suite. Recognize common
// test/build entry points, including scripts. Unknown commands leave the
// bounded reminder in place. Do not search arbitrary arguments or output.
var checkEntry = regexp.MustCompile(`(^|[./:_-])(tests?|verify|check|build|lint|typecheck|pytest|vitest|jest|ctest|unittest)([.:_-]|$)`)

func reviewCommand(command string) (check, diff bool) {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(command)))
	if len(words) == 0 {
		return false, false
	}
	exe := strings.TrimSuffix(strings.Trim(words[0], "'\""), ".exe")
	if i := strings.LastIndexAny(exe, "/\\"); i >= 0 {
		exe = exe[i+1:]
	}
	switch exe {
	case "git":
		return false, len(words) > 1 && words[1] == "diff"
	case "go", "cargo", "dotnet", "swift", "make", "mvn", "mvnw", "gradle", "gradlew", "npm", "pnpm", "yarn", "bun", "deno", "npx", "uv", "python", "python3", "bash", "sh", "node", "ruby":
		for _, w := range words[1:] {
			if w == "run" || strings.HasPrefix(w, "-") {
				continue
			}
			return checkEntry.MatchString(strings.Trim(w, "'\"")), false
		}
	}
	return checkEntry.MatchString(exe), false
}
