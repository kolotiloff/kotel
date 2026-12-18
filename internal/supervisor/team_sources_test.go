package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestTeamInference(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	for _, provider := range workspaceProviders {
		t.Run(provider, func(t *testing.T) { teamInference(t, provider) })
	}
}

func teamInference(t *testing.T, provider string) {
	isolateUser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ga, a := pairedModelComputers(t, ctx)
	gb, b := pairedModelComputers(t, ctx)
	if provider == "antigravity" {
		must(core.ActivateProjectStorage(ctx, filepath.Join(a.root, dbName)))
		a.store = mustStore(t, a.root)
		t.Cleanup(func() { a.store.Close() })
		a.networkRound(ctx)
	}
	must(a.store.RemoveComputerAgent("codex"))
	created, e := ga.Server(ctx, "team-create", json.RawMessage(`{"name":"Studio"}`))
	must(e)
	link := created.(serverView).Team.Invitation
	raw, _ := json.Marshal(map[string]string{"code": link})
	_, e = gb.Server(ctx, "team-join", raw)
	must(e)
	model := fixtureWorkspaceHost(t, b, provider)
	must(b.store.SetShareWorkspaceAgent(provider, true))
	refresh := func(s *Supervisor) broker.TeamChannel {
		t.Helper()
		ch, _ := s.syncTeamSources(ctx)
		if ch.Self == "" {
			t.Fatal("team channel missing")
		}
		return ch
	}
	ch := refresh(b)
	refresh(a)
	if len(a.store.TeamCatalog().Sources) != 0 {
		t.Fatal("network opt-in leaked to Team")
	}
	grant := func(on bool) {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"on": on, "revision": ch.Self})
		_, e := b.Server(ctx, "share_team_agents", data)
		if on && e == nil {
			t.Fatal("unexpected team cloud opt-in")
		}
		if !on {
			must(e)
		}
	}
	grant(true)
	must(b.store.SetShareWorkspaceAgent(provider, false))
	steps := []adapters.WorkspaceDecision{
		{Tool: "read_file", Arguments: `{"path":"trial.txt"}`},
		{Tool: "edit_file", Arguments: `{"path":"trial.txt","target":"before","replacement":"after"}`},
		{Tool: "run_command", Arguments: `{"command":"go test check_test.go && echo verified > check.txt"}`},
		{Tool: "report", Arguments: `{"text":"verified"}`},
	}
	var count atomic.Int32
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer private-test-key" {
			t.Error("unexpected engine request")
		}
		var req localagent.ChatRequest
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("invalid model body")
			http.Error(w, "invalid", 400)
			return
		}
		if len(req.Tools) > 0 {
			idx := int(count.Add(1)) - 1
			if idx >= len(steps) {
				t.Error("unexpected extra tool step")
				http.Error(w, "invalid", 400)
				return
			}
			data, err := workspaceReply(req, steps[idx], fmt.Sprint(idx+1), 0)
			if err != nil {
				t.Error(err)
				http.Error(w, "invalid", 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(data)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"team response\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer engine.Close()
	ep := localagent.EndpointConfig{ID: "fixture", Name: "Shared", Mode: localagent.EndpointModeRemote, Engine: localagent.EngineCustom, BaseURL: engine.URL + "/v1", APIKey: "private-test-key", Model: "model", ShareScope: "team"}
	must(b.store.SaveLocalEndpoint(ep))
	hidden := ep
	hidden.ID = "hidden"
	hidden.ShareScope = "my_network"
	must(b.store.SaveLocalEndpoint(hidden))
	if len(b.teamOffer(ch).Models) != 0 {
		t.Fatal("API shared without team permission")
	}
	enableAPI, _ := json.Marshal(map[string]any{"on": true, "revision": ch.Self})
	_, e = b.Server(ctx, "share_team_api", enableAPI)
	must(e)
	refresh(b)
	refresh(a)
	refresh(ga)
	cat := a.store.TeamCatalog()
	encoded, _ := json.Marshal(cat)
	if len(cat.Sources) != 1 || len(cat.Sources[0].Agents) != 0 || len(cat.Sources[0].Models) != 1 || strings.Contains(string(encoded), "private-test-key") || strings.Contains(string(encoded), engine.URL) {
		t.Fatalf("bad catalog: %s", encoded)
	}
	if len(ga.store.TeamCatalog().Sources) != 1 {
		t.Fatal("gateway missing inventory")
	}
	list, e := a.ListNetworkLocalModels(ch.Self)
	must(e)
	if len(list) != 1 || list[0].ID != ep.ID || !list[0].Shared {
		t.Fatal(list)
	}
	agents, e := a.store.ProjectAgents("Game")
	must(e)
	if strings.Contains(fmt.Sprint(agents), ch.Self) {
		t.Fatal("coordinator advertised cloud source")
	}
	id, e := a.OwnerStartWithAgentHost(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "inspect", Provider: provider, Model: model, OpID: "team-agent", AgentComputer: ch.Self})
	if e == nil || id != "" {
		t.Fatal("accepted a team cloud source")
	}
	peer := ch.Self
	endpoint := localagent.WorkspaceEndpoint(provider, peer)
	url, token, e := a.EnsureModelProxyLoopback()
	must(e)
	defer a.closeModelProxy()
	done := make(chan struct{})
	go func() { defer close(done); b.pollTeamSources(ctx, ch) }()
	defer func() { cancel(); <-done; b.bg.Wait() }()
	stale := localagent.EndpointConfig{BaseURL: url + "/proxy/" + peer + "/" + endpoint, APIKey: token, Model: model, Mode: localagent.EndpointModeNetworkProxy}
	grant(false)
	request := localagent.ChatRequest{Model: model, Messages: []localagent.Message{{Role: "user", Content: "inspect"}}}
	client := localagent.NewOpenAIClient(stale)
	if _, err := client.StreamChat(ctx, request, localagent.StreamCallbacks{}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatal("stale cloud permission", err)
	}
	// The loopback proxy rejects stale routes before delivery. Exercise the
	// account host independently, as if the caller were still on an old build.
	body, err := json.Marshal(request)
	must(err)
	for _, team := range []string{"", ch.Self} {
		route := ch.Network.BrokerID
		if team != "" {
			route = team
		}
		job := broker.ModelProxyJob{FromPeer: "old-client", EndpointID: localagent.WorkspaceEndpoint(provider, route), Method: http.MethodPost, Subpath: "/chat/completions", Body: body}
		status := 0
		b.handleWorkspaceStep(ctx, ch.Network, job, func(code int, _ string) { status = code }, team, route)
		if status != http.StatusForbidden {
			t.Fatalf("host received stale request (team=%t), status %d", team != "", status)
		}
	}
	binding := localagent.AgentConfig{ID: "la-team", Name: "Shared", EndpointID: localagent.FormatNetworkEndpointID(peer, ep.ID), Harness: "kotel"}
	saved, _ := json.Marshal(binding)
	_, e = a.SaveLocalAgent(saved)
	must(e)
	startModel := func(op string) (string, error) {
		return a.OwnerStartWithAgentHost(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "use shared model", Provider: "local", Model: binding.ID, OpID: op})
	}
	localID, e := startModel("team-model")
	must(e)
	snap, e := a.store.LocalTaskLaunchSettings(localID)
	must(e)
	if snap.EffectiveModel() != ep.Model || snap.Endpoint.ID != binding.EndpointID || snap.Endpoint.APIKey != "" || snap.Endpoint.BaseURL != "" {
		t.Fatal("wrong team model snapshot")
	}
	snap.Endpoint.BaseURL = url + "/proxy/" + peer + "/" + ep.ID
	snap.Endpoint.APIKey = token
	client = localagent.NewOpenAIClient(snap.Endpoint)
	if _, err := client.StreamChat(ctx, request, localagent.StreamCallbacks{}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatal("wrong model accepted", err)
	}
	request.Model = ep.Model
	response, e := client.StreamChat(ctx, request, localagent.StreamCallbacks{})
	must(e)
	if response.Text != "team response" {
		t.Fatal(response)
	}
	if provider == "codex" {
		project, host := filepath.Join(a.root, "game"), filepath.Join(b.root, "game")
		for _, dir := range []string{project, host} {
			must(os.WriteFile(filepath.Join(dir, "trial.txt"), []byte("before"), 0600))
		}
		must(os.WriteFile(filepath.Join(project, "check_test.go"), []byte(`package fixture
import ("os";"testing")
func TestTrial(t *testing.T){b,err:=os.ReadFile("trial.txt");if err!=nil||string(b)!="after"{t.Fatal("wrong workspace")}}
`), 0600))
		sink := &projectReport{}
		result, e := localagent.Run(ctx, localagent.RunOptions{Snapshot: snap, Workspace: project, FullAccess: true, Sink: sink, JournalPath: filepath.Join(a.root, "tools.jsonl")})
		must(e)
		if !result.Completed || sink.result != "verified" || int(count.Load()) != len(steps) {
			t.Fatal("missing project report", result)
		}
		for dir, want := range map[string]string{project: "after", host: "before"} {
			data, err := os.ReadFile(filepath.Join(dir, "trial.txt"))
			must(err)
			_, err = os.Stat(filepath.Join(dir, "check.txt"))
			if (dir == host && !os.IsNotExist(err)) || (dir == project && err != nil) {
				t.Fatal("wrong check location", err)
			}
			if string(data) != want {
				t.Fatal("changed wrong project")
			}
		}
	}
	ep.ShareScope = "local"
	ep.SharedWithNetwork = false
	must(b.store.SaveLocalEndpoint(ep))
	if _, err := client.StreamChat(ctx, request, localagent.StreamCallbacks{}); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatal("stale local model permission", err)
	}
	refresh(b)
	refresh(a)
	if _, err := startModel("withdrawn"); err == nil {
		t.Fatal("withdrawn binding accepted")
	}
	if len(a.store.TeamCatalog().Sources) != 0 {
		t.Fatal("withdrawn source still advertised")
	}
}
