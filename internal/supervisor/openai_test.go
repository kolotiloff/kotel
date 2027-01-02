package supervisor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/zalando/go-keyring"
)

type openAITransport func(*http.Request) (*http.Response, error)

func (f openAITransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestOpenAIService(t *testing.T) {
	keyring.MockInit()
	st, err := core.Open(filepath.Join(t.TempDir(), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{store: st}
	calls := 0
	wantPath := "/v1/chat/completions"
	s.openAI.transport = openAITransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.openai.com" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "Bearer sk-fiction" {
			t.Fatal("invalid destination or credential")
		}
		out := `{"data":[{"id":"gpt-5-test"}]}`
		if r.Method == "POST" {
			if r.URL.Path != wantPath {
				t.Fatal(r.URL.Path)
			}
			raw, _ := io.ReadAll(r.Body)
			if strings.Contains(string(raw), "metadata") || !strings.Contains(string(raw), `"store":false`) {
				t.Fatal("forwarded arbitrary field")
			}
			out = `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(out))}, nil
	})
	ctx := t.Context()
	result, e := s.ConfigureOpenAI(ctx, json.RawMessage(`{"action":"save","key":"sk-fiction","devices":["local"],"enabled":true}`))
	if e != nil {
		t.Fatal(e)
	}
	v, e := st.OpenAISettings()
	raw, _ := json.Marshal([]any{result, v})
	if e != nil || !v.Allows("local") || strings.Contains(string(raw), "sk-fiction") {
		t.Fatal("unexpected storage")
	}
	host, token, e := s.EnsureModelProxyLoopback()
	if e != nil {
		t.Fatal(e)
	}
	defer s.closeModelProxy()
	endpoint := localagent.OpenAIEndpoint + v.Route
	c := localagent.NewOpenAIClient(localagent.EndpointConfig{APIKey: token, BaseURL: host + "/proxy/" + localagent.OpenAISelf + "/" + endpoint})
	reply, e := c.StreamChat(ctx, localagent.ChatRequest{Model: "gpt-5-test", Messages: []localagent.Message{{Role: "user", Content: "hello"}}}, localagent.StreamCallbacks{})
	if e != nil || reply.Text != "ok" {
		t.Fatal(reply, e)
	}
	v.Harness = "codex-cli"
	if e = st.SetOpenAISettings(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	wantPath = "/v1/responses"
	for _, invalid := range []string{`{"model":"gpt-5-test","tools":[{"type":"web_search"}]}`, `{"model":"gpt-5-test","tools":[{"type":"file_search"}]}`} {
		if _, e = s.openAIChat(ctx, broker.Network{}, "local", endpoint, "/responses", []byte(invalid)); e == nil {
			t.Fatal("provider tool accepted")
		}
	}
	response, e := s.openAIChat(ctx, broker.Network{}, "local", endpoint, "/responses", []byte(`{"model":"gpt-5-test","input":"hello","store":true}`))
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	wantPath = "/v1/chat/completions"
	v.Harness = "kotel"
	n := broker.Network{Self: "owner", BrokerID: "network"}
	body := []byte(`{"model":"gpt-5-test","metadata":{"private":true}}`)
	v.Owner, v.Broker = n.Self, n.BrokerID
	if e = st.SetNetwork(n.BrokerID, n.Self, nil); e != nil {
		t.Fatal(e)
	}
	if e = st.SetOpenAISettings(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	for _, peer := range []string{"pc", "owner", "other", ""} {
		for _, ep := range []string{endpoint, endpoint + "-task-0123456789abcdef"} {
			if _, e = s.openAIChat(ctx, n, peer, ep, "/chat/completions", body); e == nil {
				t.Fatal("unassigned request", peer)
			}
		}
	}
	if _, e = s.openAIChat(ctx, n, "local", endpoint, "/chat/completions", []byte(`{"model":"gpt-other"}`)); e == nil {
		t.Fatal("wrong model")
	}
	resp, e := s.openAIChat(ctx, n, "local", endpoint, "/chat/completions", body)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	del, _ := json.Marshal(map[string]string{"action": "delete", "revision": v.Revision})
	if _, e = s.ConfigureOpenAI(ctx, del); e != nil {
		t.Fatal(e)
	}
	if _, e = keyring.Get(keyService, v.KeyRef); e == nil {
		t.Fatal("old key retained")
	}
	if _, e = s.openAIChat(ctx, n, "local", endpoint, "/chat/completions", body); e == nil || calls != 4 {
		t.Fatal("revoked grant", calls)
	}
}

func TestOpenAIRejectsRedirectsAndMasksErrorBodies(t *testing.T) {
	for _, code := range []int{307, 400, 401, 403, 404, 429, 500} {
		calls := 0
		api := openAIService{transport: openAITransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				t.Fatal("unexpected second request")
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Location": []string{"https://example.invalid/redirect"}}, Body: io.NopCloser(strings.NewReader("private error body"))}, nil
		})}
		_, err := api.models(t.Context(), "sk-fiction")
		want := code
		if code == 307 {
			want = http.StatusBadGateway
		}
		if err == nil || openAIStatus(err) != want || calls != 1 || strings.Contains(err.Error(), "private") {
			t.Fatal(code, calls, err)
		}
	}
}

func TestOpenAIPairedHarness(t *testing.T) {
	for _, model := range []string{"gpt-5-test", "gpt-6.1-terra", "gpt-6.2-sol", "gpt-6.3-astra"} {
		t.Run(model, func(t *testing.T) { checkPairedHarness(t, model) })
	}
}

func checkPairedHarness(t *testing.T, baseModel string) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	keyring.MockInit()
	a, b := pairedModelComputers(t, ctx)
	b.launcherMu.Lock()
	b.launcher = AdapterLauncher{AllowTasks: true}
	b.launcherMu.Unlock()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	n, ok := b.server.Network()
	if !ok {
		t.Fatal("missing network")
	}
	must(os.WriteFile(filepath.Join(b.root, "game", "sample.txt"), []byte("workspace-confirmed"), 0600))
	a.openAI.transport = openAITransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer sk-test-only" {
			t.Error("unexpected auth")
		}
		out, mime := `{"data":[{"id":"`+baseModel+`"}]}`, "application/json"
		if r.Method == "POST" && baseModel != "gpt-5-test" {
			return pairedReasoningResponse(t, r, baseModel)
		}
		if r.Method == "POST" {
			if r.URL.Path != "/v1/chat/completions" {
				t.Error("unexpected Chat Completions route")
			}
			var req localagent.ChatRequest
			if json.NewDecoder(r.Body).Decode(&req) != nil || !req.Stream || len(req.Messages) == 0 || len(req.Tools) == 0 {
				t.Error("expected streaming request with tools")
				return nil, io.ErrUnexpectedEOF
			}
			last := req.Messages[len(req.Messages)-1]
			if last.Content == "reject-test" {
				return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("private error body"))}, nil
			}
			mime = "text/event-stream"
			switch last.Role {
			case "user":
				out = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"read1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"sample.txt\"}"}}]},"finish_reason":"tool_calls"}]}`
			case "tool":
				if last.ToolCallID != "read1" || !strings.Contains(last.Content, "workspace-confirmed") {
					t.Error("expected file content from the executor")
				}
				out = `data: {"choices":[{"delta":{"content":"paired answer"},"finish_reason":"stop"}]}`
			default:
				t.Errorf("unexpected role %q", last.Role)
				return nil, io.ErrUnexpectedEOF
			}
			out += "\n\ndata: [DONE]\n\n"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{mime}}, Body: io.NopCloser(strings.NewReader(out))}, nil
	})
	data, err := json.Marshal(map[string]any{"action": "save", "key": "sk-test-only", "enabled": true})
	must(err)
	_, err = a.ConfigureOpenAI(ctx, data)
	must(err)
	model := baseModel + "[effort=medium]"
	must(b.store.SetAgentModels("codex", []string{model}))
	must(a.store.SetAgentModels("codex", []string{model}))
	a.server.ReportPresence(ctx)
	b.server.ReportPresence(ctx)
	a.networkRound(ctx)
	b.networkRound(ctx)
	manual, _, err := b.store.StartTask(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "manual", Provider: "codex", Model: model, OpID: "manual"})
	must(err)
	if task, e := b.store.TaskByID(manual); e != nil || task.OpenAIHost() != "" {
		t.Fatal("manual task borrowed API", e)
	}
	hostNetwork, _ := a.server.Network()
	for {
		b.server.ReportPresence(ctx)
		a.server.ReportPresence(ctx)
		must(a.refreshRoster(hostNetwork))
		peers, e := a.store.NetPeers()
		must(e)
		if len(peers) > 0 && peers[0].Ready != nil && !peers[0].Ready.LauncherDisabled {
			break
		}
		must(ctx.Err())
		time.Sleep(15 * time.Millisecond)
	}
	_, _, err = a.store.StartTask(core.StartTaskRequest{Project: "Game", Computer: n.Self, Text: "hello", Provider: "openai", AgentComputer: "local", Model: model, OpID: "assigned"})
	must(err)
	a.networkRound(ctx)
	b.networkRound(ctx)
	tasks, e := b.store.Tasks("Game", 10)
	must(e)
	var id string
	for _, task := range tasks {
		if task.FromNetwork {
			id = task.ID
		}
	}
	if id == "" {
		t.Fatal("missing assigned task")
	}
	snap, err := b.store.LocalTaskLaunchSettings(id)
	must(err)
	peer, endpoint, ok := localagent.ParseNetworkEndpointID(snap.Endpoint.ID)
	if !ok || peer != b.server.Status().Peers[0].ID {
		t.Fatal("unexpected source", peer)
	}
	url, token, err := b.EnsureModelProxyLoopback()
	must(err)
	defer b.closeModelProxy()
	done := make(chan struct{})
	go func() { defer close(done); a.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-done }()
	snap.Endpoint.BaseURL = url + "/proxy/" + peer + "/" + endpoint
	snap.Endpoint.APIKey = token
	result, err := localagent.Run(ctx, localagent.RunOptions{Snapshot: snap, Workspace: filepath.Join(b.root, "game"), OwnerChat: true, InitialUser: "hello", JournalPath: filepath.Join(b.root, "session.jsonl")})
	must(err)
	if !result.Completed || result.FinalText != "paired answer" {
		t.Fatal(result.Failure, result.FinalText)
	}
	// The payer must not turn a provider's request error into a permission denial.
	client := localagent.NewOpenAIClient(snap.Endpoint)
	_, reject := client.StreamChat(ctx, localagent.ChatRequest{
		Model: baseModel, ReasoningEffort: "medium",
		Messages: []localagent.Message{{Role: "user", Content: "reject-test"}},
		Tools:    []localagent.ToolDef{{Type: "function", Function: localagent.ToolFunctionDef{Name: "read_file", Parameters: json.RawMessage(`{"type":"object"}`)}}},
	}, localagent.StreamCallbacks{})
	if reject == nil || !strings.Contains(reject.Error(), "returned 400") || strings.Contains(reject.Error(), "private") {
		t.Fatal("paired status or error masking", reject)
	}
	// Select the host's key from the project end of the network.
	// The host must verify the actual running project before every turn.
	for {
		a.server.ReportPresence(ctx)
		b.server.ReportPresence(ctx)
		must(b.refreshRoster(n))
		peers, e := b.store.NetPeers()
		must(e)
		if len(peers) > 0 && peers[0].Ready != nil && peers[0].Ready.OpenAI != nil {
			break
		}
		must(ctx.Err())
		time.Sleep(15 * time.Millisecond)
	}
	other, _, e := b.store.StartTask(core.StartTaskRequest{Project: "Game", OpID: "from-workspace", ByOwner: true, Text: "read", Model: model, Provider: "openai", AgentComputer: peer})
	must(e)
	fromWorkspace, e := b.store.LocalTaskLaunchSettings(other)
	must(e)
	binding, runner, valid := localagent.ParseAPIEndpoint(endpoint)
	if !valid || runner != "kotel" || !b.store.ConfirmOpenAI(peer, other, strings.Split(binding, "-")[0], "kotel", baseModel) {
		t.Fatal("missing project proof")
	}
	b.modelProxy.verifiers.Add(1)
	verifyDone := make(chan struct{})
	go func() { defer close(verifyDone); b.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-verifyDone; b.modelProxy.verifiers.Add(-1) }()
	fromWorkspace.Endpoint.BaseURL = url + "/proxy/" + peer + "/" + strings.TrimPrefix(fromWorkspace.Endpoint.ID, "net:"+peer+":")
	fromWorkspace.Endpoint.APIKey = token
	otherResult, e := localagent.Run(ctx, localagent.RunOptions{Snapshot: fromWorkspace, Workspace: filepath.Join(b.root, "game"), OwnerChat: true, InitialUser: "hello", JournalPath: filepath.Join(b.root, "other.jsonl")})
	must(e)
	if !otherResult.Completed || otherResult.FinalText != "paired answer" {
		t.Fatal(otherResult.Failure, otherResult.FinalText)
	}
	settings, err := a.store.OpenAISettings()
	must(err)
	off, err := json.Marshal(map[string]any{"action": "toggle", "enabled": false, "revision": settings.Revision})
	must(err)
	_, err = a.ConfigureOpenAI(ctx, off)
	must(err)
	a.server.ReportPresence(ctx)
	b.server.ReportPresence(ctx)
	must(b.refreshRoster(n))
	revoked, err := a.store.OpenAISettings()
	must(err)
	if revoked.Enabled || a.hasSharedLocalModels() {
		t.Fatal("revoked grant still visible")
	}
	frozen, err := b.store.LocalTaskLaunchSettings(id)
	must(err)
	if frozen.Endpoint.ID != snap.Endpoint.ID {
		t.Fatal("revocation rewrote existing billing")
	}
}

