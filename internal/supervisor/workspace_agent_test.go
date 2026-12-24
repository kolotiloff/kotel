package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

type projectReport struct {
	localagent.TaskSink
	result string
}

func (*projectReport) ReadTask(bool) (string, error) {
	return "Edit the fixture, check it and report.", nil
}
func (p *projectReport) Report(text, changes, tests string, files, images []string) error {
	p.result = text
	return nil
}

func TestWorkspaceDecisionsApplyOnlyAtProject(t *testing.T) {
	const model = "gpt-6.2-sol[effort=medium]"
	project, host := t.TempDir(), t.TempDir()
	for _, dir := range []string{project, host} {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("before"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, "check_test.go"), []byte(`package fixture
import ("os";"testing")
func TestChanged(t *testing.T){b,err:=os.ReadFile("file.txt");if err!=nil||string(b)!="after"{t.Fatal("wrong workspace")}}
`), 0600); err != nil {
		t.Fatal(err)
	}
	steps := []adapters.WorkspaceDecision{
		{Tool: "read_file", Arguments: `{"path":"file.txt"}`},
		{Tool: "edit_file", Arguments: `{"path":"file.txt","target":"before","replacement":"after"}`},
		{Tool: "run_command", Arguments: `{"command":"go test check_test.go && echo verified > check.txt"}`},
		{Tool: "report", Arguments: `{"text":"verified"}`},
	}
	var count atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req localagent.ChatRequest
		idx := int(count.Add(1)) - 1
		if idx >= len(steps) || r.URL.Path != "/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model {
			t.Errorf("unexpected step %d %q %q", idx, r.URL.Path, req.Model)
			http.Error(w, "invalid", 400)
			return
		}
		decision := steps[idx]
		decision.Input, decision.Output = 10, 5
		raw, err := workspaceReply(req, decision, fmt.Sprint(idx+1), 0)
		if err != nil {
			t.Error(err)
			http.Error(w, "invalid", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	}))
	defer mock.Close()
	ep := localagent.EndpointConfig{ID: localagent.FormatNetworkEndpointID("pc", localagent.CodexWorkspaceEndpoint+"test"), BaseURL: mock.URL, Engine: "codex", Mode: localagent.EndpointModeNetworkProxy, Model: model}
	snap := localagent.NewTaskSnapshot(localagent.AgentConfig{ID: "workspace-codex", Model: model, Harness: "kotel", Checks: "tests"}, ep)
	sink := &projectReport{}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	result, err := localagent.Run(ctx, localagent.RunOptions{Workspace: project, FullAccess: true, Sink: sink, Snapshot: snap, JournalPath: filepath.Join(t.TempDir(), "history.jsonl")})
	if err != nil || !result.Completed || result.Usage.PromptTokens != 40 || result.Usage.CompletionTokens != 20 || sink.result != "verified" || int(count.Load()) != len(steps) {
		t.Fatalf("%+v %v %q", result, err, sink.result)
	}
	for dir, want := range map[string]string{project: "after", host: "before"} {
		data, err := os.ReadFile(filepath.Join(dir, "file.txt"))
		if err != nil || string(data) != want {
			t.Fatal(dir, err, string(data))
		}
		_, err = os.Stat(filepath.Join(dir, "check.txt"))
		if (dir == host && !os.IsNotExist(err)) || (dir == project && err != nil) {
			t.Fatal(dir, err)
		}
	}
	if _, err := workspaceReply(localagent.ChatRequest{}, steps[2], "bad", 0); err == nil {
		t.Fatal("accepted tool outside worker grant")
	}
}

func simulatePersonalProviders(t *testing.T) {
	native := cloudaccess.NativeProviders
	cloudaccess.NativeProviders = nil
	t.Cleanup(func() { cloudaccess.NativeProviders = native })
	previous := cloudaccess.PersonalSplitProviders
	cloudaccess.PersonalSplitProviders = []string{"codex", "cursor", "claude"}
	t.Cleanup(func() { cloudaccess.PersonalSplitProviders = previous })
}

func TestWorkspacePairedProviders(t *testing.T) {
	simulatePersonalProviders(t)
	for _, provider := range workspaceProviders {
		t.Run(provider, func(t *testing.T) { pairedWorkspace(t, provider) })
	}
}

