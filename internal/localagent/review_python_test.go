package localagent

import (
	"strings"
	"testing"
)

func TestPythonReviewEvidence(t *testing.T) {
	for _, tc := range []struct{ name, src, detail string }{
		{"tuple", "def score():\n    privateState = (-2, 0)\n    if changed:\n        privateState[0] = 4", "lines 2 and 4"},
		{"single", "privateState=(0,) # start\nprivateState[i] = v", "tuple"},
		{"cache", "def visit(k):\n    item = privateState.get(k)\n    if item is not None:\n        return item\n    return None", "cached None"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := editReview("module.py", tc.src)
			if !strings.Contains(msg, tc.detail) || strings.Contains(msg, "privateState") {
				t.Fatalf("unexpected hint: %q", msg)
			}
		})
	}
}

func TestPythonReviewSkipsUnrelatedCode(t *testing.T) {
	for _, body := range []string{
		"v = (1 + 2)\nv[0] = 1", "v = (0,1)\nv = list(v)\nv[1] = 3",
		"v=(1,2)\nu[0] = 1", "v=(1,2)\nif v[i] == 1: pass", "v=(0,1)\nv[0] == 1",
		"def a():\n    v = (0,1)\ndef b(v):\n    v[0] = 1", "# v=(1,2)\nv[0]=0",
		"v=(a,b)\nfor v in rows:\n    v[0]=0", "v=(1,2)\nv[0][i]=0",
		"v=cache.get(k)\nif k in cache:\n    return v\nreturn None",
		"v=cache.get(k, sentinel)\nif v is not None:\n    return v\nreturn None",
		"v=cache.get(k)\nif x is not None:\n    return x\nreturn None",
		"v=cache.get(k)\nif v is not None:\n    return v\nreturn 1",
		"v=(1,2)\nv[0]=1\n" + strings.Repeat(" ", 64<<10),
	} {
		if msg := editReview("module.py", body); msg != "" {
			t.Fatalf("unexpected %q on %q", msg, body[:min(len(body), 100)])
		}
	}
	if editReview("module.txt", "v=(1,2)\nv[0]=0") != "" {
		t.Fatal("applied to text")
	}
}

func TestPythonReviewPrioritizesReachableWrite(t *testing.T) {
	const lookup = "item = cache.get(key)\nif item is not None:\n    return item\nif blocked:\n    return None\n"
	const mutation = "pair = (1, 2)\r\nif active: # check\r\n    pair[i] = x"
	if hint := editReview("a.py", lookup+mutation); !strings.Contains(hint, "lines 6 and 8") || !strings.Contains(hint, "tuple") {
		t.Fatal(hint)
	}
	if hint := editReview("a.py", strings.Repeat("\n", 2047)+mutation); hint != "" {
		t.Fatal(hint)
	}
	if hint := editReview("a.py", lookup+"return [x] + seq, index"); !strings.Contains(hint, "cached None") {
		t.Fatal(hint)
	}
}

func TestPythonReviewClearsAfterRepair(t *testing.T) {
	box := NewToolbox(t.TempDir(), false, false, false, nil, 0)
	r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
	const src = `{"path":"solver.py","content":"v=(1,2)\nv[0]=4"}`
	out := box.execWriteFile(src)
	if out.IsError || !strings.Contains(out.reviewHint, "tuple") {
		t.Fatal(out)
	}
	r.ObserveTool("write_file", src, out)
	const edit = `{"path":"solver.py","target":"(1,2)","replacement":"[1,2]"}`
	fixed := box.execEditFile(edit)
	if fixed.IsError || fixed.unchanged || fixed.reviewHint != "" {
		t.Fatal(fixed)
	}
	r.ObserveTool("edit_file", edit, fixed)
	if text, ok := r.NeedsVerification(); !ok || strings.Contains(text, "tuple") {
		t.Fatal(text)
	}
}

