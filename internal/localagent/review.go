package localagent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// reviewTracker monitors file edits and verification commands during a run so
// medium/high effort profiles can enforce a bounded self-review gate before
// completing or calling report.
type reviewTracker struct {
	enabled         bool
	requireTests    bool
	requireDiffRev  bool
	maxReminders    int
	remindersSent   int
	editedFiles     map[string]struct{}
	dirtySinceEdit  bool
	ranCommandAfter bool
	ranDiffAfter    bool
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
		requireTests:   profile.RequireTests,
		requireDiffRev: profile.RequireDiffRev,
		maxReminders:   maxReminders,
		editedFiles:    make(map[string]struct{}),
	}
}

// ObserveTool records the effect of an executed tool call.
func (r *reviewTracker) ObserveTool(name, rawArgs string, outcome ToolOutcome) {
	if r == nil || !r.enabled || outcome.IsError {
		return
	}
	switch name {
	case "edit_file", "write_file":
		var a struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &a)
		path := strings.TrimSpace(a.Path)
		if path == "" {
			path = "(edited file)"
		}
		r.editedFiles[path] = struct{}{}
		r.dirtySinceEdit = true
		r.ranCommandAfter = false
		r.ranDiffAfter = false
	case "run_command":
		if !r.dirtySinceEdit {
			return
		}
		var a struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &a)
		cmd := strings.ToLower(strings.TrimSpace(a.Command))
		if strings.Contains(cmd, "git diff") || strings.Contains(cmd, "git status") {
			r.ranDiffAfter = true
		} else {
			r.ranCommandAfter = true
		}
	}
}

// NeedsVerification returns a non-empty self-review prompt if the agent edited
// files and has not yet satisfied the effort profile's verification gate.
// It is strictly bounded by maxReminders so broken pre-existing builds can
// always finish with a partial report and evidence.
func (r *reviewTracker) NeedsVerification() (string, bool) {
	if r == nil || !r.enabled || !r.dirtySinceEdit || r.remindersSent >= r.maxReminders {
		return "", false
	}
	missingTests := r.requireTests && !r.ranCommandAfter
	missingDiff := r.requireDiffRev && !r.ranDiffAfter
	if !missingTests && !missingDiff {
		return "", false
	}

	r.remindersSent++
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
	if missingTests {
		parts = append(parts, "run relevant project tests or build checks")
	}
	return fmt.Sprintf(
		"Self-review check before finishing: you modified %s without verifying after the last edit. "+
			"Please %s. If the project has no tests or the build was already failing before your edit, "+
			"state that evidence clearly and then finish.",
		fileList,
		strings.Join(parts, " and "),
	), true
}
