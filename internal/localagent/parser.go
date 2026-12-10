package localagent

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParsedResponse is the normalized result of one assistant turn after separating
// reasoning blocks and validating tool calls against the allowed tool set.
type ParsedResponse struct {
	Text      string
	Reasoning string
	ToolCalls []ToolCall
	Rejected  []string
}

// ParseAssistantOutput separates <think>...</think> blocks from visible text,
// validates structured tool_calls against knownTools, and optionally extracts
// text-embedded <tool_call>...</tool_call> blocks only when allowTextCalls is
// true and the tags appear outside <think> blocks and fenced code blocks.
func ParseAssistantOutput(rawText, rawReasoning string, structured []ToolCall, knownTools map[string]bool, allowTextCalls bool) ParsedResponse {
	visible, extractedThink := splitThinkBlocks(rawText)
	reasoning := strings.TrimSpace(rawReasoning)
	if extractedThink != "" {
		if reasoning != "" {
			reasoning += "\n" + extractedThink
		} else {
			reasoning = extractedThink
		}
	}

	var out ParsedResponse
	out.Reasoning = reasoning

	// Validate structured tool calls first.
	for i, tc := range structured {
		name := strings.TrimSpace(tc.Function.Name)
		if name == "" || !knownTools[name] {
			out.Rejected = append(out.Rejected, fmt.Sprintf("unknown tool %q", name))
			continue
		}
		args := strings.TrimSpace(tc.Function.Arguments)
		if args == "" {
			args = "{}"
		}
		if !json.Valid([]byte(args)) {
			out.Rejected = append(out.Rejected, fmt.Sprintf("invalid JSON arguments for tool %q", name))
			continue
		}
		id := strings.TrimSpace(tc.ID)
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{
			ID:   id,
			Type: "function",
			Function: ToolFunction{
				Name:      name,
				Arguments: args,
			},
		})
	}

	// Only attempt text-based <tool_call> extraction when explicitly opted in
	// and no structured tool calls were returned.
	if allowTextCalls && len(out.ToolCalls) == 0 && strings.Contains(visible, "<tool_call>") {
		cleaned, textCalls, rejected := extractTextToolCalls(visible, knownTools)
		visible = cleaned
		out.ToolCalls = append(out.ToolCalls, textCalls...)
		out.Rejected = append(out.Rejected, rejected...)
	}

	out.Text = strings.TrimSpace(visible)
	return out
}

// splitThinkBlocks extracts <think>...</think> blocks from raw text without
// touching fenced code blocks.
func splitThinkBlocks(s string) (visible, think string) {
	if !strings.Contains(s, "<think>") {
		return s, ""
	}
	var vis, th strings.Builder
	i := 0
	inFence := false
	for i < len(s) {
		if isLineStart(s, i) && strings.HasPrefix(s[i:], "```") {
			inFence = !inFence
			vis.WriteString("```")
			i += 3
			continue
		}
		if !inFence && strings.HasPrefix(s[i:], "<think>") {
			end := strings.Index(s[i+7:], "</think>")
			if end >= 0 {
				if th.Len() > 0 {
					th.WriteByte('\n')
				}
				th.WriteString(strings.TrimSpace(s[i+7 : i+7+end]))
				i = i + 7 + end + len("</think>")
				continue
			}
			// Unclosed <think>: treat remainder as reasoning, never as tool call.
			if th.Len() > 0 {
				th.WriteByte('\n')
			}
			th.WriteString(strings.TrimSpace(s[i+7:]))
			break
		}
		vis.WriteByte(s[i])
		i++
	}
	return vis.String(), strings.TrimSpace(th.String())
}

// extractTextToolCalls parses <tool_call>{...}</tool_call> tags that appear
// outside fenced code blocks. Tags inside ``` code fences stay untouched text.
func extractTextToolCalls(s string, knownTools map[string]bool) (string, []ToolCall, []string) {
	var cleaned strings.Builder
	var calls []ToolCall
	var rejected []string

	i := 0
	inFence := false
	callNum := 0
	for i < len(s) {
		if isLineStart(s, i) && strings.HasPrefix(s[i:], "```") {
			inFence = !inFence
			cleaned.WriteString("```")
			i += 3
			continue
		}
		if !inFence && strings.HasPrefix(s[i:], "<tool_call>") {
			const openTag = "<tool_call>"
			const closeTag = "</tool_call>"
			end := strings.Index(s[i+len(openTag):], closeTag)
			if end < 0 {
				// Incomplete tag — keep as text, never execute partial calls.
				cleaned.WriteString(s[i:])
				break
			}
			payload := strings.TrimSpace(s[i+len(openTag) : i+len(openTag)+end])
			var parsed struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
				rejected = append(rejected, "malformed text tool_call JSON")
				cleaned.WriteString(s[i : i+len(openTag)+end+len(closeTag)])
				i += len(openTag) + end + len(closeTag)
				continue
			}
			name := strings.TrimSpace(parsed.Name)
			if !knownTools[name] {
				rejected = append(rejected, fmt.Sprintf("unknown text tool %q", name))
				cleaned.WriteString(s[i : i+len(openTag)+end+len(closeTag)])
				i += len(openTag) + end + len(closeTag)
				continue
			}
			args := strings.TrimSpace(string(parsed.Arguments))
			if args == "" || args == "null" {
				args = "{}"
			}
			// Some engines encode arguments as a JSON string inside JSON.
			if len(args) > 0 && args[0] == '"' {
				var unquoted string
				if err := json.Unmarshal([]byte(args), &unquoted); err == nil && json.Valid([]byte(unquoted)) {
					args = unquoted
				}
			}
			if !json.Valid([]byte(args)) {
				rejected = append(rejected, fmt.Sprintf("invalid arguments for text tool %q", name))
				cleaned.WriteString(s[i : i+len(openTag)+end+len(closeTag)])
				i += len(openTag) + end + len(closeTag)
				continue
			}
			callNum++
			calls = append(calls, ToolCall{
				ID:   fmt.Sprintf("text_call_%d", callNum),
				Type: "function",
				Function: ToolFunction{
					Name:      name,
					Arguments: args,
				},
			})
			i += len(openTag) + end + len(closeTag)
			continue
		}
		cleaned.WriteByte(s[i])
		i++
	}
	return cleaned.String(), calls, rejected
}

func isLineStart(s string, idx int) bool {
	return idx == 0 || s[idx-1] == '\n'
}
