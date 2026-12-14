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
