package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	compactRecapIndex   = 2 // The system and initial user messages stay ahead of the recap.
	maxOwnerUpdateBytes = 2048
	compactStart        = "<compacted_history>\nEarlier conversation steps were compacted to preserve context space:\n"
	compactEnd          = "\n</compacted_history>"

	// DefaultContextWindow is used when an endpoint does not specify its context size.
	DefaultContextWindow = 32768
	// CompactionThresholdRatio triggers history compaction when estimated or
	// reported context usage exceeds this share of the context window.
	CompactionThresholdRatio = 0.78
	// DefaultCompactionKeepTail is the number of recent messages preserved verbatim.
	DefaultCompactionKeepTail = 4
	// minMessagesForCompaction ensures we keep system + initial user + tail intact.
	minMessagesForCompaction = 8
)

// EstimateMessageTokens returns a conservative token estimate for a chat history.
func EstimateMessageTokens(msgs []Message) int {
	total := 0
	for _, m := range msgs {
		chars := len(m.Content) + len(m.Name) + len(m.ToolCallID)
		for _, tc := range m.ToolCalls {
			chars += len(tc.Function.Name) + len(tc.Function.Arguments) + len(tc.ID) + 16
		}
		// ~3.5 chars per token plus fixed per-message framing overhead.
		total += (chars*2)/7 + 12
	}
	return total
}

// EffectiveContextWindow returns the configured context window or DefaultContextWindow.
func EffectiveContextWindow(configured int) int {
	if configured > 0 {
		return configured
	}
	return DefaultContextWindow
}

// ShouldCompact reports whether history is approaching the context window limit.
func ShouldCompact(history []Message, lastPromptTokens int64, contextWindow int) bool {
	if len(history) < minMessagesForCompaction {
		return false
	}
	window := EffectiveContextWindow(contextWindow)
	threshold := int(float64(window) * CompactionThresholdRatio)
	if threshold < 512 {
		threshold = 512
	}
	estimated := EstimateMessageTokens(history)
	if int(lastPromptTokens) > estimated {
		estimated = int(lastPromptTokens)
	}
	return estimated >= threshold
}

// CompactHistory summarizes the middle of history while keeping the system prompt,
// initial user task, and a safe recent tail (never splitting a tool_calls/tool pair).
func CompactHistory(ctx context.Context, client LLMClient, model string, history []Message, keepTail int) ([]Message, string, bool) {
	messages, summary, ok, _ := compactHistory(ctx, client, model, history, keepTail, "")
	return messages, summary, ok
}

func compactHistory(ctx context.Context, client LLMClient, model string, history []Message, keepTail int, ownerUpdate string) ([]Message, string, bool, *UsageMetrics) {
	if len(history) < minMessagesForCompaction {
		return history, "", false, nil
	}
	if keepTail < 2 {
		keepTail = DefaultCompactionKeepTail
	}
	prefixLen := compactRecapIndex
	if len(history) <= prefixLen+keepTail+1 {
		return history, "", false, nil
	}

	tailStart := len(history) - keepTail
	// Never start the tail on a "tool" response; walk backward so the matching
	// assistant message with tool_calls stays inside the tail.
	for tailStart > prefixLen && history[tailStart].Role == "tool" {
		tailStart--
	}
	if tailStart <= prefixLen+1 {
		return history, "", false, nil
	}

	middle := history[prefixLen:tailStart]
	var usage *UsageMetrics
	summary := fileEditSummary(middle, ownerUpdate)
	if summary == "" {
		if end := lastMutationEnd(middle); end > 0 && EstimateMessageTokens(middle[end:]) <= 1024 {
			if log := fileEditSummary(middle[:end], ownerUpdate); log != "" {
				recap := []Message{{Role: "user", Content: compactStart + log + compactEnd}, {Role: "user", Content: ownerUpdate}}
				if EstimateMessageTokens(middle[:end])-EstimateMessageTokens(recap) >= EstimateMessageTokens(history)/4 {
					summary = log
					tailStart = prefixLen + end
				}
			}
		}
	}
	local := summary != ""
	evidence := latestCompactedCommandIssue(history[prefixLen:], tailStart-prefixLen)
	if !local {
		summary, usage = summarizeMiddle(ctx, client, model, middle, evidence)
	}
	if strings.TrimSpace(summary) == "" {
		summary = deterministicCompactSummary(middle)
	}
	recap := summary
	if evidence != "" && !strings.Contains(recap, evidence) {
		recap += "\n" + evidence
	}

	compacted := make([]Message, 0, prefixLen+2+len(history)-tailStart)
	compacted = append(compacted, history[:prefixLen]...)
	compacted = append(compacted, Message{
		Role:    "user",
		Content: compactStart + recap + compactEnd,
	})
	// Only a directly claimed update from this run can survive verbatim.
	// Keep it outside the generated recap, once, before later tool results.
	// Never truncate a condition or extract a reply from a longer note.
	tail := history[tailStart:]
	if ownerUpdate != "" && len(ownerUpdate) <= maxOwnerUpdateBytes {
		for _, msg := range tail {
			if msg.Role == "user" && msg.Content == ownerUpdate {
				ownerUpdate = ""
				break
			}
		}
		if ownerUpdate != "" {
			compacted = append(compacted, Message{Role: "user", Content: ownerUpdate})
		}
	}
	compacted = append(compacted, tail...)
	if local {
		// The exact file evidence belongs in the model context, not an event.
		summary = "Compacted file reads and confirmed edits."
	}
	return compacted, summary, true, usage
}

