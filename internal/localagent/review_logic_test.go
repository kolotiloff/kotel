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
		if strings.Contains(hint, "required input or steps") != tc.stack || strings.Contains(hint, "saved result") != tc.stack {
			t.Errorf("unexpected backtracking checks for %s: %s", tc.pop, hint)
		}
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

func TestReviewOrphanedNonlocal(t *testing.T) {
	const src = "def outer(privateParam):\n    other = None\n    def inner():\n        nonlocal other, privateOld # privateOld\n        other = 1\n"
	var box Toolbox
	for _, tc := range []struct {
		name, code string
		want       bool
	}{
		{"a.py", src, true},
		{"a.py", strings.Replace(src, "privateOld", "privateParam", 1), false},
		{"a.py", strings.Replace(src, "other = None", "other, privateOld = None, 1", 1), false},
		{"a.py", strings.Replace(src, "nonlocal", "# nonlocal", 1), false},
		{"a.py", "\"\"\"\n" + src + "\n\"\"\"", false},
		{"a.py", src + strings.Repeat("x", 64<<10), false},
		{"a.txt", src, false},
	} {
		got := box.reviewDeclarations(tc.name, tc.code)
		if (got != "") != tc.want || tc.want && (!strings.Contains(got, "line 4") || !strings.Contains(got, "name 2") || !strings.Contains(got, "assignment local") || strings.Contains(got, "private")) {
			t.Errorf("%s unexpected diagnostic %q", tc.name, got)
		}
	}
}

func TestReviewChecksOrderPerField(t *testing.T) {
	const prefix = "def pick():\n    privateCandidate = (score, seq)\n    if best is None or "
	for _, tc := range []struct {
		expr string
		want bool
	}{
		{"privateCandidate > best:", true},
		{"privateCandidate < best:", true},
		{"privateCandidate[0] > best[0]:", true},
		{"another > best:", false},
		{"privateCandidate > unrelated:", false},
		{"privateCandidate == best:", false},
	} {
		hint := editReview("solver.py", prefix+tc.expr+"\n        best = privateCandidate\n")
		if strings.Contains(hint, "equal") != tc.want || strings.Contains(hint, "private") || tc.want && (!strings.Contains(hint, "line 3") || !strings.Contains(hint, "direction")) {
			t.Errorf("%s: %q", tc.expr, hint)
		}
	}
}

func TestReviewNestedAssignmentAndReturn(t *testing.T) {
	src := "def outer(a):\n    hidden = 0\n    key = 0\n    def visit(x):\n        nonlocal key, old\n        key = x\n        hidden = x\n    visit(a)\n    return [hidden]"
	for _, tc := range []struct {
		code string
		want bool
	}{
		{src, true},
		{strings.Replace(src, ", old", "", 1), true},
		{strings.Replace(src, ", old", ", hidden", 1), false},
		{strings.Replace(src, "key = x", "key = hidden", 1), false},
		{strings.Replace(src, "visit(x)", "visit(x, hidden)", 1), false},
		{strings.Replace(src, "[hidden]", "[key]", 1), false},
		{strings.Replace(src, "visit(a)", "hidden = visit(a)", 1), false},
		{strings.Replace(src, "hidden = x", "# hidden = x", 1), false},
	} {
		hint := editReview("a.py", tc.code)
		if tc.want {
			r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
			r.ObserveTool("write_file", `{"path":"a.py"}`, ToolOutcome{reviewHint: hint})
			r.deliveryHint = r.replyHint("Edit a.py. Reply exactly DONE.", "DONE")
			msg, ok := r.NeedsVerification()
			scope, shape := strings.Index(msg, "nonlocal"), strings.Index(msg, "return shape")
			if !ok || scope < 0 || scope >= shape || strings.Count(msg, hint) != 1 || strings.Contains(msg, "hidden") {
				t.Fatalf("check the binding before the result: %q", msg)
			}
		}
		if strings.Contains(hint, "lines 2, 7 and 9") != tc.want || strings.Contains(hint, "hidden") {
			t.Errorf("%s unexpected hint %q", tc.code, hint)
		}
	}
}

