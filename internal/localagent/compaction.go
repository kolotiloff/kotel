package localagent

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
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
	messages, summary, ok, _ := compactHistory(ctx, client, model, history, keepTail)
	return messages, summary, ok
}

func compactHistory(ctx context.Context, client LLMClient, model string, history []Message, keepTail int) ([]Message, string, bool, *UsageMetrics) {
	if len(history) < minMessagesForCompaction {
		return history, "", false, nil
	}
	if keepTail < 2 {
		keepTail = DefaultCompactionKeepTail
	}
	prefixLen := 2 // system prompt + initial user prompt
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
	summary, usage := summarizeMiddle(ctx, client, model, middle)
	if strings.TrimSpace(summary) == "" {
		summary = deterministicCompactSummary(middle)
	}

	compacted := make([]Message, 0, prefixLen+1+len(history)-tailStart)
	compacted = append(compacted, history[:prefixLen]...)
	compacted = append(compacted, Message{
		Role:    "user",
		Content: "<compacted_history>\nEarlier conversation steps were compacted to preserve context space:\n" + summary + "\n</compacted_history>",
	})
	compacted = append(compacted, history[tailStart:]...)
	return compacted, summary, true, usage
}

func summarizeMiddle(ctx context.Context, client LLMClient, model string, middle []Message) (string, *UsageMetrics) {
	if client == nil || strings.TrimSpace(model) == "" {
		return "", nil
	}
	transcript := buildCompactionTranscript(middle, 12000)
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
	if len(text) <= limit {
		return text
	}
	const gap = "\n... [middle of summary omitted]\n"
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
			if idx := strings.IndexByte(c, '\n'); idx >= 0 {
				c = c[:idx]
			}
			if len(c) > 140 {
				c = compactPrefix(c, 140) + "..."
			}
			lines = append(lines, fmt.Sprintf("- Result (%s): %s", m.Name, c))
		case "user":
			c := strings.TrimSpace(m.Content)
			if len(c) > 140 {
				c = compactPrefix(c, 140) + "..."
			}
			lines = append(lines, "- Note: "+c)
		}
	}
	if len(lines) > 24 {
		lines = append(append(lines[:8:8], "- ... (intermediate steps omitted)"), lines[len(lines)-15:]...)
	}
	if len(lines) == 0 {
		return "- Previous steps compacted."
	}
	return strings.Join(lines, "\n")
}
