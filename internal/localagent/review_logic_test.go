package localagent

import (
	"strings"
	"testing"
)

func TestStateReviewWithinVerificationBudget(t *testing.T) {
	for _, tc := range []struct{ name, request, draft string }{
		{"normal", "Implement the change.", "I updated the code."},
		{"exact", "Edit the file. Reply only SAVED.", "SAVED"},
		{"conditional", "If blocked reply only NO. Reply exactly SAVED.", "SAVED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
			r.ObserveTool("write_file", `{"path":"worker.py","content":"pass"}`, ToolOutcome{})
			r.deliveryHint = r.replyHint(tc.request, tc.draft)
			if _, ok := r.needsAnotherStep(3, 3); ok {
				t.Fatal("review exceeded the step limit")
			}
			msg, ok := r.needsAnotherStep(2, 3)
			if !ok || !strings.Contains(msg, "project tests") || !strings.Contains(msg, "Respect the task restrictions") {
				t.Fatalf("missing checks: %q", msg)
			}
			if tc.name != "normal" && !strings.Contains(msg, "Trace a small boundary case across two transitions") {
				t.Fatalf("unrelated task lost its original guidance: %q", msg)
			}
			if strings.Contains(msg, tc.draft) != (tc.name == "exact") {
				t.Fatalf("incorrect reply emphasis: %s", msg)
			}
			r.ObserveTool("edit_file", `{"path":"worker.py"}`, ToolOutcome{})
			if _, ok := r.NeedsVerification(); ok {
				t.Fatal("extra model turn after the correction")
			}
		})
	}
}

func TestStateReviewDefersToEvidence(t *testing.T) {
	for _, tc := range []struct {
		outcome ToolOutcome
		want    string
	}{
		{ToolOutcome{Detail: "local:exec:0"}, ""},
		{ToolOutcome{IsError: true, Detail: "local:exec:1"}, "failed verification"},
		{ToolOutcome{IsError: true, Detail: "local:command_timeout:30"}, "timed out"},
	} {
		r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
		r.ObserveTool("edit_file", `{"path":"worker.py"}`, ToolOutcome{reviewHint: "Check the collection"})
		r.ObserveTool("run_command", `{"command":"go test ./..."}`, tc.outcome)
		msg, review := r.NeedsVerification()
		if review != (tc.want != "") || !strings.Contains(msg, tc.want) || strings.Contains(msg, "Check the collection") {
			t.Fatalf("unexpected advice: %q", msg)
		}
	}
}

func TestQueueReviewOnlyUsesLocations(t *testing.T) {
	const pair = "privateName.append(x)\r\n# skip\r\nprivateName.remove(x)"
	msg := editReview("demo.py", pair)
	if !strings.Contains(msg, "lines 1 and 3") || strings.Contains(msg, "privateName") {
		t.Fatalf("bad location hint %q", msg)
	}
	for _, tc := range []struct{ path, body string }{
		{"notes.md", pair}, {"a.py", "a.append(x)\nb.remove(x)"}, {"a.py", "# a.append(x)\na.remove(x)"},
		{"a.py", "a.pop()\na.append(x)"}, {"a.py", pair + strings.Repeat(" ", 64<<10)},
		{"a.py", strings.Repeat("q.append(1)\n", 64) + "q.pop()"},
	} {
		if hint := editReview(tc.path, tc.body); hint != "" {
			t.Fatalf("unexpected queue hint %q", hint)
		}
	}
}

func TestQueueReviewFollowsLatestSavedFile(t *testing.T) {
	const original = `{"path":"jobs.py","content":"jobs.append(x)\njobs.popleft()"}`
	const replacement = `{"path":"jobs.py","target":"jobs.append(x)","replacement":"other.append(x)"}`
	for _, tc := range []struct {
		action string
		want   bool
	}{
		{"write", true}, {"edit", false}, {"restore", true}, {"command", false}, {"other file", false},
	} {
		t.Run(tc.action, func(t *testing.T) {
			box := NewToolbox(t.TempDir(), false, false, false, nil, 0)
			r := newReviewTracker(RunOptions{}, ProfileForEffort(EffortMedium, 0, 0))
			observe := func(name, args string, out ToolOutcome) {
				t.Helper()
				if out.IsError || out.unchanged || strings.Contains(out.Output, "Check the collection") {
					t.Fatalf("unexpected tool result: %+v", out)
				}
				r.ObserveTool(name, args, out)
			}
			observe("write_file", original, box.execWriteFile(original))
			switch tc.action {
			case "edit", "restore":
				observe("edit_file", replacement, box.execEditFile(replacement))
				if tc.action == "restore" {
					const restore = `{"path":"jobs.py","target":"other.append(x)","replacement":"jobs.append(x)"}`
					observe("edit_file", restore, box.execEditFile(restore))
				}
			case "command":
				r.ObserveTool("run_command", `{"command":"echo hello"}`, ToolOutcome{Detail: "local:exec:0"})
			case "other file":
				const second = `{"path":"other.py","content":"q.append(x)\nq.pop()"}`
				observe("write_file", second, box.execWriteFile(second))
			}
			msg, ok := r.NeedsVerification()
			if !ok || strings.Contains(msg, "lines 1 and 2") != tc.want {
				t.Fatalf("unexpected review: %q", msg)
			}
		})
	}
}

