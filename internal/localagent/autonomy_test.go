package localagent

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

func TestRetainRecentFailureAcrossCompaction(t *testing.T) {
	h := []Message{{Role: "user", Content: "initial constraint"}}
	for i := 0; i < 55; i++ {
		h = append(h, Message{Role: "tool", Name: "read_file", Content: strings.Repeat("текст", 90)})
	}
	h = append(h, Message{Role: "user", Content: "new requirement"}, Message{Role: "tool", Name: "run_command", Content: "FAILED edge case 42"})
	for _, s := range []string{buildCompactionTranscript(h, 12000), deterministicCompactSummary(h)} {
		if len(s) > 12000 || !utf8.ValidString(s) || !strings.Contains(s, "initial constraint") || !strings.Contains(s, "new requirement") || !strings.Contains(s, "FAILED edge case 42") {
			t.Fatal(len(s))
		}
	}
}

func TestCompactionRetainsFailureBetweenReads(t *testing.T) {
	const update = "Owner correction: revise the report only after the current check."
	const failure = "FAIL refund with a missing receipt"
	const command = "go test ./billing"
	const privateInput = "fixture-input-excluded-from-recap"
	history := []Message{{Role: "system", Content: "instructions"}, {Role: "user", Content: "original task"}}
	for i := range 50 {
		name, args := "read_file", fmt.Sprintf(`{"path":"file-%02d.txt"}`, i)
		output := "Showing lines 1-8 of 8:\n" + strings.Repeat("test file output\n", 36)
		if i == 19 || i == 49 {
			name, args = "run_command", fmt.Sprintf(`{"command":%q,"stdin":%q}`, command, privateInput)
			output = "ok github.com/example/billing"
		}
		if i == 19 {
			output = "command exited with error: exit status 1\n" + strings.Repeat("test runner output\n", 30) + failure
		}
		if i == 31 {
			history = append(history, Message{Role: "user", Content: update})
		}
		id := fmt.Sprintf("call-%02d", i)
		history = append(history,
			Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id, Function: ToolFunction{Name: name, Arguments: args}}}},
			Message{Role: "tool", ToolCallID: id, Name: name, Content: output},
		)
	}
	for _, name := range []string{"fallback", "generated"} {
		t.Run(name, func(t *testing.T) {
			var client LLMClient
			model := &scriptedClient{turns: []ChatResult{{Text: "Reviewed the files."}}}
			if name == "generated" {
				client = model
			}
			compacted, summary, ok, _ := compactHistory(t.Context(), client, "fixture", history, 4, update)
			if !ok || len(compacted) != 8 || !reflect.DeepEqual(compacted[:2], history[:2]) ||
				compacted[3].Content != update || !reflect.DeepEqual(compacted[4:], history[len(history)-4:]) {
				t.Fatal("compaction changed the fixed prefix, owner correction or complete recent tool pairs")
			}
			recap := compacted[2].Content
			for _, text := range []string{"Earlier command output", command, "exit status 1", failure} {
				if !strings.Contains(recap, text) {
					t.Errorf("compacted history lost %q", text)
				}
			}
			if strings.Contains(recap, privateInput) || strings.Count(recap, "Earlier command output") != 1 {
				t.Fatal("command recap included stdin or repeated historical output")
			}
			if name == "generated" {
				if len(model.calls) != 1 {
					t.Fatal("expected one summary request")
				}
				transcript := model.calls[0].Messages[1].Content
				if len(transcript) > 12000 || !strings.Contains(transcript, failure) || strings.Contains(summary, failure) {
					t.Fatal("the model transcript must retain bounded evidence without copying raw evidence to the event")
				}
			}
		})
	}
}

func TestCompactionKeepsIncompleteCommandThroughAnotherRecap(t *testing.T) {
	const diagnostic = "Command output did not close after the shell exited. The result is unconfirmed."
	history := []Message{
		{Role: "system", Content: "instructions"},
		{Role: "user", Content: "original task"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "check", Function: ToolFunction{
			Name: "run_command", Arguments: `{"command":"go test ./billing"}`,
		}}}},
		{Role: "tool", Name: "run_command", ToolCallID: "check", Content: diagnostic},
	}
	for i := 0; i < 2; i++ {
		for range 12 {
			history = append(history, Message{Role: "assistant", Content: strings.Repeat("routine step ", 40)})
		}
		client := &scriptedClient{turns: []ChatResult{{Text: "Checked the project."}}}
		var compacted bool
		history, _, compacted, _ = compactHistory(t.Context(), client, "fixture", history, 4, "")
		if !compacted || !strings.Contains(history[2].Content, "go test ./billing") ||
			!strings.Contains(history[2].Content, diagnostic) {
			t.Fatalf("recap %d lost incomplete command evidence: %q", i+1, history[2].Content)
		}
	}
}