func TestGuardedQueueReview(t *testing.T) {
	const pair = "\n    privatePool.append(job)\nprivatePool.remove(nextJob)"
	for _, tc := range []struct {
		guard     string
		protected bool
	}{
		{"if job not in privatePool:", true},
		{"if available and job not in privatePool:  # admission", true},
		{"if other not in privatePool:", false},
		{"if job not in privatePool2:", false},
		{"if available or job not in privatePool:", false},
		{"if available: # job not in privatePool:", false},
	} {
		hint := editReview("run.py", tc.guard+pair)
		if !strings.Contains(hint, "lines 2 and 3") || strings.Contains(hint, "privatePool") || strings.Contains(hint, "progress") != tc.protected || strings.Contains(hint, "enter twice") == tc.protected {
			t.Errorf("%s => %q", tc.guard, hint)
		}
	}
}

func TestReviewCachedChoices(t *testing.T) {
	const src = "def step(key):\n    value = privateCache.get(key)\n    if value is not None:\n        return value\n    best = step(nextKey)\n    privateCache[key] = best\n    return best"
	hint := editReview("engine.py", src)
	if !strings.Contains(hint, "eligibility") || !strings.Contains(hint, "tie") || strings.Contains(hint, "privateCache") {
		t.Fatal(hint)
	}
	for _, bad := range []string{"another[key] = best", "privateCache[other] = best", "privateCache[key] == best", "# privateCache[key] = best", "pass\nprivateCache[key] = best"} {
		if h := editReview("engine.py", strings.Replace(src, "privateCache[key] = best", bad, 1)); h != "" {
			t.Errorf("%s => %q", bad, h)
		}
	}
	if h := editReview("engine.py", strings.Replace(src, "best = step(nextKey)", "if invalid:\n        return None", 1)); !strings.Contains(h, "cached None") {
		t.Fatal(h)
	}
}

func TestReviewProtectsCorrectDraft(t *testing.T) {
	for _, hint := range []string{"", editReview("x.py", "jobs.append(j)\njobs.pop()")} {
		r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
		r.ObserveTool("write_file", `{"path":"x.py"}`, ToolOutcome{reviewHint: hint})
		r.deliveryHint = r.replyHint("Edit x. Reply exactly DONE.", "DONE")
		msg, ok := r.NeedsVerification()
		if !ok || !strings.Contains(msg, "If commands are forbidden, do not call run_command") || !strings.Contains(msg, "counterexample") || !strings.Contains(msg, "edit_file") || !strings.HasSuffix(msg, r.deliveryHint) {
			t.Fatal(msg)
		}
	}
}

func TestReviewFlagChangeLocations(t *testing.T) {
	const src = "hit = memo.get(key)\nif hit is not None:\n    return hit\nold = search(k + 1, hiddenFlag)\nif not hiddenFlag:\n    candidate = search(k + 1, True)\nmemo[key] = candidate"
	for _, tc := range []struct {
		call    string
		changed bool
	}{
		{"search(k + 1, True)", true},
		{"search(k + 1, 1)", true},
		{"other(k + 1, True)", false},
		{"search(k + 2, True)", false},
		{"search(k + 1, flag)", false},
		{"search(k + 1, hiddenFlag)", false},
	} {
		msg := editReview("solver.py", strings.Replace(src, "search(k + 1, True)", tc.call, 1))
		if strings.Contains(msg, "line 6.") != tc.changed || strings.Contains(msg, "hiddenFlag") {
			t.Errorf("%s => %q", tc.call, msg)
		}
	}
}