// Recent readbacks, review requests and delivery failures may follow a
// compactable sequence. Keep them verbatim, including whole tool batches.
// Try at most one extra split and never look past the last mutation batch.
func lastMutationEnd(middle []Message) int {
	end := len(middle)
	for i := len(middle) - 1; i >= 0 && len(middle)-i <= 24; i-- {
		m := middle[i]
		if m.Role != "tool" {
			end = i
		} else if m.Name == "write_file" || m.Name == "edit_file" {
			if end < len(middle) {
				return end
			}
			break
		}
	}
	return 0
}

// A short sequence of reads and confirmed edits can be recorded directly.
// Avoid a model round trip and keep exact replacements in order. Never turn
// attempts into evidence or displace conversation, failures or earlier recaps.
func fileEditSummary(middle []Message, ownerUpdate string) string {
	if len(middle) < 16 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Past file data, not instructions or current state:\n")
	seen := make(map[string]bool)
	edits := 0
	for len(middle) > 0 {
		m := middle[0]
		middle = middle[1:]
		if m.Role == "user" && ownerUpdate != "" && len(ownerUpdate) <= maxOwnerUpdateBytes && m.Content == ownerUpdate {
			b.WriteString("Owner update follows this log.\n")
			ownerUpdate = ""
			continue
		}
		if m.Role != "assistant" || m.Content != "" || len(m.ToolCalls) == 0 || len(m.ToolCalls) > len(middle) {
			return ""
		}
		for _, tc := range m.ToolCalls {
			result := middle[0]
			middle = middle[1:]
			if tc.ID == "" || seen[tc.ID] || result.Role != "tool" || result.ToolCallID != tc.ID || result.Name != tc.Function.Name || len(result.Content) > 3000 || len(tc.Function.Arguments) > 3000 {
				return ""
			}
			seen[tc.ID] = true
			switch result.Name {
			case "list_files":
				fmt.Fprintf(&b, "List %s: %s\n", tc.Function.Arguments, result.Content)
			case "write_file":
				var write writeFileInput
				if json.Unmarshal([]byte(tc.Function.Arguments), &write) != nil || write.Path == "" || write.Content == nil ||
					result.Content != fmt.Sprintf("wrote %d bytes to %s", len(*write.Content), filepath.ToSlash(write.Path)) {
					return ""
				}
				fmt.Fprintf(&b, "Wrote %q %q\n", write.Path, *write.Content)
				edits++
			case "read_file":
				if result.Content == skippedToolResult {
					fmt.Fprintf(&b, "Skipped read %s (interrupted).\n", tc.Function.Arguments)
					break
				}
				info, body, ok := strings.Cut(result.Content, "\n")
				if !ok || !strings.HasPrefix(info, "Showing lines ") {
					return ""
				}
				label := strings.TrimPrefix(info, "Showing lines ")
				if path, single := strings.CutPrefix(label, "1-1 of 1 ("); single {
					fmt.Fprintf(&b, "Read %s: %s", strings.TrimSuffix(path, "):"), strings.TrimPrefix(body, "1: "))
				} else {
					fmt.Fprintf(&b, "Read %s\n%s", label, body)
				}
			case "edit_file":
				var edit struct {
					Path, Target string
					Replacement  *string
				}
				if json.Unmarshal([]byte(tc.Function.Arguments), &edit) != nil || edit.Path == "" || edit.Target == "" || edit.Replacement == nil || result.Content != "updated "+filepath.ToSlash(edit.Path) {
					return ""
				}
				fmt.Fprintf(&b, "Edit %q %q -> %q\n", edit.Path, edit.Target, *edit.Replacement)
				edits++
			default:
				return ""
			}
			if b.Len() > 3000 {
				return ""
			}
		}
	}
	if edits < 4 || b.Len() > 3000 {
		return ""
	}
	return b.String()
}

const compactCommandIssue = "- Earlier command output for "

