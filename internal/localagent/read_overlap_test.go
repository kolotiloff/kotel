package localagent

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func pairedFileRead(path string, first, last int, body []string) []Message {
	in := readFileInput{Path: path, StartLine: first, EndLine: last}
	args, _ := json.Marshal(in)
	raw := (&Toolbox{}).readFileLines(in, "", []byte(strings.Join(body, "\n")))
	// Endpoints can reuse a call ID in a later assistant turn.
	call := ToolCall{ID: "call_1", Function: ToolFunction{Name: "read_file", Arguments: string(args)}}
	return []Message{
		{Role: "assistant", ToolCalls: []ToolCall{call}},
		{Role: "tool", ToolCallID: call.ID, Name: "read_file", Content: raw.Output},
	}
}

func TestOverlappingReadsUseVisibleRows(t *testing.T) {
	rows := make([]string, 10)
	for i := range rows {
		rows[i] = fmt.Sprintf("status %d %s", i+1, strings.Repeat("x", 80))
	}
	a := pairedFileRead("file", 1, 6, rows)
	old := rows[3]
	rows[3] = "changed bytes\r"
	b := pairedFileRead("file", 3, 8, rows)
	const suffix = "\n\n[Kotel: Test hint]\n9: never supplied by this read"
	b[1].Content += suffix
	history := append(a, b...)
	var view fileReadView
	firstView := view.project(history[:2])
	last := view.project(history)[3].Content
	if !strings.Contains(last, "Lines 3-3 unchanged") || !strings.Contains(last, "Lines 5-6 unchanged") ||
		!strings.Contains(last, "4: changed bytes\r\n") || !strings.Contains(last, "8: "+rows[7]+"\n") ||
		!strings.HasSuffix(last, partialReadFooter+suffix) {
		t.Fatalf("incorrect overlap:\n%s", last)
	}
	if firstView[1].Content != a[1].Content || history[3].Content != b[1].Content || history[3].Content == last {
		t.Fatal("projection changed a previous message or the canonical result")
	}
	rows[3] = old
	c := pairedFileRead("file", 4, 9, rows)
	last = view.project(append(history, c...))[5].Content
	if !strings.Contains(last, "4: "+old+"\n") || !strings.Contains(last, "9: "+rows[8]+"\n") {
		t.Fatalf("a reversion or previously unread row was omitted:\n%s", last)
	}

	// Simulate restoring the surviving pairs from the durable journal.
	var restored fileReadView
	if got := restored.project(b)[1].Content; got != b[1].Content {
		t.Fatal("missing source read must restore the whole result, including hints")
	}
	otherFile := pairedFileRead("other", 3, 8, rows)
	if got := restored.project(append(b, otherFile...))[3].Content; got != otherFile[1].Content {
		t.Fatal("another path supplied source lines")
	}
}

func TestOverlappingReadsRequirePairedEvidence(t *testing.T) {
	rows := []string{strings.Repeat("a", 160), strings.Repeat("b", 160), "end"}
	for _, kind := range []string{"user", "missing call", "different path", "wrong ID", "abbreviated", "virtual command", "virtual attachment"} {
		t.Run(kind, func(t *testing.T) {
			path := "file"
			switch kind {
			case "virtual command":
				path = commandOutputPrefix + "one"
			case "virtual attachment":
				path = NativeAttachmentPrefix + "one"
			}
			a := pairedFileRead(path, 1, 2, rows)
			switch kind {
			case "user":
				a[0].Role = "user"
			case "missing call":
				a = a[1:]
			case "different path":
				a[0].ToolCalls[0].Function.Arguments = `{"path":"other"}`
			case "wrong ID":
				a[1].ToolCallID = "missing"
			case "abbreviated":
				a[1].Content = "Showing lines 1-2 of 3 (file):\nThis range is unchanged. Use the identical read_file result above."
			}
			b := pairedFileRead(path, 2, 3, rows)
			var view fileReadView
			seen := view.project(append(a, b...))
			if got := seen[len(seen)-1].Content; got != b[1].Content {
				t.Fatalf("unproven reference:\n%s", got)
			}
		})
	}
}

func TestOverlappingReadsKeepSmallRowsAndForgetTruncatedTail(t *testing.T) {
	rows := []string{"", "\r", strings.Repeat("z", 200)}
	var view fileReadView
	full := pairedFileRead("a", 1, 3, rows)
	small := pairedFileRead("a", 1, 2, rows)
	history := append(full, small...)
	if got := view.project(history)[3].Content; got != small[1].Content {
		t.Fatal("a reference expanded two short rows")
	}
	shortened := pairedFileRead("a", 1, 1, rows[:1])
	history = append(history, shortened...)
	regrown := pairedFileRead("a", 2, 3, rows)
	history = append(history, regrown...)
	if got := view.project(history)[7].Content; got != regrown[1].Content {
		t.Fatal("rows truncated from the file supplied evidence after regrowth")
	}
}