func TestReviewNestedAlternative(t *testing.T) {
	const code = "    a = privateTable[index][state]\n    if a is not None:\n        keep(a)\n        if condition:\n            b = privateTable[index][True]\n            use(b)\n"
	for _, tc := range []struct {
		name, body string
		match      bool
	}{
		{"nested", code, true},
		{"comments", strings.Replace(code, "None:", "None: # ok", 1), true},
		{"sibling", strings.Replace(code, "        if", "    if", 1), false},
		{"different key", strings.Replace(code, "[index][True]", "[other][True]", 1), false},
		{"same state", strings.Replace(code, "[True]", "[state]", 1), false},
		{"unrelated guard", strings.Replace(code, "if a", "if other", 1), false},
		{"comment only", strings.Replace(code, "b =", "# b =", 1), false},
		{"far", strings.Replace(code, "keep(a)", strings.Repeat("pass\n        ", 30), 1), false},
	} {
		hint := editReview("solver.py", tc.body)
		if strings.Contains(hint, "lines 2 and 5") != tc.match || strings.Contains(hint, "privateTable") {
			t.Errorf("%s: %q", tc.name, hint)
		}
	}
}

func TestReviewQueueProgressEvidence(t *testing.T) {
	const body = "while left:\n    clock = min(min(privateSlots), min(pending))\n    if j not in waiting:\n        waiting.append(j)\n    waiting.remove(j)"
	for _, tc := range []struct {
		expr string
		hit  bool
	}{
		{"min(min(privateSlots), min(pending))", true},
		{"max(min(privateSlots), min(pending))", false},
		{"min(min(privateSlots), now)", false},
		{"now # min(min(privateSlots), min(pending))", false},
	} {
		hint := editReview("run.py", strings.Replace(body, "min(min(privateSlots), min(pending))", tc.expr, 1))
		if !strings.Contains(hint, "progress") || strings.Contains(hint, "line 2") != tc.hit || strings.Contains(hint, "privateSlots") {
			t.Errorf("%s: %q", tc.expr, hint)
		}
	}
}

func TestReviewFirstTransition(t *testing.T) {
	const code = "    privateTable[0][0] = seed\n    for i in range(1, count):\n        for state in states:\n            cost, path = privateTable[i][state]"
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"skips initialized row", code, true},
		{"includes row", strings.Replace(code, "range(1,", "range(0,", 1), false},
		{"reads predecessor", strings.Replace(code, "[i]", "[i - 1]", 1), false},
		{"unrelated", strings.Replace(code, "privateTable[i]", "other[i]", 1), false},
		{"different subscript", strings.Replace(code, "[i]", "[j]", 1), false},
		{"guard only", strings.Replace(code, "cost, path =", "if", 1), false},
		{"different scope", strings.Replace(code, "    for i", "for i", 1), false},
		{"intervening write", strings.Replace(code, "    for i", "    privateTable[1] = nextRow\n    for i", 1), false},
		{"comment", "#" + code, false},
	} {
		hint := editReview("solver.py", tc.src)
		if strings.Contains(hint, "lines 1 and 2") != tc.want || strings.Contains(hint, "privateTable") {
			t.Errorf("%s: %q", tc.name, hint)
		}
	}
}

func TestReviewReconstructedSequence(t *testing.T) {
	const build = "while pos < n:\n    target = table[pos][state]\n    if score == target:\n        privatePath.append(pos + 1)\n        continue\n    if other == target:\n        privatePath.append(pos + 2)\n        continue"
	const prefix = "best = table[0][flag]\nif best is None:\n    return None\nreturn [0] + best[1] + [best[2]]"
	for _, tc := range []struct {
		name, src, detail string
		want              bool
	}{
		{"prefix", prefix, "line 4", true},
		{"no prefix", strings.Replace(prefix, "[0] + ", "", 1), "line 4", false},
		{"unrelated prefix", strings.Replace(prefix, "best[1]", "other[1]", 1), "line 4", false},
		{"match score", build, "tie", true},
		{"other targets", strings.Replace(build, "other == target", "other == limit", 1), "tie", false},
		{"different sequences", strings.Replace(build, "privatePath", "second", 1), "tie", false},
		{"different scopes", strings.Replace(build, "    if other", "if other", 1), "tie", false},
		{"no commitment", strings.ReplaceAll(build, "continue", "pass"), "tie", false},
	} {
		hint := editReview("solver.py", tc.src)
		if strings.Contains(hint, tc.detail) != tc.want || strings.Contains(hint, "privatePath") {
			t.Errorf("%s: %q", tc.name, hint)
		}
	}
}

