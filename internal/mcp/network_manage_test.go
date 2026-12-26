package mcp

import (
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

func TestCoordinatorNetworkManageConfirmationGuards(t *testing.T) {
	st := newCoordinatorStore(t)
	c := startCoordinator(t, st, "Game")

	// remove_computer must refuse without confirm: true.
	if text, ok := c.tool("remove_computer", map[string]any{"computer": "dev-b"}, nil); ok || !strings.Contains(text, "confirm: true") {
		t.Fatalf("expected confirmation refusal for remove_computer, got ok=%v text=%q", ok, text)
	}

	// transfer_network_server start must refuse without confirm: true.
	if text, ok := c.tool("transfer_network_server", map[string]any{"action": "start", "computer": "dev-b"}, nil); ok || !strings.Contains(text, "confirm: true") {
		t.Fatalf("expected confirmation refusal for transfer_network_server, got ok=%v text=%q", ok, text)
	}

	// rename_computer rejects empty name.
	if _, ok := c.tool("rename_computer", map[string]any{"name": "   "}, nil); ok {
		t.Fatal("expected empty rename_computer name to be rejected")
	}

	for _, input := range []map[string]any{
		{"agent": "codex", "sign_in": true},
		{"agent": "codex", "computer": "local", "sign_in": true},
		{"request_id": "signin-test", "sign_in": true},
		{"request_id": "signin-test", "code": "example"},
	} {
		if _, ok := c.tool("install_agent_cli", input, nil); ok {
			t.Fatal("invalid sign-in request")
		}
	}
	// install_agent_cli rejects conflicting arguments and unsupported agent.
	if _, ok := c.tool("install_agent_cli", map[string]any{"agent": "codex", "request_id": "install-1"}, nil); ok {
		t.Fatal("expected conflicting agent + request_id to be rejected")
	}
	if _, ok := c.tool("install_agent_cli", map[string]any{"agent": "unknown"}, nil); ok {
		t.Fatal("expected unsupported agent to be rejected")
	}

	for _, input := range []map[string]any{{"agent": "codex", "computer": nil}, {"agent": "codex", "computer": ""}, {"agent": "codex", "request_id": nil}} {
		if _, ok := c.tool("install_agent_cli", input, nil); ok {
			t.Fatal("ambiguous local install", input)
		}
	}
	if r, err := st.ClaimAgentInstallRequest(""); err != nil || r.ID != "" {
		t.Fatal("ambiguous request queued", r, err)
	}
	// Polling an install request returns its status and explicit sign-in steps when installed.
	id, err := st.RequestAgentInstall("", "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	req, err := st.ClaimAgentInstallRequest("")
	if err != nil || req.ID != id {
		t.Fatalf("claim local install: %+v, %v", req, err)
	}
	if err := st.ReplyAgentInstall(req, "installed", "1.5.28", ""); err != nil {
		t.Fatal(err)
	}
	var got core.AgentInstall
	if text, ok := c.tool("install_agent_cli", map[string]any{"request_id": id}, &got); !ok {
		t.Fatalf("install_agent_cli status failed: %s", text)
	}
	if got.State != "installed" || got.Version != "1.5.28" || !got.CLIRegistered || len(got.SignInSteps) == 0 {
		t.Fatalf("unexpected install status: %+v", got)
	}
	if !strings.Contains(strings.Join(got.SignInSteps, "\n"), "agy acp --login") {
		t.Fatalf("expected agy sign-in steps, got %+v", got.SignInSteps)
	}
}