func TestReviewRecursiveZeroCase(t *testing.T) {
	src := "def solve(i, count):\n    if count == 0:\n        return (0, [])\n    return solve(i+1, count-1)"
	for _, tc := range []struct {
		code string
		want bool
	}{
		{src, true},
		{"def solve(i, count, last):\n    # state\n\n    if count == 0:\n        return (0, ())\n    return solve(i+1, count-1, i)", true},
		{strings.Replace(src, "(0, [])", "(0, []) if i == n else None", 1), false},
		{strings.Replace(src, "return solve(", "return other(", 1), false},
		{strings.Replace(src, "count ==", "i ==", 1), false},
	} {
		if hint := editReview("a.py", tc.code); strings.Contains(hint, "unprocessed") != tc.want {
			t.Errorf("%s unexpected hint %q", tc.code, hint)
		}
	}
}

func TestReviewZeroCaseWithCompetingOrders(t *testing.T) {
	const prefix = "def search(i, left):\n    if left == 0:\n        return (0, [])\n    best = search(i+1, left)\n"
	const choose = "    privateChoice = (value, positions)\n    if best is None or privateChoice > best:\n        best = privateChoice\n    return best"
	for _, tc := range []struct {
		src  string
		both bool
	}{
		{prefix + choose, true},
		{strings.Replace(prefix, "i+1, left", "i+1, left-1", 1) + choose, false},
		{strings.Replace(prefix, "best =", "other =", 1) + choose, false},
		{strings.Replace(prefix, "i+1, left", "i+1, leftover", 1) + choose, false},
		{prefix + strings.Replace(choose, "privateChoice > best", "privateChoice[0] < best[0]", 1), true},
		{prefix + "    return best\ndef other():\n" + choose, false},
		{prefix + "    def other():\n    " + strings.ReplaceAll(choose, "\n", "\n    "), false},
		{prefix + strings.Replace(choose, "privateChoice >", "other >", 1), false},
	} {
		got := editReview("solver.py", tc.src)
		if tc.both && strings.Contains(tc.src, "privateChoice >") && !strings.Contains(got, "whole tuple") {
			t.Errorf("missing primary score check %q", got)
		}
		if !strings.Contains(got, "unprocessed") || strings.Contains(got, "private") ||
			strings.Contains(got, "equal scores") != tc.both || tc.both && !strings.Contains(got, "line 6") {
			t.Errorf("unexpected review %q", got)
		}
	}
}

func TestReviewCompactExactDelivery(t *testing.T) {
	for _, tc := range []struct {
		name, hint                               string
		additional, conditional, failed, compact bool
	}{
		{name: "one file", compact: true},
		{name: "diagnostic", hint: "Check initial bindings. "},
		{name: "empty selection", hint: entryReviewPrefix + "Check initial state. "},
		{name: "two files", additional: true},
		{name: "conditional", conditional: true},
		{name: "failed verification", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
			r.ObserveTool("write_file", `{"path":"solver.py"}`, ToolOutcome{reviewHint: tc.hint})
			if tc.additional {
				r.ObserveTool("write_file", `{"path":"other.py"}`, ToolOutcome{})
			}
			if tc.failed {
				r.ObserveTool("run_command", `{"command":"go test ./..."}`, ToolOutcome{IsError: true, Detail: "local:exec:1"})
			}
			r.deliveryHint = r.replyHint("Edit the file. Reply exactly SAVED.", "SAVED")
			if tc.conditional {
				r.deliveryHint = conditionalReply
			}
			msg, ok := r.NeedsVerification()
			if !ok || strings.Contains(msg, "strictest condition") != tc.compact {
				t.Fatal(msg)
			}
			if tc.compact && (!strings.Contains(msg, "only if permitted") || !strings.Contains(msg, "counterexample") || !strings.HasSuffix(msg, r.deliveryHint)) {
				t.Fatal(msg)
			}
			if tc.failed && (!strings.Contains(msg, "failed verification") || strings.Contains(msg, "SAVED")) {
				t.Fatal(msg)
			}
			if tc.hint != "" && !strings.Contains(msg, tc.hint) {
				t.Fatal(msg)
			}
			if _, again := r.NeedsVerification(); again {
				t.Fatal("duplicate verification")
			}
		})
	}
}