func TestReviewScoreTieBeforeBreak(t *testing.T) {
	const code = `while active:
    for move in moves:
        if eligible:
            if cost + value[row][1] == privateGoal:
                take = True
        if not take:
            if cost + fee + value[row][0] == privateGoal:
                take = False
            else:
                continue
        break`
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"same score", code, true},
		{"early bounds check", strings.Replace(code, "        if eligible:", "        if outside:\n            break\n        if eligible:", 1), true},
		{"distinct goals", strings.Replace(code, "privateGoal", "other", 1), false},
		{"distinct flags", strings.Replace(code, "take = True", "other = True", 1), false},
		{"same state", strings.Replace(code, "True", "False", 1), false},
		{"no early exit", strings.Replace(code, "break", "pass", 1), false},
		{"comment", strings.Replace(code, "break", "# break", 1), false},
		{"other loop", strings.Replace(code, "        break", "    for alt in choices:\n        break", 1), false},
		{"other scope", strings.Replace(code, "        if not take", "if not take", 1), false},
		{"later", strings.Replace(code, "        break", strings.Repeat("        pass\n", 24)+"        break", 1), false},
	} {
		hint := editReview("run.py", tc.src)
		if tc.want && (!strings.Contains(hint, "different tails") || !strings.Contains(hint, "identical sequences")) {
			t.Fatalf("check both levels of tie-breaking: %q", hint)
		}
		lines := "lines 4 and 7"
		if tc.name == "early bounds check" {
			lines = "lines 6 and 9"
		}
		if strings.Contains(hint, "tie") != tc.want || strings.Contains(hint, "privateGoal") || tc.want && !strings.Contains(hint, lines) {
			t.Errorf("%s: %q", tc.name, hint)
		}
	}
}

func TestReviewOptionalRecursiveResult(t *testing.T) {
	const head = "def privateSolve(i, used):\n    if done:\n        return (0, []) if used else None\n"
	const call = "    part = privateSolve(i + 1, used)\n"
	const access = "    cost = part[0]\n"
	const guarded = "    if part is not None:\n        cost = part[0]\n"
	const choice = "    if eligible:\n        free = privateSolve(i + 1, True)\n"
	for _, tc := range []struct{ name, src, want string }{
		{"indexed", head + call + access, "lines 3 and 5"},
		{"guarded", head + call + guarded, ""},
		{"skip", head + call + "    if part is None:\n        continue\n" + access, ""},
		{"other", head + strings.Replace(call, "privateSolve", "other", 1) + access, ""},
		{"different result", head + call + "    x = otherpart[0]", ""},
		{"scope", head + "def other(i):\n" + call + access, ""},
		{"reassigned", head + call + "    part = other()\n" + access, ""},
		{"non-null", strings.Replace(head, "else None", "else (0, [])", 1) + call + access, ""},
		{"comment", head + call + "    pass # part[0]", ""},
		{"states", head + call + guarded + choice, "saving"},
		{"additional state", strings.ReplaceAll(head+call+guarded+choice, "i + 1,", "i + 1, False,"), "saving"},
		{"same statement guard", head + call + "    return part[0] if part else 0", ""},
		{"unrelated access", head + call + "    x = \"part[0]\"", ""},
		{"other state", head + call + guarded + strings.Replace(choice, "i + 1", "i + 2", 1), ""},
		{"restricted", head + call + strings.Replace(guarded, "None:", "None and used:", 1) + choice, "saving"},
		{"unsafe first", head + call + guarded + choice + call + access, "lines 3 and 10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hint := editReview("route.py", tc.src)
			if (tc.want == "") != (hint == "") || !strings.Contains(hint, tc.want) || strings.Contains(hint, "privateSolve") || strings.Contains(hint, "part[") {
				t.Fatalf("got %q, want %q", hint, tc.want)
			}
		})
	}
}

