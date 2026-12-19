package supervisor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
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
		out := `{"data":[{"id":"gpt-test"}]}`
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
	reply, e := c.StreamChat(ctx, localagent.ChatRequest{Model: "gpt-test", Messages: []localagent.Message{{Role: "user", Content: "hello"}}}, localagent.StreamCallbacks{})
	if e != nil || reply.Text != "ok" {
		t.Fatal(reply, e)
	}
	v.Harness = "codex-cli"
	if e = st.SetOpenAISettings(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	wantPath = "/v1/responses"
	for _, invalid := range []string{`{"model":"gpt-test","tools":[{"type":"web_search"}]}`, `{"model":"gpt-test","tools":[{"type":"file_search"}]}`} {
		if _, e = s.openAIChat(ctx, broker.Network{}, "local", endpoint, "/responses", []byte(invalid)); e == nil {
			t.Fatal("provider tool accepted")
		}
	}
	response, e := s.openAIChat(ctx, broker.Network{}, "local", endpoint, "/responses", []byte(`{"model":"gpt-test","input":"hello","store":true}`))
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	wantPath = "/v1/chat/completions"
	v.Harness = "kotel"
	n := broker.Network{Self: "owner", BrokerID: "network"}
	if e = st.SetNetwork(n.BrokerID, n.Self, []core.NetPeer{{ID: "pc", Name: "PC", Age: 1, Ready: &core.NetReady{APIHarnesses: []string{"kotel"}}}}); e != nil {
		t.Fatal(e)
	}
	v.Devices = []string{"pc"}
	v.Owner, v.Broker = n.Self, n.BrokerID
	if e = st.SetOpenAISettings(v.Revision, v); e != nil {
		t.Fatal(e)
	}
	if v.Grant(n) == nil || v.Grant(broker.Network{}) != nil {
		t.Fatal("network binding")
	}
	body := []byte(`{"model":"gpt-test","metadata":{"private":true}}`)
	for _, peer := range []string{"local", "other", "owner", ""} {
		if _, e = s.openAIChat(ctx, n, peer, endpoint, "/chat/completions", body); e == nil {
			t.Fatal("unexpected access", peer)
		}
	}
	if _, e = s.openAIChat(ctx, broker.Network{}, "pc", endpoint, "/chat/completions", body); e == nil {
		t.Fatal("wrong network")
	}
	if _, e = s.openAIChat(ctx, n, "pc", endpoint, "/chat/completions", []byte(`{"model":"gpt-other"}`)); e == nil {
		t.Fatal("wrong model")
	}
	resp, e := s.openAIChat(ctx, n, "pc", endpoint, "/chat/completions", body)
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
	if _, e = s.openAIChat(ctx, n, "pc", endpoint, "/chat/completions", body); e == nil || calls != 4 {
		t.Fatal("revoked grant", calls)
	}
}

func TestOpenAIRejectsRedirectsAndMasksErrorBodies(t *testing.T) {
	for _, code := range []int{307, 401, 429, 500} {
		calls := 0
		api := openAIService{transport: openAITransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				t.Fatal("unexpected second request")
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Location": []string{"https://example.invalid/redirect"}}, Body: io.NopCloser(strings.NewReader("private error body"))}, nil
		})}
		_, err := api.models(t.Context(), "sk-fiction")
		if err == nil || calls != 1 || strings.Contains(err.Error(), "private") {
			t.Fatal(code, calls, err)
		}
	}
}

func TestOpenAIPairedHarness(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	keyring.MockInit()
	a, b := pairedModelComputers(t, ctx)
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
	a.openAI.transport = openAITransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer sk-test-only" {
			t.Error("unexpected auth")
		}
		out := `{"data":[{"id":"gpt-6.2-sol"}]}`
		if r.Method == "POST" {
			out = `{"choices":[{"message":{"role":"assistant","content":"paired answer"},"finish_reason":"stop"}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(out))}, nil
	})
	data, err := json.Marshal(map[string]any{"action": "save", "key": "sk-test-only", "enabled": true, "devices": []string{n.Self}})
	must(err)
	_, err = a.ConfigureOpenAI(ctx, data)
	must(err)
	a.server.ReportPresence(ctx)
	b.server.ReportPresence(ctx)
	must(b.refreshRoster(n))
	const model = "gpt-6.2-sol[effort=medium]"
	must(b.store.SetAgentModels("codex", []string{model}))
	id, _, err := b.store.StartTask(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "hello", Provider: "codex", Model: model, OpID: "manual"})
	must(err)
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
	settings, err := a.store.OpenAISettings()
	must(err)
	off, err := json.Marshal(map[string]any{"action": "toggle", "enabled": false, "revision": settings.Revision})
	must(err)
	_, err = a.ConfigureOpenAI(ctx, off)
	must(err)
	a.server.ReportPresence(ctx)
	b.server.ReportPresence(ctx)
	must(b.refreshRoster(n))
	route, err := b.store.OpenAIRoute("")
	must(err)
	if route.Host != "" {
		t.Fatal("revoked grant still visible")
	}
	frozen, err := b.store.LocalTaskLaunchSettings(id)
	must(err)
	if frozen.Endpoint.ID != snap.Endpoint.ID {
		t.Fatal("revocation rewrote existing billing")
	}
}
