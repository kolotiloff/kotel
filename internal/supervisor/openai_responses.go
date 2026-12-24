package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Luna and Astra 6.3 require Responses for function calls with reasoning. Keep the adapter
// behind the same route, credential and tool checks as Chat Completions.
// Do not retry a rejected or interrupted model call on another endpoint.
var errResponseFormat = errors.New("Неподдерживаемый формат запроса или ответа OpenAI")

func responsesInput(args map[string]json.RawMessage) ([]byte, error) {
	var messages []struct {
		Role      string
		Content   json.RawMessage
		ToolCalls []localagent.ToolCall `json:"tool_calls"`
		ToolID    string                `json:"tool_call_id"`
	}
	var tools []localagent.ToolDef
	var effort string
	if json.Unmarshal(args["messages"], &messages) != nil || len(messages) == 0 ||
		json.Unmarshal(args["reasoning_effort"], &effort) != nil || effort == "" ||
		json.Unmarshal(args["tools"], &tools) != nil || string(args["stream"]) != "true" {
		return nil, errResponseFormat
	}
	var input []map[string]any
	for _, m := range messages {
		content, err := responsesContent(m.Content)
		if err != nil {
			return nil, err
		}
		switch m.Role {
		case "tool":
			if m.ToolID == "" {
				return nil, errResponseFormat
			}
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.ToolID, "output": content})
			continue
		case "user", "assistant", "system", "developer":
			if content != "" {
				input = append(input, map[string]any{"role": m.Role, "content": content})
			}
		default:
			return nil, errResponseFormat
		}
		for _, c := range m.ToolCalls {
			if m.Role != "assistant" || c.ID == "" || c.Function.Name == "" {
				return nil, errResponseFormat
			}
			input = append(input, map[string]any{"type": "function_call", "call_id": c.ID, "name": c.Function.Name, "arguments": c.Function.Arguments})
		}
	}
	var functions []map[string]any
	for _, t := range tools {
		f := t.Function
		if t.Type != "function" || f.Name == "" {
			return nil, errResponseFormat
		}
		functions = append(functions, map[string]any{"type": "function", "name": f.Name, "description": f.Description, "parameters": f.Parameters, "strict": false})
	}
	payload := map[string]any{"model": args["model"], "input": input, "stream": true, "store": false,
		"tools": functions, "reasoning": map[string]string{"effort": effort}}
	for _, name := range []string{"tool_choice", "parallel_tool_calls"} {
		if value := args[name]; len(value) > 0 {
			payload[name] = value
		}
	}
	return json.Marshal(payload)
}

func responsesContent(raw json.RawMessage) (any, error) {
	var text string
	if len(raw) == 0 || json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var parts []struct {
		Type, Text string
		Image      struct{ URL string } `json:"image_url"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return nil, errResponseFormat
	}
	var content []map[string]string
	for _, p := range parts {
		switch p.Type {
		case "text":
			content = append(content, map[string]string{"type": "input_text", "text": p.Text})
		case "image_url":
			if !strings.HasPrefix(p.Image.URL, "data:image/") {
				return nil, errResponseFormat
			}
			content = append(content, map[string]string{"type": "input_image", "image_url": p.Image.URL})
		default:
			return nil, errResponseFormat
		}
	}
	return content, nil
}

func (a *openAIService) responsesChat(ctx context.Context, key, model string, args map[string]json.RawMessage) (*http.Response, error) {
	payload, err := responsesInput(args)
	if err != nil {
		return nil, err
	}
	resp, err := a.request(ctx, key, "responses", payload)
	if err != nil {
		return nil, err
	}
	src := resp.Body
	reader, writer := io.Pipe()
	go func() {
		defer src.Close()
		_ = writer.CloseWithError(responsesStream(src, writer, model))
	}()
	resp.Body = reader
	resp.Header = http.Header{"Content-Type": []string{"text/event-stream"}}
	resp.ContentLength = -1
	return resp, nil
}

// Forward text immediately. Only a completed response can commit a tool
// call or close the stream successfully. Never expose private reasoning.
func responsesStream(src io.Reader, dst io.Writer, model string) error {
	id, created := "chatcmpl-"+apiID(), time.Now().Unix()
	emit := func(delta map[string]any, finish string, usage map[string]any) error {
		var choices []any
		if usage == nil {
			choice := map[string]any{"index": 0, "delta": delta, "finish_reason": nil}
			if finish != "" {
				choice["finish_reason"] = finish
			}
			choices = append(choices, choice)
		} else {
			choices = []any{}
		}
		payload := map[string]any{"id": id, "created": created, "object": "chat.completion.chunk", "model": model, "choices": choices}
		if usage != nil {
			payload["usage"] = usage
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(dst, "data: %s\n\n", raw)
		return err
	}
	scan := bufio.NewScanner(src)
	scan.Buffer(make([]byte, 64<<10), 16<<20)
	sentText := false
	if err := emit(map[string]any{"role": "assistant"}, "", nil); err != nil {
		return err
	}
	for scan.Scan() {
		line, ok := bytes.CutPrefix(scan.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		var ev struct {
			Type     string
			Delta    json.RawMessage
			Response struct {
				Status string
				Output []struct {
					Type, Name, Arguments string
					ID                    string `json:"call_id"`
					Content               []struct{ Type, Text string }
				}
				Usage map[string]any
			}
		}
		if json.Unmarshal(line, &ev) != nil {
			return errResponseFormat
		}
		switch ev.Type {
		case "response.output_text.delta":
			var text string
			if json.Unmarshal(ev.Delta, &text) != nil {
				return errResponseFormat
			}
			if err := emit(map[string]any{"content": text}, "", nil); err != nil {
				return err
			}
			sentText = sentText || text != ""
		case "error", "response.failed", "response.incomplete":
			return errResponseFormat
		case "response.completed":
			if ev.Response.Status != "completed" {
				return errResponseFormat
			}
			calls := 0
			for _, item := range ev.Response.Output {
				switch item.Type {
				case "message":
					if !sentText {
						for _, p := range item.Content {
							if p.Type == "output_text" {
								if err := emit(map[string]any{"content": p.Text}, "", nil); err != nil {
									return err
								}
							}
						}
					}
				case "function_call":
					if item.ID == "" || item.Name == "" || !json.Valid([]byte(item.Arguments)) {
						return errResponseFormat
					}
					call := map[string]any{"id": item.ID, "index": calls, "type": "function", "function": localagent.ToolFunction{Name: item.Name, Arguments: item.Arguments}}
					if err := emit(map[string]any{"tool_calls": []any{call}}, "", nil); err != nil {
						return err
					}
					calls++
				}
			}
			finish := "stop"
			if calls > 0 {
				finish = "tool_calls"
			}
			if err := emit(map[string]any{}, finish, nil); err != nil {
				return err
			}
			if u := ev.Response.Usage; u != nil {
				usage := map[string]any{"prompt_tokens": u["input_tokens"], "prompt_tokens_details": u["input_tokens_details"], "completion_tokens": u["output_tokens"], "completion_tokens_details": u["output_tokens_details"], "total_tokens": u["total_tokens"]}
				if err := emit(nil, "", usage); err != nil {
					return err
				}
			}
			_, err := io.WriteString(dst, "data: [DONE]\n\n")
			return err
		}
	}
	return io.ErrUnexpectedEOF
}
