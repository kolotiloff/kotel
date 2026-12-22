package localagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisibleWriteReadback(t *testing.T) {
	body := strings.Repeat("x=12345678\n", 90) + "path.append(x)\npath.pop()\n"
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
			if strings.Contains(last.Content, "lines 91 and 92") != tc.short {
				t.Fatalf("unexpected review evidence on readback: %.220s", last.Content)
			}
			if strings.Contains(last.Content, "Preserve working code") != tc.short {
				t.Fatal(last.Content)
			}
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

func TestReviewKeepsDraftOnBlindReplacement(t *testing.T) {
	tool := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	for _, tc := range []struct {
		name, read, want string
	}{
		{"blind", "", "x=1\ny=2"},
		{"partial", `{"path":"file.py","end_line":1}`, "x=1\ny=2"},
		{"other", `{"path":"other.py"}`, "x=1\ny=2"},
		{"checked", `{"path":"file.py"}`, "x=3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			c := &scriptedClient{turns: []ChatResult{
				tool("1", "write_file", `{"path":"file.py","content":"x=1\ny=2"}`),
				{Text: "DONE"},
				tool("2", "write_file", `{"path":"other.py","content":"ok"}`),
			}}
			if tc.read != "" {
				c.turns = append(c.turns, tool("3", "read_file", tc.read))
			}
			c.turns = append(c.turns, tool("4", "write_file", `{"path":"./file.py","content":"x=3"}`), ChatResult{Text: "check result"})
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, Workspace: root, SkillRoots: []string{root}, Client: c, InitialUser: "Update the file. Reply exactly DONE.", Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"})})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != len(c.turns) {
				t.Fatalf("%+v %v", res, err)
			}
			for name, want := range map[string]string{"file.py": tc.want, "other.py": "ok"} {
				if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
					t.Fatalf("%s = %q, want %q (%v)", name, got, want, err)
				}
			}
			msgs := c.calls[len(c.calls)-1].Messages
			last := msgs[len(msgs)-1]
			if last.ToolCallID != "4" || strings.Contains(last.Content, "edit_file") != (tc.want != "x=3") {
				t.Fatal(last.Content)
			}
		})
	}
}
