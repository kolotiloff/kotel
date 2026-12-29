package localagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompactionAllowsPreviouslyRepeatedFileRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	unchanged := strings.Repeat("kept ", 24)
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(unchanged+"\n"+value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("before")
	call := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	const read = `{"path":"sample.txt","start_line":1,"end_line":2}`
	client := &scriptedClient{turns: []ChatResult{
		call("first", "read_file", read), call("second", "read_file", read),
		call("list-1", "list_files", `{"path":"."}`), call("list-2", "list_files", `{"path":"."}`),
		{Text: "Checked the workspace."}, // The summary omits the original file contents.
		call("fresh", "read_file", read), {Text: "Done."},
	}}
	client.turns[3].Usage.PromptTokens = 8000
	result, err := Run(t.Context(), RunOptions{
		Workspace: dir, JournalPath: filepath.Join(t.TempDir(), "journal"), InitialUser: "Read the sample.", Client: client,
		Snapshot: NewTaskSnapshot(AgentConfig{MaxSteps: 8}, EndpointConfig{Model: "mock-model", ContextWindow: 8192}),
		Emit: func(e Event) {
			if e.Type == "compaction" {
				write("after")
			}
		},
	})
	if err != nil || !result.Completed || result.Compactions != 1 || len(client.calls) != len(client.turns) {
		t.Fatalf("run = %+v, calls = %d, err = %v", result, len(client.calls), err)
	}
	last := client.calls[len(client.calls)-1].Messages
	for _, m := range last {
		if m.ToolCallID == "first" || m.ToolCallID == "second" {
			t.Fatalf("old file read survived compaction: %s", m.ToolCallID)
		}
	}
	if got := last[len(last)-1]; got.ToolCallID != "fresh" || !strings.Contains(got.Content, "1: "+unchanged+"\n2: after\n") {
		t.Fatalf("expected a fresh literal read of both lines, got %+v", got)
	}
}
