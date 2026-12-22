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