func TestReadEvidenceNeedsExactVisibleRange(t *testing.T) {
	original := "Showing lines 1-10 of 10 (a.txt):\n" + strings.Repeat("first", 300)
	changed := strings.Replace(original, "first", "other", 1)
	h := []Message{{Role: "tool", Name: "read_file", Content: original}}
	if !previousReadVisible(h, original) || previousReadVisible(h, changed) || previousReadVisible(nil, original) {
		t.Fatal("visible read")
	}
	h[0].Content += "\n\n" + tasknotes.PendingHint
	if !previousReadVisible(h, original) || previousReadVisible(h, changed) {
		t.Fatal("task note reminder altered the visible read")
	}
	h = append(h, Message{Role: "tool", Name: "read_file", Content: changed})
	if previousReadVisible(h, original) || !previousReadVisible(h, changed) {
		t.Fatal("stale read")
	}
}

func TestFallbackPreservesPriorSummary(t *testing.T) {
	previous := "keep the interface\n" + strings.Repeat("履歴📝", 220) + "\nFAILED edge case 42"
	h := []Message{
		{Role: "system", Content: "instructions"},
		{Role: "user", Content: "original task"},
		{Role: "user", Content: "<compacted_history>\nEarlier conversation steps were compacted to preserve context space:\n" + previous + "\n</compacted_history>"},
		{Role: "user", Content: "new constraint"},
	}
	for i := 0; i < 4; i++ {
		h = append(h, Message{Role: "assistant", Content: "recent step"})
	}
	_, summary, ok := CompactHistory(t.Context(), nil, "", h, 4)
	if !ok || !utf8.ValidString(summary) || len(summary) > 650 || !strings.Contains(summary, "keep the interface") || !strings.Contains(summary, "FAILED edge case 42") || !strings.Contains(summary, "new constraint") {
		t.Fatalf("fallback lost earlier evidence or exceeded budget: %q", summary)
	}
}

func TestRepeatedCompactionWithoutSummaryProvider(t *testing.T) {
	h := []Message{
		{Role: "system", Content: "instructions"},
		{Role: "user", Content: "original task"},
		{Role: "user", Content: "keep the interface"},
		{Role: "assistant", Content: strings.Repeat("履歴📝", 50)},
		{Role: "tool", Name: "run_command", Content: "FAILED edge case 42"},
	}
	for i := 0; i < 4; i++ {
		for j := 0; j < 5; j++ {
			h = append(h, Message{Role: "user", Content: strings.Repeat("📝", 60)})
		}
		next, summary, ok := CompactHistory(t.Context(), nil, "", h, 4)
		if !ok || !utf8.ValidString(summary) || !strings.Contains(summary, "keep the interface") || !strings.Contains(summary, "FAILED edge case 42") {
			t.Fatalf("fallback %d lost earlier evidence: %q", i, summary)
		}
		h = next
	}
}

func TestFallbackBoundsManyPriorLines(t *testing.T) {
	previous := "initial constraint\n" + strings.Repeat(strings.Repeat("履歴📝", 40)+"\n", 50) + "last failed check"
	h := []Message{
		{Role: "user", Content: compactStart + previous + compactEnd},
		{Role: "user", Content: "new constraint"},
	}
	summary := deterministicCompactSummary(h)
	if len(summary) > 24*201 || !utf8.ValidString(summary) || strings.Contains(summary, "<compacted_history>") ||
		!strings.Contains(summary, "initial constraint") || !strings.Contains(summary, "last failed check") || !strings.HasSuffix(summary, "new constraint") {
		t.Fatalf("unexpected %d-byte recap", len(summary))
	}
}

func TestCompactCommandKeepsDiagnosticTail(t *testing.T) {
	for _, status := range []string{"command exited with error: exit status 1", "Command timed out after 2m0s."} {
		for _, log := range []string{"", strings.Repeat("履歴📝\n", 300)} {
			h := []Message{{Role: "tool", Name: "run_command", Content: status + "\n" + log + "FAILED boundary at 42"}}
			for name, got := range map[string]string{
				"transcript": buildCompactionTranscript(h, 12000),
				"fallback":   deterministicCompactSummary(h),
			} {
				if !strings.Contains(got, status) || !strings.Contains(got, "FAILED boundary at 42") || !utf8.ValidString(got) || len(got) > 630 {
					t.Errorf("%s lost command evidence or exceeded budget: %q", name, got)
				}
				if name == "fallback" && (len(got) > 170 || strings.ContainsAny(got, "\r\n")) {
					t.Errorf("fallback must stay on one bounded line: %q", got)
				}
			}
		}
	}
}

