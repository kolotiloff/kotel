package localagent

import (
	"encoding/json"
	"errors"
	"io"
)

// An API snapshot carries the one selected level. The external CLI otherwise
// applies its own default and may request optional provider-side services.
// Retain only local tools. The key owner separately validates the request.
func openAIHarnessBody(src io.Reader, model, effort string, responses bool) ([]byte, error) {
	const limit = 8 << 20
	invalid := errors.New("invalid OpenAI harness request")
	b, err := io.ReadAll(io.LimitReader(src, limit+1))
	var args map[string]json.RawMessage
	var requested string
	if err != nil || len(b) > limit || json.Unmarshal(b, &args) != nil || json.Unmarshal(args["model"], &requested) != nil || model == "" || model != requested {
		return nil, invalid
	}
	if effort != "" {
		if responses {
			args["reasoning"], _ = json.Marshal(map[string]string{"effort": effort})
		} else {
			args["reasoning_effort"], _ = json.Marshal(effort)
		}
	}
	if responses && len(args["tools"]) > 0 {
		var tools []json.RawMessage
		if json.Unmarshal(args["tools"], &tools) != nil {
			return nil, invalid
		}
		keep := tools[:0]
		for _, raw := range tools {
			var tool struct{ Type string }
			if json.Unmarshal(raw, &tool) != nil {
				return nil, invalid
			}
			switch tool.Type {
			case "function", "custom":
				keep = append(keep, raw)
			case "namespace", "web_search":
				// Optional CLI extensions are not available on this route.
			default:
				return nil, invalid
			}
		}
		if len(keep) == 0 {
			delete(args, "tools")
		} else {
			args["tools"], _ = json.Marshal(keep)
		}
	}
	return json.Marshal(args)
}