func TestOpenAIModelDiscoveryAndKeyValidation(t *testing.T) {
	for _, invalid := range []string{"sk-", "sk-bad key", "sk-bad\nkey", "sk-\t", "api", "sk-\x00"} {
		if validOpenAIKey(invalid) {
			t.Fatal("bad key accepted")
		}
	}
	api := openAIService{transport: openAITransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/models" || r.Method != "GET" {
			t.Fatal("unexpected generation request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"gpt-5-mini"},{"id":"gpt-4o-realtime-preview"},{"id":"gpt-4o-mini-tts"},{"id":"gpt-image-1"},{"id":"gpt-5-mini"},{"id":"gpt-5-unsafe/other"},{"id":"gpt-4o"}]}`))}, nil
	})}
	ids, err := api.models(t.Context(), "sk-dummy")
	if err != nil || strings.Join(ids, ",") != "gpt-4o,gpt-5-mini" {
		t.Fatal(ids, err)
	}
}

func TestOpenAIHarnessPreservesCredential(t *testing.T) {
	store, err := core.Open(filepath.Join(t.TempDir(), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Supervisor{store: store}
	s.openAI.transport = openAITransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("changing the default harness contacted the provider")
		return nil, nil
	})
	want := core.OpenAISettings{
		Revision: "old", Harness: "pi", Broker: "network", Owner: "desktop",
		KeyRef: "key-reference", Route: strings.Repeat("a", 32), Devices: []string{"local"}, Models: []string{"gpt-5-test"},
	}
	if err := store.SetOpenAISettings("", want); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfigureOpenAI(t.Context(), json.RawMessage(`{"action":"harness","harness":"kotel","revision":"old"}`)); err != nil {
		t.Fatal(err)
	}
	got, err := store.OpenAISettings()
	if err != nil || got.Revision == want.Revision {
		t.Fatal("harness change did not advance the revision", err)
	}
	want.Revision, want.Harness = got.Revision, "kotel"
	if !reflect.DeepEqual(got, want) {
		t.Fatal("harness change modified another setting")
	}
}

