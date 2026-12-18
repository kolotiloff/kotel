package localagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTeamFilesProjectBoundary(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	var files TeamFiles
	call := func(tool, path string, allowed bool) string {
		t.Helper()
		args, _ := json.Marshal(map[string]string{"path": path, "content": "before", "target": "before", "replacement": "after"})
		result, err := files.Execute(root, ToolCall{Function: ToolFunction{Name: tool, Arguments: string(args)}})
		if allowed != (err == nil) {
			t.Fatalf("unexpected access for %s %q: %v", tool, path, err)
		}
		return result
	}
	for _, path := range []string{"../outside", outside, ".git/config", "nested/.Git/config", "a/../../escape", "a:b", "."} {
		call("write_file", path, false)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "other")); err == nil {
		call("read_file", "other/private", false)
		call("write_file", "other/new", false)
		if strings.Contains(call("list_files", ".", true), "other") {
			t.Fatal("listed a symlink")
		}
	}
	const name = "src/hello.txt"
	call("write_file", name, true)
	call("list_files", name, false)
	call("edit_file", name, false)
	call("read_file", name, true)
	call("run_command", name, false)
	call("edit_file", name, true)
	if !strings.Contains(call("read_file", name, true), "after") {
		t.Fatal("edit missing")
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("concurrent"), 0600); err != nil {
		t.Fatal(err)
	}
	call("write_file", name, false)
	if !strings.Contains(call("read_file", name, true), "concurrent") {
		t.Fatal("overwrote concurrent change")
	}
}
