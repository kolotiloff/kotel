package localagent

import (
	"strings"
	"testing"
	"unicode/utf8"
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

func TestReadEvidenceNeedsExactVisibleRange(t *testing.T) {
	original := "Showing lines 1-10 of 10 (a.txt):\n" + strings.Repeat("first", 300)
	changed := strings.Replace(original, "first", "other", 1)
	h := []Message{{Role: "tool", Name: "read_file", Content: original}}
	if !previousReadVisible(h, original) || previousReadVisible(h, changed) || previousReadVisible(nil, original) {
		t.Fatal("visible read")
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
