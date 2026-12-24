package localagent

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// Responses streams end with response.completed. Do not retain text or
// private reasoning. The terminal response carries all items and usage.
func decodeHarnessResponses(source io.Reader, started time.Time) (ChatResult, error) {
	scan := bufio.NewScanner(source)
	scan.Buffer(make([]byte, 64<<10), 16<<20)
	var first time.Time
	for scan.Scan() {
		raw, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		var e struct {
			Type     string
			Response struct {
				Status string
				Output []struct {
					Type, Namespace, Name, Arguments string
					CallID                           string `json:"call_id"`
				}
				Usage struct {
					Input         int64           `json:"input_tokens"`
					Output        int64           `json:"output_tokens"`
					OutputDetails json.RawMessage `json:"output_tokens_details"`
					Details       struct {
						Cached int64 `json:"cached_tokens"`
					} `json:"input_tokens_details"`
				}
			}
		}
		if json.Unmarshal([]byte(raw), &e) != nil {
			return ChatResult{}, errors.New("invalid response event")
		}
		var r ChatResult
		u := e.Response.Usage
		r.Usage = UsageMetrics{PromptTokens: u.Input, CachedTokens: u.Details.Cached, CompletionTokens: u.Output,
			ReasoningTokens: reportedReasoning(u.OutputDetails, u.Output)}
		switch e.Type {
		case "response.failed", "response.incomplete", "error":
			return r, incompleteAnswer
		case "response.completed":
			if e.Response.Status != "completed" {
				return r, incompleteAnswer
			}

			for _, item := range e.Response.Output {
				if item.Type == "function_call" || item.Type == "custom_tool_call" {
					// Code mode reports the operations inside a script separately.
					// Never retain the script itself or infer what it executed.
					name := item.Name
					if item.Namespace == "functions" && (name == "exec" || name == "wait") {
						name = "functions." + name
					}
					r.ToolCalls = append(r.ToolCalls, ToolCall{ID: item.CallID, Function: ToolFunction{Name: name, Arguments: item.Arguments}})
				}
			}
			if !first.IsZero() {
				r.Usage.TTFTMs = first.Sub(started).Milliseconds()
			} else {
				first = started
			}
			if sec := time.Since(first).Seconds(); sec > 0.001 {
				r.Usage.TokensPerSec = float64(u.Output) / sec
			}
			return r, nil
		default:
			if strings.HasSuffix(e.Type, ".delta") && first.IsZero() {
				first = time.Now()
			}
		}
	}
	partial := ChatResult{interruptedStream: !first.IsZero()}
	if err := scan.Err(); err != nil {
		return partial, err
	}
	return partial, incompleteAnswer
}