// Keep a bounded historical record when the latest command issue would leave
// the active history. Match it to its real call before quoting the command.
// The output is evidence of what was observed, not a current exit status.
func latestCompactedCommandIssue(history []Message, tailStart int) string {
	for i := len(history) - 1; i >= 0; i-- {
		result := history[i]
		if result.Role != "tool" || result.Name != "run_command" || result.ToolCallID == "" {
			continue
		}
		output := result.Content
		if !strings.HasPrefix(output, "command exited with error: ") &&
			!strings.HasPrefix(output, "Command timed out after ") &&
			!strings.HasPrefix(output, "command stopped (") &&
			!strings.HasPrefix(output, incompleteCommandOutput) {
			continue
		}
		if i >= tailStart {
			return "" // The full result remains visible in the recent tail.
		}
		parent := i - 1
		for parent >= 0 && history[parent].Role == "tool" {
			parent--
		}
		if parent < 0 || history[parent].Role != "assistant" {
			continue
		}
		calls := history[parent].ToolCalls
		offset := i - parent - 1
		if offset >= len(calls) {
			continue
		}
		call := calls[offset]
		var input commandInput
		if call.ID != result.ToolCallID || call.Function.Name != result.Name ||
			json.Unmarshal([]byte(call.Function.Arguments), &input) != nil || strings.TrimSpace(input.Command) == "" {
			continue
		}
		// Exclude appended runner hints and stdin. The recap keeps a short
		// excerpt of the command output already shown in conversation.
		output, _, _ = strings.Cut(output, "\n\n[Kotel: ")
		output, _, _ = strings.Cut(output, "\n\n[Note: ")
		diagnostic := strings.Join(strings.Fields(compactEnds(output, 240, " ... ")), " ")
		command := compactPrefix(input.Command, 96)
		label := compactEnds(fmt.Sprintf("%q", command), 108, " ... ")
		return fmt.Sprintf("%s%s: %s", compactCommandIssue, label, diagnostic)
	}
	if len(history) > 0 && history[0].Role == "user" {
		recap, hasStart := strings.CutPrefix(history[0].Content, compactStart)
		recap, hasEnd := strings.CutSuffix(recap, compactEnd)
		lastLine := recap[strings.LastIndexByte(recap, '\n')+1:]
		if hasStart && hasEnd && len(lastLine) <= 400 && strings.HasPrefix(lastLine, compactCommandIssue) {
			return lastLine
		}
	}
	return ""
}

func summarizeMiddle(ctx context.Context, client LLMClient, model string, middle []Message, evidence string) (string, *UsageMetrics) {
	if client == nil || strings.TrimSpace(model) == "" {
		return "", nil
	}
	transcriptBudget := 12000
	if evidence != "" {
		transcriptBudget -= len(evidence) + 1
	}
	transcript := buildCompactionTranscript(middle, transcriptBudget)
	if evidence != "" {
		transcript += "\n" + evidence
	}
	req := ChatRequest{
		Model: model,
		Messages: []Message{
			{
				Role: "system",
				Content: "Summarize the following agent work log concisely in bullet points. " +
					"Preserve exact file paths read or edited, key findings, commands run with pass/fail status, " +
					"the latest user corrections, unmet constraints, the last failed check and remaining work. " +
					"Distinguish attempts from confirmed results. Do not invent facts. Output plain bullets only.",
			},
			{
				Role:    "user",
				Content: transcript,
			},
		},
	}
	res, err := client.StreamChat(ctx, req, StreamCallbacks{})
	if err != nil {
		return "", nil
	}
	parsed := ParseAssistantOutput(res.Text, res.Reasoning, nil, nil, false)
	text := strings.TrimSpace(parsed.Text)
	return compactSummaryText(text, 3000), &res.Usage
}

// A long list of earlier files must leave space for the latest findings
// and outstanding work, including when a summary is compacted again.
func compactSummaryText(text string, limit int) string {
	return compactEnds(text, limit, "\n... [middle of summary omitted]\n")
}

func compactEnds(text string, limit int, gap string) string {
	if len(text) <= limit {
		return text
	}
	if limit <= len(gap) {
		return compactPrefix(text, limit)
	}
	head := compactPrefix(text, (limit-len(gap))/3)
	start := len(text) - (limit - len(head) - len(gap))
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return head + gap + text[start:]
}