func pairedWorkspace(t *testing.T, provider string) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	model := fixtureWorkspaceHost(t, b, provider)
	must(a.store.RemoveComputerAgent("codex"))
	if provider == "antigravity" {
		if b.store.SetShareWorkspaceAgent(provider, true) == nil {
			t.Fatal("enabled step backend")
		}
		b.server.ReportPresence(ctx)
		peers := a.server.Status().Peers
		if len(peers) != 1 || len(peers[0].Agents) != 1 || peers[0].Agents[0].Agent != provider || peers[0].Agents[0].SplitWorkspace {
			t.Fatal("expected only whole-task support")
		}
		if id, err := a.OwnerStartWithAgentHost(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "inspect", Provider: provider, Model: model, OpID: "restricted", AgentComputer: peers[0].ID}); err == nil || id != "" {
			t.Fatal("created a split task")
		}
		return
	}
	must(b.store.SetShareWorkspaceAgent(provider, true))
	b.server.ReportPresence(ctx)

	peers := a.server.Status().Peers
	if len(peers) != 1 || len(peers[0].Agents) != 1 || !peers[0].Agents[0].SplitWorkspace {
		t.Fatal("missing paired agent permission")
	}
	id, err := a.OwnerStartWithAgentHost(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "inspect", Provider: provider, Model: model, OpID: "paired", AgentComputer: peers[0].ID})
	must(err)
	snap, err := a.store.LocalTaskLaunchSettings(id)
	must(err)
	peer, endpoint, ok := localagent.ParseNetworkEndpointID(snap.Endpoint.ID)
	if !ok || peer != peers[0].ID {
		t.Fatal("wrong endpoint")
	}
	url, token, err := a.EnsureModelProxyLoopback()
	must(err)
	defer a.closeModelProxy()
	done := make(chan struct{})
	go func() { defer close(done); b.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-done }()
	snap.Endpoint.BaseURL = url + "/proxy/" + peer + "/" + endpoint
	snap.Endpoint.APIKey = token
	result, err := localagent.Run(ctx, localagent.RunOptions{Snapshot: snap, Workspace: filepath.Join(a.root, "game"), OwnerChat: true, InitialUser: "inspect", JournalPath: filepath.Join(a.root, "paired.jsonl")})
	must(err)
	if !result.Completed || result.FinalText != "from paired host" {
		t.Fatal(result)
	}
	must(b.store.SetShareWorkspaceAgent(provider, false))
	// A worker can still have the old snapshot until the next roster poll.
	// A request with that valid snapshot must fail on the account computer.
	client := localagent.NewOpenAIClient(snap.Endpoint)
	request := localagent.ChatRequest{Model: model, Messages: []localagent.Message{{Role: "user", Content: "inspect"}}}
	if _, err := client.StreamChat(ctx, request, localagent.StreamCallbacks{}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatal("stale grant", err)
	}
	b.server.ReportPresence(ctx)
	if a.server.Status().Peers[0].Agents[0].SplitWorkspace {
		t.Fatal("permission remained advertised after revocation")
	}
}

func fixtureWorkspaceHost(t *testing.T, b *Supervisor, provider string, nativeScript ...string) string {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	model := map[string]string{"codex": "gpt-6.2-sol[effort=medium]", "antigravity": "gemini-4-hydrogen-medium", "cursor": "composer-2.5", "claude": "claude-sonnet-5-5[effort=medium]"}[provider]
	version := map[string]string{"codex": "0.177.3", "antigravity": "1.6.3", "cursor": "2026.12.10-bbb5732", "claude": "2.1.346"}[provider]
	cli := filepath.Join(b.root, map[string]string{"codex": "codex", "antigravity": "agy", "cursor": "cursor-agent", "claude": "claude"}[provider])
	script := `#!/bin/sh
read -r line
echo '{"id":1,"result":{}}'
read -r line
read -r line
echo '{"id":2,"result":{"config":{}}}'
read -r line
echo '{"id":3,"result":{"thread":{"id":"00000000-0000-4000-8000-000000000001","ephemeral":true,"status":{"type":"idle"}},"model":"gpt-6.2-sol","cwd":"'"$PWD"'","approvalPolicy":"never","sandbox":{"type":"readOnly"}}}'
read -r line
echo '{"id":4,"result":{"turn":{"id":"one"}}}'
printf '%s\n' '{"method":"item/completed","params":{"threadId":"00000000-0000-4000-8000-000000000001","turnId":"one","item":{"type":"agentMessage","text":"{\"text\":\"from paired host\"}"}}}'
echo '{"method":"turn/completed","params":{"threadId":"00000000-0000-4000-8000-000000000001","turn":{"id":"one","status":"completed"}}}'
`
	if provider != "codex" {
		must(b.store.RemoveComputerAgent("codex"))
		script = `#!/bin/sh
cat >/dev/null
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"session_id":"00000000-0000-4000-8000-000000000001","result":"{\"text\":\"from paired host\"}"}'
`
		if provider == "antigravity" {
			script = `#!/bin/sh
cat >/dev/null
printf '%s\n' '{"event":"init","conversation_id":"00000000-0000-4000-8000-000000000001"}' '{"event":"result","result":{"conversation_id":"00000000-0000-4000-8000-000000000001","status":"SUCCESS","response":"{\"text\":\"from paired host\"}"}}'
`
		}
	}
	if len(nativeScript) > 0 {
		script = nativeScript[0]
	}
	must(os.WriteFile(cli, []byte(script), 0700))
	if provider != "codex" {
		must(b.store.SetComputerAgent(provider, cli, "", adapters.ProfileWorker))
	}

	must(b.store.SetNetAccept(true))
	must(b.store.SetAgentModels(provider, []string{model}))

	launcher, ok := cliprobe.InspectLauncher(provider, cli)
	if !ok {
		t.Fatal("fixture unavailable")
	}
	b.launcherMu.Lock()
	b.launcher = AdapterLauncher{AllowTasks: true}
	b.launcherMu.Unlock()
	b.agentAuthentication.Lock()
	b.agentAuthentication.agents = map[string]agentAuthentication{provider: {cli: cli, version: version, embedded: provider == "antigravity", expires: time.Now().Add(time.Minute), launcher: launcher}}
	b.agentAuthentication.Unlock()
	return model
}
