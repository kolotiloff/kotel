package localagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisibleWriteReadback(t *testing.T) {
	body := strings.Repeat("x=12345678\n", 90)
	write, _ := json.Marshal(map[string]string{"path": "file.py", "content": body})
	tool := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	for _, tc := range []struct {
		name, read, change string
		short              bool
	}{
		{"exact", `{"path":"file.py"}`, "", true},
		{"range", `{"path":"file.py","end_line":65}`, "", false},
		{"different", `{"path":"other.py"}`, "", false},
		{"edited elsewhere", `{"path":"file.py"}`, "changed", false},
		{"missing newline", `{"path":"file.py"}`, "trim", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			if err := os.WriteFile(filepath.Join(ws, "other.py"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			c := &scriptedClient{turns: []ChatResult{tool("1", "write_file", string(write)), {Text: "DONE"}, tool("2", "read_file", tc.read), {Text: "DONE"}}}
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, Client: c, Workspace: ws, InitialUser: "Edit file.py. Reply exactly DONE.", Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"}), Emit: func(e Event) {
				if e.Type != "self_review" || tc.change == "" {
					return
				}
				revised := strings.TrimSuffix(body, "\n")
				if tc.change == "changed" {
					revised = body + "changed"
				}
				if err := os.WriteFile(filepath.Join(ws, "file.py"), []byte(revised), 0600); err != nil {
					t.Fatal(err)
				}
			}})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != 4 {
				t.Fatalf("%+v %v", res, err)
			}
			h := c.calls[3].Messages
			last := h[len(h)-1]
			if last.ToolCallID != "2" || !strings.Contains(last.Content, "DONE") || strings.Contains(last.Content, "matches write_file") != tc.short || strings.Contains(last.Content, "1: x=") == tc.short || tc.change == "changed" && !strings.Contains(last.Content, "changed") {
				t.Fatalf("unexpected read result: %.220s", last.Content)
			}
		})
	}
}

func TestVisibleWriteRequiresIntactContext(t *testing.T) {
	call := ToolCall{ID: "first", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"file.py","content":"contents"}`}}
	wrote := Message{Role: "assistant", ToolCalls: []ToolCall{call}}
	ok := Message{Role: "tool", Name: "write_file", ToolCallID: "first", Content: "wrote 8 bytes to file.py"}
	const args = `{"path":"file.py"}`
	if !visibleWriteMatches([]Message{wrote, ok}, args, "contents") {
		t.Fatal("missing visible pair")
	}
	for _, history := range [][]Message{
		{ok}, {wrote}, {wrote, ok, {Role: "tool", Name: "edit_file"}},
		{wrote, {Role: "tool", Name: "write_file", ToolCallID: "first", Content: "failed"}},
		{wrote, {Role: "tool", Name: "write_file", ToolCallID: "second", Content: ok.Content}},
		{{Role: "assistant", ToolCalls: []ToolCall{call, call}}, ok},
		{{Role: "user", Content: "compacted"}, ok},
	} {
		if visibleWriteMatches(history, args, "contents") {
			t.Errorf("reused absent or stale write: %v", history)
		}
	}
}
