package localagent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSplitWorkspacePermissions(t *testing.T) {
	root := t.TempDir()
	tb := NewToolbox(root, false, false, false, nil, time.Second)
	tb.splitWorkspace = true
	if tb.KnownToolMap()["run_command"] {
		t.Fatal("shell advertised without full access")
	}
	exec := func(name, args string) ToolOutcome {
		return tb.Execute(context.Background(), ToolCall{Function: ToolFunction{Name: name, Arguments: args}})
	}
	if !exec("run_command", `{"command":"echo denied"}`).IsError {
		t.Fatal("command allowed")
	}
	if out := exec("write_file", `{"path":"file","content":"ok"}`); out.IsError {
		t.Fatal(out)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	if !exec("write_file", `{"path":"link/file","content":"bad"}`).IsError {
		t.Fatal("link allowed")
	}
}