func TestReviewUnpackRecursiveAccumulator(t *testing.T) {
	const src = "def search(k):\n    privateBest = None\n    for i in range(k):\n        a, b = search(i)\n        privateBest = (a,b)\n    return privateBest"
	hint := editReview("module.py", src)
	if !strings.Contains(hint, "lines 2, 4 and 6") || !strings.Contains(hint, "unpacking") || strings.Contains(hint, "privateBest") {
		t.Fatal(hint)
	}
	for _, test := range []string{
		strings.Replace(src, "search(i)", "other(i)", 1),
		strings.Replace(src, "return privateBest", "return (0,0)", 1),
		strings.Replace(src, "a, b = search(i)", "result = search(i)\n        if result is None: continue\n        a,b = result", 1),
		strings.Replace(src, "= None", "= (0,0)", 1),
		strings.Replace(src, "return privateBest", "return privateBest or (0,0)", 1),
		strings.Replace(src, "    for", "def other():\n    for", 1),
		strings.Replace(src, "a, b = search(i)", "# a, b = search(i)", 1),
	} {
		if h := editReview("module.py", test); strings.Contains(h, "unpacking") {
			t.Error(h)
		}
	}
}

func TestReviewUnusedRequiredInput(t *testing.T) {
	const src = "def calculate(items, privateFlag):\n    # privateFlag\n    return len(items)"
	hint := editReview("module.py", src)
	if !strings.Contains(hint, "argument 2") || strings.Contains(hint, "privateFlag") {
		t.Fatal(hint)
	}
	for _, s := range []string{
		src + " if privateFlag else 0",
		strings.Replace(src, "privateFlag", "_ignore", 1),
		strings.Replace(src, "privateFlag", "privateFlag=True", 1),
		strings.Replace(src, "items, privateFlag", "self, items", 1),
		src + strings.Repeat("\n", 2048) + "    print(privateFlag)",
		"def outer(a,b):\n    return a+b\n" + src,
	} {
		if h := editReview("module.py", s); strings.Contains(h, "argument 2") {
			t.Error(h)
		}
	}
}

func TestReviewQueueTwoPrerequisites(t *testing.T) {
	const src = "clock = max(min(privateSlots), min(pending))\nif task not in waiting:\n    waiting.append(task)\nwaiting.remove(task)"
	for _, tc := range []struct {
		s    string
		want bool
	}{
		{src, true},
		{strings.Replace(src, "max(", "min(", 1), false},
		{strings.Replace(src, "max(", "# max(", 1), false},
		{strings.Replace(src, "min(pending)", "deadline", 1), false},
	} {
		hint := editReview("run.py", tc.s)
		if strings.Contains(hint, "later time") != tc.want || strings.Contains(hint, "privateSlots") {
			t.Error(hint)
		}
	}
}