func TestCompactionCanRecoverCommandOutputReference(t *testing.T) {
	var logs commandOutputStore
	var command commandCapture
	command.Write([]byte(strings.Repeat("diagnostic in test output\n", 200)))
	logs.finish(&command)
	recap := Message{Role: "user", Content: compactStart + "Build finished." + compactEnd}
	logs.remindAfterCompaction(&recap)
	logs.remindAfterCompaction(&recap)
	index := logs.read(readFileInput{Path: commandOutputPrefix})
	ref := logs.saved[0].ref
	if strings.Count(recap.Content, commandOutputPrefix) != 1 || strings.Contains(recap.Content, ref) ||
		!strings.Contains(index.Output, ref) || !strings.Contains(logs.read(readFileInput{Path: ref, StartLine: 30, EndLine: 30}).Output, "30: diagnostic") {
		t.Fatalf("missing compacted command output: %q, %q", recap.Content, index.Output)
	}
}

func TestLongCorrectionKeepsFinalConstraint(t *testing.T) {
	const end = "Ответь только ГОТОВО"
	note := "Amend the task. " + strings.Repeat("履歴📝\n", 300) + end
	h := []Message{{Role: "user", Content: note}}
	for name, text := range map[string]string{
		"transcript": buildCompactionTranscript(h, 12000),
		"fallback":   deterministicCompactSummary(h),
	} {
		if !utf8.ValidString(text) || len(text) > 610 || !strings.Contains(text, "Amend the task.") || !strings.Contains(text, end) {
			t.Errorf("%s lost a correction or exceeded budget (%d bytes)", name, len(text))
		}
		if name == "fallback" && len(text) > 150 {
			t.Errorf("oversized fallback note (%d bytes)", len(text))
		}
	}
}

func TestFallbackKeepsPriorEndingAlongsideRecentResults(t *testing.T) {
	previous := "original constraint\n" + strings.Repeat("earlier work\n", 30) +
		"updated reply format\nlast failed check\nremaining work"
	for _, count := range []int{1, 14, 15, 16, 40} {
		h := []Message{{Role: "user", Content: compactStart + previous + compactEnd}}
		for range count {
			h = append(h, Message{Role: "tool", Name: "read_file", Content: "ok"})
		}
		h = append(h, Message{Role: "user", Content: "new instruction"})
		summary := deterministicCompactSummary(h)
		if len(strings.Split(summary, "\n")) > 24 || !strings.HasPrefix(summary, "original constraint") ||
			!strings.Contains(summary, "updated reply format\nlast failed check\nremaining work") ||
			!strings.HasSuffix(summary, "new instruction") {
			t.Errorf("%d recent results lost recap boundaries: %q", count, summary)
		}
	}
}

func TestCompactionDoesNotRepeatRecentOwnerUpdate(t *testing.T) {
	const update = "Check the result first."
	h := []Message{
		{Role: "system"}, {Role: "user"}, {Role: "assistant"}, {Role: "user", Content: "old"},
		{Role: "assistant"}, {Role: "user", Content: update}, {Role: "assistant"}, {Role: "tool", Content: "check failed"},
	}
	got, _, ok, _ := compactHistory(t.Context(), nil, "", h, 4, update)
	if !ok || len(got) != 7 || got[4].Content != update || got[6].Content != "check failed" {
		t.Fatal("recent update or evidence duplicated or lost")
	}
}