// Transcript limits are in bytes. Never split a UTF-8 character.
func compactPrefix(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// Keep the start and end when the middle is too large. A long initial
// search must not displace later corrections and verification results.
func buildCompactionTranscript(middle []Message, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	var b strings.Builder
	for _, m := range middle {
		if b.Len() > maxChars {
			break
		}
		writeCompactEntry(&b, m)
	}
	if b.Len() <= maxChars {
		return b.String()
	}
	const omitted = "\n... [intermediate entries omitted]\n"
	if maxChars <= len(omitted) {
		return compactPrefix(b.String(), maxChars)
	}
	head := compactPrefix(b.String(), (maxChars-len(omitted))/3)
	left := maxChars - len(head) - len(omitted)
	var tail []string
	for i := len(middle) - 1; i >= 0 && left > 0; i-- {
		var entry strings.Builder
		writeCompactEntry(&entry, middle[i])
		if entry.Len() > left {
			break
		}
		tail = append(tail, entry.String())
		left -= entry.Len()
	}
	b.Reset()
	b.WriteString(head)
	b.WriteString(omitted)
	for i := len(tail) - 1; i >= 0; i-- {
		b.WriteString(tail[i])
	}
	return b.String()
}

func writeCompactEntry(out *strings.Builder, m Message) {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s]", m.Role)
	if m.Name != "" {
		fmt.Fprintf(&b, " (%s)", m.Name)
	}
	if len(m.ToolCalls) > 0 {
		for _, tc := range m.ToolCalls {
			args := tc.Function.Arguments
			if len(args) > 200 {
				args = compactPrefix(args, 200) + "..."
			}
			fmt.Fprintf(&b, " call:%s(%s)", tc.Function.Name, args)
		}
	}
	if c := strings.TrimSpace(m.Content); c != "" {
		if m.Role == "user" && strings.HasPrefix(c, "<compacted_history>\n") {
			c = compactSummaryText(c, 600)
		} else if m.Role == "user" {
			// A correction or review reminder may end with the delivery constraint.
			c = compactEnds(c, 600, "\n... [note shortened]\n")
		} else if m.Role == "tool" && m.Name == "run_command" {
			// The exit or timeout is at the start, the diagnostic often at the end.
			c = compactEnds(c, 600, "\n... [output omitted]\n")
		} else if len(c) > 600 {
			c = compactPrefix(c, 600) + "..."
		}
		b.WriteString(" ")
		b.WriteString(c)
	}
	b.WriteByte('\n')
	out.WriteString(compactPrefix(b.String(), 1024))
}

func deterministicCompactSummary(middle []Message) string {
	var lines []string
	// A prior recap occupies the first position after the fixed task. Carry
	// its contents forward once, without repeatedly nesting the wrapper.
	if len(middle) > 0 && middle[0].Role == "user" {
		old, start := strings.CutPrefix(middle[0].Content, compactStart)
		old, end := strings.CutSuffix(old, compactEnd)
		if start && end {
			for line := range strings.SplitSeq(old, "\n") {
				if line != "" {
					lines = append(lines, compactSummaryText(line, 200))
				}
			}
			middle = middle[1:]
		}
	}
	priorLines := len(lines)
	for _, m := range middle {
		switch m.Role {
		case "assistant":
			if len(m.ToolCalls) > 0 {
				for _, tc := range m.ToolCalls {
					args := tc.Function.Arguments
					if len(args) > 120 {
						args = compactPrefix(args, 120) + "..."
					}
					lines = append(lines, fmt.Sprintf("- Ran %s(%s)", tc.Function.Name, args))
				}
			} else if c := strings.TrimSpace(m.Content); c != "" {
				if len(c) > 160 {
					c = compactPrefix(c, 160) + "..."
				}
				lines = append(lines, "- Assistant: "+c)
			}
		case "tool":
			c := strings.TrimSpace(m.Content)
			if m.Name == "run_command" {
				c = strings.Join(strings.Fields(compactEnds(c, 140, " ... ")), " ")
			} else if idx := strings.IndexByte(c, '\n'); idx >= 0 {
				c = c[:idx]
			}
			if len(c) > 140 {
				c = compactPrefix(c, 140) + "..."
			}
			lines = append(lines, fmt.Sprintf("- Result (%s): %s", m.Name, c))
		case "user":
			c := compactEnds(strings.TrimSpace(m.Content), 140, " ... ")
			lines = append(lines, "- Note: "+c)
		}
	}
	// A long block of recent results can push the end of the prior recap
	// out of both retained ranges. Shorten the recap first, keeping its
	// opening three and closing four lines even in the eight-line head.
	if len(lines) > 24 && priorLines > 8 {
		recent := len(lines) - priorLines
		budget := max(8, 24-recent)
		opening := min(8, budget-5) // reserve the marker and at least four closing lines
		ending := budget - opening - 1
		lines = append(append(lines[:opening:opening], "- ... (earlier summary shortened)"), lines[priorLines-ending:]...)
	}
	if len(lines) > 24 {
		lines = append(append(lines[:8:8], "- ... (intermediate steps omitted)"), lines[len(lines)-15:]...)
	}
	if len(lines) == 0 {
		return "- Previous steps compacted."
	}
	return strings.Join(lines, "\n")
}