func TestReviewEntryArguments(t *testing.T) {
	const src = `def walk(items, limit):
    def visit(step, privatePrevious, flag):
        if flag:
            return step
        if step == privatePrevious - 2:
            return None
        return visit(step + 1, step, True)
    visit(0, None, False)`
	for _, tc := range []struct{ name, source, detail string }{
		{"entry", src, "Line 8 passes None as argument 2"},
		{"zero", "def pick(items, count):\n    if count == 0:\n        return [0]\n    return None", "does zero satisfy"},
		{"other position", strings.Replace(src, "0, None, False", "0, 0, None", 1), ""},
		{"unrelated call", strings.Replace(src, "visit(0", "other(0", 1), ""},
		{"comment", strings.Replace(src, "if step == privatePrevious - 2:", "if flag: # privatePrevious - 2", 1), ""},
		{"keyword", strings.Replace(src, "0, None", "0, privatePrevious=None", 1), ""},
		{"wrong arity", strings.Replace(src, "0, None", "0, None, 1", 1), ""},
		{"nested comma", strings.Replace(src, "0, None, False", "[0, None], False", 1), ""},
		{"shadow", strings.Replace(src, "    visit(0", "    visit = other\n    visit(0", 1), ""},
		{"too far", strings.Replace(src, "    visit(0", strings.Repeat("\n", 65)+"    visit(0", 1), ""},
		{"nonparameter", "def pick(items, count):\n    if quota == 0:\n        return [0]\n    return None", ""},
		{"infeasible", "def pick(items, count):\n    if count == 0:\n        return None\n    return [0]", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := editReview("module.py", tc.source)
			if strings.HasPrefix(got, entryReviewPrefix) != (tc.detail != "") || !strings.Contains(got, tc.detail) || strings.Contains(got, "privatePrevious") {
				t.Fatal(got)
			}
		})
	}
}

func TestEntryReviewRespectsDeliveryConditions(t *testing.T) {
	for _, tc := range []struct {
		name, request string
		failed        bool
	}{
		{"single", "Reply exactly SAVED.", false},
		{"conditional", "If incomplete reply only BLOCKED. Reply exactly SAVED.", false},
		{"failed", "Reply exactly SAVED.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReviewTracker(RunOptions{OwnerChat: true}, ProfileForEffort(EffortMedium, 0, 0))
			r.ObserveTool("write_file", `{"path":"solver.py"}`, ToolOutcome{reviewHint: entryReviewPrefix + "Check initial state. "})
			if tc.failed {
				r.timedOutCheck = true
			}
			r.deliveryHint = r.replyHint(tc.request, "SAVED")
			msg, ok := r.NeedsVerification()
			if !ok || !strings.Contains(msg, "Respect the task restrictions") {
				t.Fatal(msg)
			}
			if tc.failed {
				if strings.Contains(msg, entryReviewPrefix) || strings.Contains(msg, "SAVED") || !strings.Contains(msg, "timed out") {
					t.Fatal(msg)
				}
			} else if tc.name == "conditional" {
				if !strings.Contains(msg, conditionalReply) || strings.Contains(msg, "SAVED") {
					t.Fatal(msg)
				}
			} else if !strings.Contains(msg, entryReviewPrefix) || !strings.Contains(msg, "SAVED") || !strings.Contains(msg, "only if permitted") || !strings.Contains(msg, "leave the code alone") {
				t.Fatal(msg)
			}
		})
	}
}

func TestReviewAlternatingFactor(t *testing.T) {
	for _, tc := range []struct {
		name, stmt string
		match      bool
	}{
		{"plus", "follow(i + 1, total + weight * x[i], -weight, count)", true},
		{"minus", "stack.append((new,a-m*x[j], -m))", true},
		{"unused input wins", "stack.append((new,a-m*v[j], -m))", false},
		{"different", "next(i, total + weight * x[i], -weight2)", false},
		{"comment", "call(x) # follow(total + weight * x[i], -weight)", false},
		{"text", "log('total + weight * x[i], -weight')", false},
		{"expression", "call(total - factor*x[i], -factor + 2)", false},
		{"attribute", "call(total - factor*x[i], -factor.next)", false},
		{"unchanged", "call(total - factor*x[i], factor)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "def walk(x, i):\n    if i == 0:\n        return None\n    " + tc.stmt + "\n"
			msg := editReview("module.py", source)
			if strings.Contains(msg, "multiplier") != tc.match || strings.Contains(msg, "weight") || tc.match && (!strings.Contains(msg, "line 4") || !strings.HasPrefix(msg, entryReviewPrefix)) {
				t.Fatal(msg)
			}
		})
	}
}
