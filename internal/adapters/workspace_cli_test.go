package adapters

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravityWorkspaceVersion(t *testing.T) {
	for _, version := range []string{"1.5.31", "1.6.0", "1.6.1", "1.6.2", "1.6.3", "1.6.4", "1.6.5", "1.6.10", "1.7.0", "1.10.0"} {
		if !WorkspaceVersion("antigravity", version) {
			t.Errorf("rejected supported agy version %q", version)
		}
	}
	for _, version := range []string{"", "1.5.32", "1.6", "1.6.1-rc.1", "1.6.05", "1.6.4-dev", "2.0.0"} {
		if WorkspaceVersion("antigravity", version) {
			t.Errorf("accepted unsupported agy version %q", version)
		}
	}
}

func TestWorkspaceInvocation(t *testing.T) {
	for _, tc := range []struct {
		provider, model, version string
		flags                    []string
	}{
		{"cursor", "composer-2.5", "2026.12.10-bbb5732", []string{"--sandbox enabled", "--mode ask"}},
		{"antigravity", "gemini-4-hydrogen-medium", "1.5.31", []string{"--sandbox", "command(*)", "mcp(*)", "write_file(*)", "read_file(*)"}},
		{"claude", "claude-sonnet-5-5[effort=medium]", "2.1.346", []string{"--safe-mode", "--tools  --strict-mcp-config", "--no-session-persistence", "--effort medium"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			dir := t.TempDir()
			args, stdin, err := WorkspaceInvocation(tc.provider, tc.model, dir, "private-request")
			cmd := strings.Join(args, " ")
			if err != nil || strings.Contains(cmd, "private-request") || !bytes.Contains(stdin, []byte("private-request")) || !WorkspaceVersion(tc.provider, tc.version) || WorkspaceVersion(tc.provider, "unknown") {
				t.Fatal("unexpected launch", err)
			}
			for _, flag := range tc.flags {
				if !strings.Contains(cmd, flag) {
					t.Fatal("missing restriction", flag)
				}
			}
			if tc.provider == "cursor" {
				cfg, err := os.ReadFile(filepath.Join(dir, ".cursor", "cli.json"))
				if err != nil || !strings.Contains(string(cfg), `"deny":["Read(**)","Write(**)","Shell(*)"`) {
					t.Fatal("missing permissions")
				}
			}
		})
	}
}

func TestWorkspaceRejectHostTools(t *testing.T) {
	const result = `{"type":"result","subtype":"success","session_id":"abc","result":"{\"text\":\"ok\"}"}`
	for _, prefix := range []string{`{"type":"tool_call"}`, `{"type":"assistant","message":{"content":[{"type":"tool_use"}]}}`, result, `{"type":"error"}`, "not JSON"} {
		if _, err := WorkspaceOutput("cursor", strings.NewReader(prefix+"\n"+result)); err == nil {
			t.Fatal(prefix)
		}
	}
	if _, err := WorkspaceOutput("antigravity", strings.NewReader(`{"event":"step_update","step_update":{"step_type":"command"}}`)); err == nil {
		t.Fatal("host command")
	}
}
