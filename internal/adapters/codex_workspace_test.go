package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexWorkspaceStep(t *testing.T) {
	dir := t.TempDir()
	const id = "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name, model, item string
		success           bool
	}{
		{"isolated", "gpt-6.2-sol", "agentMessage", true},
		{"wrong model", "other", "agentMessage", false},
		{"tool on host", "gpt-6.2-sol", "commandExecution", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var in, out bytes.Buffer
			write := json.NewEncoder(&out).Encode
			type obj = map[string]any
			results := []obj{
				{},
				{"config": obj{"mcp_servers": obj{"sample": obj{}}, "plugins": obj{"other@local": obj{}}}},
				{"thread": obj{"id": id, "ephemeral": true, "status": obj{"type": "idle"}}, "approvalPolicy": "never", "cwd": dir, "model": tc.model, "sandbox": obj{"type": "readOnly"}},
				{"turn": obj{"id": "one"}},
			}
			for i, result := range results {
				if err := write(obj{"id": i + 1, "result": result}); err != nil {
					t.Fatal(err)
				}
			}
			event := func(method string, data obj) {
				data["threadId"] = id
				data["turnId"] = "one"
				if err := write(obj{"method": method, "params": data}); err != nil {
					t.Fatal(err)
				}
			}
			event("thread/tokenUsage/updated", obj{"tokenUsage": obj{"total": obj{"inputTokens": 23, "cachedInputTokens": 4, "outputTokens": 8}}})
			event("item/completed", obj{"item": obj{"type": tc.item, "text": `{"tool":"read_file","arguments":"{}","text":""}`}})
			event("turn/completed", obj{"turn": obj{"id": "one", "status": "completed"}})
			got, err := CodexWorkspaceStep(context.Background(), &in, &out, dir, "", "0.0.1", "gpt-6.2-sol[effort=medium]", "fixture")
			if !tc.success {
				if err == nil {
					t.Fatal("expected refusal")
				}
				return
			}
			if err != nil || got.Tool != "read_file" || got.Input != 23 || got.Cached != 4 || got.Output != 8 {
				t.Fatal(got, err)
			}
			for _, field := range []string{`"mcp_servers.sample.enabled":false`, `"plugins.other@local.enabled":false`, `"ephemeral":true`, `"allowProviderModelFallback":false`, `"effort":"medium"`} {
				if !strings.Contains(in.String(), field) {
					t.Fatal("missing", field)
				}
			}
			if strings.Count(in.String(), `"environments":[]`) != 2 {
				t.Fatal("unexpected execution environment")
			}
		})
	}
}