func TestQueueReviewChecksSelfFilter(t *testing.T) {
	const prefix = "pool.append(item)\n\n"
	hint := editReview("demo.py", prefix+"pool = [x for x in pool if x.active]")
	if !strings.Contains(hint, "lines 1 and 3") || !strings.Contains(hint, "passes the filter") || strings.Contains(hint, "pool") {
		t.Fatalf("invalid filter hint: %q", hint)
	}
	for _, line := range []string{"pool = [x for x in other if x.active]", "other = [x for x in pool if x.active]", "pool = [x in pool if take else False]"} {
		if hint := editReview("demo.py", prefix+line); hint != "" {
			t.Fatalf("unrelated filter: %q", hint)
		}
	}
}

func TestPositionReview(t *testing.T) {
	for _, code := range []string{
		"def f():\n    return cost, (edge,) + privateTail[1], privateTail[2]",
		"def f():\n    return [first] + path, pos",
	} {
		hint := editReview("solver.py", code)
		terminal := strings.Index(hint, "terminal")
		if terminal < 0 || terminal >= strings.Index(hint, "position") || !strings.Contains(hint, "optional") || !strings.Contains(hint, "required") {
			t.Fatalf("check feasibility before positions: %q", hint)
		}
		if !strings.Contains(hint, "line 2") || !strings.Contains(hint, "position") || !strings.Contains(hint, "independent alternatives") || strings.Contains(hint, "privateTail") {
			t.Fatalf("expected a position check without source, got %q", hint)
		}
	}
	for _, code := range []string{
		"# return (i,) + tail, pos", "return (i,) + tail", "return items[i] + total, pos",
		"return (x) + y, z", "return (i,) + tail, pos" + strings.Repeat(" ", 64<<10),
	} {
		if hint := editReview("solver.py", code); hint != "" {
			t.Fatalf("unexpected hint %q", hint)
		}
	}
	if hint := editReview("notes.md", "return [i] + tail, pos"); hint != "" {
		t.Fatal(hint)
	}
}

func TestFocusedReviewDoesNotStackTraces(t *testing.T) {
	for _, code := range []string{"pending.append(i)\npending.remove(j)", "return (i,) + path, pos"} {
		r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
		r.ObserveTool("write_file", `{"path":"solver.py"}`, ToolOutcome{reviewHint: editReview("solver.py", code)})
		r.deliveryHint = r.replyHint("Edit the file. Reply only SAVED.", "SAVED")
		msg, ok := r.NeedsVerification()
		if !ok || !strings.Contains(msg, "SAVED") || !strings.Contains(msg, "smallest") || !strings.Contains(msg, "project tests") || strings.Contains(msg, "Trace a small boundary case") {
			t.Fatal(msg)
		}
		if _, ok := r.NeedsVerification(); ok {
			t.Fatal("unnecessary second review")
		}
	}
}

func TestReviewChecksActualReturnBeforeAlternatives(t *testing.T) {
	for _, hint := range []string{"", editReview("route.py", "return cost, [step] + tail, index")} {
		r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
		r.ObserveTool("write_file", `{"path":"route.py"}`, ToolOutcome{reviewHint: hint})
		r.deliveryHint = r.replyHint("Edit route.py. Reply exactly SAVED.", "SAVED")
		msg, ok := r.NeedsVerification()
		result := strings.Index(msg, "return shape")
		if !ok || result < 0 || !strings.Contains(msg, "nesting") || !strings.Contains(msg, "leave the file alone") {
			t.Fatal(msg)
		}
		if hint == "" {
			if !strings.Contains(msg, "postpone") || !strings.Contains(msg, "terminal") {
				t.Fatal(msg)
			}
		} else if strings.Index(msg, hint) < result || strings.Contains(msg, "postpone") {
			t.Fatalf("focused review lost its order or added a second trace: %q", msg)
		}
	}
}

func TestReviewStackRestoration(t *testing.T) {
	const src = "privatePath.append(x)\nvisit(child)\nprivatePath."
	for _, tc := range []struct {
		pop   string
		stack bool
	}{
		{"pop()", true}, {"pop( ) # restore", true}, {"pop(0)", false}, {"popleft()", false}, {"remove(x)", false},
	} {
		hint := editReview("path.py", src+tc.pop)
		if !strings.Contains(hint, "lines 1 and 3") || strings.Contains(hint, "privatePath") || strings.Contains(hint, "nested") != tc.stack || strings.Contains(hint, "waiting item") == tc.stack {
			t.Errorf("%s: %s", tc.pop, hint)
		}
	}
}

func TestReviewBothReadinessOrders(t *testing.T) {
	hint := editReview("queue.py", "now = min(min(available), min(releases))\nif key not in pool:\n    pool.append(key)\npool.remove(x)")
	if !strings.Contains(hint, "swap") || !strings.Contains(hint, "both") || strings.Contains(hint, "available") {
		t.Fatal(hint)
	}
}