func TestCompactConfirmedFileEdits(t *testing.T) {
	const update = "Check the last change. On success reply OK."
	var mid []Message
	for i := 0; i < 8; i++ {
		id := string(rune('a' + i))
		fn := ToolFunction{Name: "read_file", Arguments: `{"path":"data"}`}
		output := "Showing lines 1-1 of 1 (data):\n1: старое\n"
		if i%2 != 0 {
			fn = ToolFunction{Name: "edit_file", Arguments: `{"path":"data","target":"старое","replacement":"новое"}`}
			output = "updated data"
		}
		mid = append(mid, Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id, Function: fn}}}, Message{Role: "tool", ToolCallID: id, Name: fn.Name, Content: output})
		if i == 1 {
			mid = append(mid, Message{Role: "user", Content: update})
		}
	}
	history := append([]Message{{Role: "system", Content: "system"}, {Role: "user", Content: "start"}}, mid...)
	history = append(history, Message{Role: "assistant", Content: "proposal"}, Message{Role: "user", Content: "review"})
	client := &scriptedClient{turns: []ChatResult{{Text: "ordinary recap"}}}
	got, notice, ok, usage := compactHistory(t.Context(), client, "mock", history, 2, update)
	if !ok || usage != nil || len(client.calls) != 0 || len(got) != 6 || got[3].Content != update || got[5].Content != "review" || strings.Count(got[2].Content, `"старое" -> "новое"`) != 4 || strings.Contains(notice, "новое") {
		t.Fatalf("unexpected compacted history: %+v, event %q", got, notice)
	}
	for _, tc := range []struct {
		name   string
		index  int
		change func(*Message)
	}{
		{"failed edit", 3, func(m *Message) { m.Content = "target not found" }},
		{"other file", 3, func(m *Message) { m.Content = "updated other" }},
		{"truncated read", 1, func(m *Message) { m.Content = "read error" }},
		{"other note", 4, func(m *Message) { m.Content = "stop" }},
		{"mismatched id", 3, func(m *Message) { m.ToolCallID = "a" }},
		{"assistant note", 0, func(m *Message) { m.Content = "warning" }},
		{"command", 0, func(m *Message) { m.ToolCalls = []ToolCall{{ID: "a", Function: ToolFunction{Name: "run_command"}}} }},
		{"over budget", 1, func(m *Message) { m.Content += strings.Repeat("x", 2800) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := append([]Message(nil), mid...)
			tc.change(&v[tc.index])
			if s := fileEditSummary(v, update); s != "" {
				t.Fatal(s)
			}
		})
	}
	if fileEditSummary(mid[:len(mid)-1], update) != "" || fileEditSummary(mid, "") != "" {
		t.Fatal("lost result or owner note")
	}
	history[5].Content = "target not found"
	fallback, _, _, _ := compactHistory(t.Context(), client, "mock", history, 2, update)
	if len(client.calls) != 1 || !strings.Contains(fallback[2].Content, "ordinary recap") {
		t.Fatal("did not preserve normal fallback")
	}
}

func TestCompactMixedWritesAndPreserveReview(t *testing.T) {
	const update = "Check the result again."
	history := []Message{{Role: "system", Content: "system"}, {Role: "user", Content: "task"}}
	for i := 0; i < 8; i++ {
		id := string(rune('a' + i))
		fn := ToolFunction{Name: "write_file", Arguments: `{"path":"file","content":"да"}`}
		output := "wrote 4 bytes to file"
		if i == 1 {
			fn = ToolFunction{Name: "read_file", Arguments: `{"path":"file"}`}
			output = skippedToolResult
		}
		history = append(history, Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id, Function: fn}}}, Message{Role: "tool", ToolCallID: id, Name: fn.Name, Content: output})
	}
	// A read in the last write batch must stay with that batch.
	history[len(history)-2].ToolCalls = append(history[len(history)-2].ToolCalls, ToolCall{ID: "read", Function: ToolFunction{Name: "read_file", Arguments: `{"path":"file"}`}})
	history = append(history, Message{Role: "tool", ToolCallID: "read", Name: "read_file", Content: "Showing lines 1-1 of 1 (file):\n1: да\n"})
	tail := []Message{
		{Role: "user", Content: update},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "report", Function: ToolFunction{Name: "report"}}}},
		{Role: "tool", ToolCallID: "report", Name: "report", Content: "Delivery failed"},
		{Role: "assistant", Content: "proposal"}, {Role: "user", Content: "review"},
	}
	history = append(history, tail...)
	client := &scriptedClient{}
	got, notice, ok, usage := compactHistory(t.Context(), client, "mock", history, 2, update)
	if !ok || usage != nil || len(client.calls) != 0 || len(got) != 3+len(tail) || !reflect.DeepEqual(got[3:], tail) || strings.Count(got[2].Content, `Wrote "file" "да"`) != 7 || !strings.Contains(got[2].Content, "Skipped read") || !strings.Contains(got[2].Content, "Read file: да") || strings.Contains(notice, "да") {
		t.Fatalf("unexpected compaction %+v, event %q", got, notice)
	}
	for _, tc := range []struct {
		index   int
		content string
	}{
		{3, "wrote 2 bytes to file"}, {3, "wrote 4 bytes to other"}, {3, skippedToolResult}, {5, "read failed"}, {len(history) - 3, strings.Repeat("x", 6000)},
	} {
		bad := append([]Message(nil), history...)
		bad[tc.index].Content = tc.content
		client := &scriptedClient{turns: []ChatResult{{Text: "ordinary recap"}}}
		got, _, _, _ := compactHistory(t.Context(), client, "mock", bad, 2, update)
		if len(client.calls) != 1 || !strings.Contains(got[2].Content, "ordinary recap") {
			t.Fatalf("expected fallback at %d", tc.index)
		}
	}
}