func TestOpenAIReplaceCredential(t *testing.T) {
	keyring.MockInit()
	st, err := core.Open(filepath.Join(t.TempDir(), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{store: st}
	s.openAI.transport = openAITransport(func(r *http.Request) (*http.Response, error) {
		code, body := http.StatusOK, `{"data":[{"id":"gpt-5-test"}]}`
		if r.Header.Get("Authorization") == "Bearer sk-rejected" {
			code, body = http.StatusUnauthorized, "sk-rejected"
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	save := func(key, revision string) error {
		data, e := json.Marshal(map[string]any{"action": "save", "key": key, "enabled": true, "devices": []string{"local"}, "revision": revision})
		if e != nil {
			t.Fatal(e)
		}
		_, e = s.ConfigureOpenAI(t.Context(), data)
		return e
	}
	if err := save("sk-first", ""); err != nil {
		t.Fatal(err)
	}
	first, err := st.OpenAISettings()
	if err != nil {
		t.Fatal(err)
	}
	if err := save("sk-rejected", first.Revision); err == nil || strings.Contains(err.Error(), "sk-rejected") {
		t.Fatal("failed replacement must not expose the rejected credential")
	}
	unchanged, err := st.OpenAISettings()
	if err != nil || unchanged.Revision != first.Revision || unchanged.Route != first.Route || !unchanged.Allows("local") {
		t.Fatal("rejected key changed the active route")
	}
	if k, e := keyring.Get(keyService, unchanged.KeyRef); e != nil || k != "sk-first" {
		t.Fatal("lost the original credential")
	}
	if err := save("sk-second", first.Revision); err != nil {
		t.Fatal(err)
	}
	second, err := st.OpenAISettings()
	if err != nil || first.KeyRef == second.KeyRef || first.Route == second.Route {
		t.Fatal("replacement reused an old reference")
	}
	if _, e := keyring.Get(keyService, first.KeyRef); e != keyring.ErrNotFound {
		t.Fatal("superseded credential still present")
	}
	if k, e := keyring.Get(keyService, second.KeyRef); e != nil || k != "sk-second" {
		t.Fatal("replacement credential missing")
	}
	if _, e := s.openAIChat(t.Context(), broker.Network{}, "local", localagent.OpenAIEndpoint+first.Route, "/chat/completions", []byte(`{"model":"gpt-5-test"}`)); e == nil {
		t.Fatal("existing task switched to the new key")
	}
}
