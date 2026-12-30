package supervisor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

// The fake CLI receives a private MCP channel, never the project folder.
const nativeScript = `#!/bin/sh
exec python3 - "$@" <<'PY'
import os, urllib.request, json, sys
assert os.environ['AGENT_MESSENGER_WORKER_RUN']=='native'
if 'PROVIDER'=='antigravity':
    assert '--no-server' in sys.argv
if 'PROVIDER'=='codex':
    assert 'mcp_servers.kotel_task.default_tools_approval_mode="approve"' in sys.argv
    assert '--ignore-user-config' in sys.argv and '--sandbox' in sys.argv and 'read-only' in sys.argv
    assert '--trust' not in sys.argv and '--dangerously-bypass-approvals-and-sandbox' not in sys.argv
    for feature in ['shell_tool','multi_agent','hooks','apps','plugins','browser_use','computer_use']:
        assert sys.argv[sys.argv.index(feature)-1]=='--disable'
url=os.environ['AGENT_MESSENGER_TASK'].split('native:',1)[1]
def rpc(method, **params):
    raw=json.dumps(dict(method=method,params=params,id=1)).encode()
    with urllib.request.urlopen(url,raw,timeout=8) as f:
        return json.load(f)['result']
def call(name,**args):
    return rpc('tools/call',name=name,arguments=args)
assert call('read_file',path='source.txt')['isError']
assert 'inspect' in call('read_task')['content'][0]['text']
assert 'run_command' not in [t['name'] for t in rpc('tools/list')['tools']]
assert call('run_command',command='true')['isError']
assert 'original' in call('read_file',path='source.txt')['content'][0]['text']
# paired image checks
assert not call('write_file',path='answer.txt',content='done')['isError']
assert not os.path.exists('answer.txt')
if 'PROVIDER'=='antigravity':
    print('{"event":"init","conversation_id":"00000000-0000-4000-8000-000000000001"}')
    print('{"event":"result","result":{"conversation_id":"00000000-0000-4000-8000-000000000001","status":"SUCCESS","response":"official agent done"}}')
    exit()
if 'PROVIDER'!='codex':
    print('{"type":"result","subtype":"success","is_error":false,"session_id":"00000000-0000-4000-8000-000000000001","result":"official agent done"}')
    exit()
print('{"type":"thread.started","thread_id":"00000000-0000-4000-8000-000000000001"}')
print('{"type":"item.completed","item":{"type":"agent_message","text":"official agent done"}}')
print('{"type":"turn.completed"}')
PY
`

func TestNativePaired(t *testing.T) {
	for _, provider := range []string{"codex", "claude", "antigravity", "cursor"} {
		t.Run(provider, func(t *testing.T) { testNativePaired(t, provider, false, "") })
	}
	t.Run("codex-reverse", func(t *testing.T) { testNativePaired(t, "codex", true, "") })
}
func TestNativePairedTaskNote(t *testing.T) {
	testNativePaired(t, "antigravity", false, "note")
}

type pairedNoteSink struct {
	store *core.Store
	run   core.TaskRun
}

func (s pairedNoteSink) ReadTask(include bool) (string, error) {
	brief, err := s.store.ReadTask(s.run.ID, s.run.Receipt, include)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(brief)
	return string(raw), err
}

func (s pairedNoteSink) CheckTaskNotes(req tasknotes.Request) (tasknotes.Checkpoint, error) {
	return s.store.CheckTaskNotes(s.run.ID, s.run.Receipt, req)
}

func (s pairedNoteSink) TaskNotesPending() bool {
	return s.store.TaskNotesPending(s.run.ID)
}

func (s pairedNoteSink) Report(text, _, _ string, _, _ []string) error {
	return s.store.RecordDisposition(s.run.ID, s.run.Receipt, core.DispositionReport, text)
}

func (s pairedNoteSink) Ask(text string) error {
	return s.store.RecordDisposition(s.run.ID, s.run.Receipt, core.DispositionAsk, text)
}

func (s pairedNoteSink) AskOwner(text string) error {
	return s.store.RecordDisposition(s.run.ID, s.run.Receipt, core.DispositionAskOwner, text)
}

func TestPairedAntigravityCommandTimeout(t *testing.T) {
	for _, outcome := range []string{"continue", "refused"} {
		t.Run(outcome, func(t *testing.T) { testNativePaired(t, "antigravity", false, outcome) })
	}
}

func testNativePaired(t *testing.T, provider string, reverse bool, scenario string) {
	liveNote := scenario == "note"
	afterTimeout := scenario == "continue" || scenario == "refused"
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	if reverse {
		a, b = b, a
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	script := nativeScript
	if provider == "codex" {
		settings, err := a.server.CodexContext(ctx, broker.CodexContextRequest{})
		must(err)
		_, err = a.server.CodexContext(ctx, broker.CodexContextRequest{Revision: settings.Revision, Choices: map[string]int{"gpt-6.2-sol": 400000}})
		must(err)
		script = strings.Replace(script, "# paired image checks", `assert sys.argv.count('model_context_window=400000') == 1`, 1)
	}
	steps := 2
	if provider == "antigravity" && !afterTimeout {
		steps += 4
		script = strings.Replace(script, "# paired image checks", `import base64
assert 'WebP' in next(t for t in rpc('tools/list')['tools'] if t['name']=='read_file')['description']
pic = call('read_file',path='icon.PNG')
assert not pic['isError'] and len(pic['content'])==1
block, = pic['content']
assert set(block)=={'type','mimeType','data'} and block['type']=='image' and block['mimeType']=='image/png'
raw = base64.b64decode(block['data'], validate=True)
assert raw.startswith(b'\x89PNG\r\n\x1a\n') and raw[-8:-4]==b'IEND'
for path, mime, magic in [('photo.jpeg','image/jpeg',b'\xff\xd8'),('icon.webp','image/webp',b'RIFF')]:
    reply = call('read_file',path=path)
    image, = reply['content']
    assert not reply['isError'] and image['type']=='image' and image['mimeType']==mime
    assert base64.b64decode(image['data'], validate=True).startswith(magic)
assert call('read_file',path='../outside.png')['isError']`, 1)
	}
	if liveNote {
		steps += 4 // Empty check, read, acknowledge, and verify no duplicate.
		script = strings.Replace(script, "assert 'original' in call('read_file',path='source.txt')['content'][0]['text']", `assert 'check_task_notes' in [t['name'] for t in rpc('tools/list')['tools']]
def notes(**args):
    out = call('check_task_notes',**args)
    assert not out['isError']
    return json.loads(out['content'][0]['text'])['note']
assert notes() is None
result = call('read_file',path='source.txt')
assert 'original' in result['content'][0]['text']
assert 'Call check_task_notes' in result['content'][1]['text']
note = notes()
assert note['text'] == 'Уточнение: запиши исправленный результат'
assert notes(acknowledge=note['id']) is None
assert notes() is None`, 1)
		script = strings.Replace(script, "content='done'", "content='corrected'", 1)
	}

	if afterTimeout {
		script = strings.Replace(script, `assert 'run_command' not in [t['name'] for t in rpc('tools/list')['tools']]
assert call('run_command',command='true')['isError']`, `tool = next(t for t in rpc('tools/list')['tools'] if t['name']=='run_command')
assert 'timeout_seconds' in tool['inputSchema']['properties']
reply = call('run_command',command='cm() { printf "started\n" >> attempts; echo partial-output; /bin/sleep 8; }; cm diff source.txt',timeout_seconds=1)
assert reply['isError']
output = reply['content'][0]['text']
assert 'Command timed out after 1s' in output and 'partial-output' in output and 'cm cat' in output
assert call('read_file',path='attempts')['content'][0]['text'].count('started') == 1`, 1)
		steps += 2
	}
	model := fixtureWorkspaceHost(t, b, provider, strings.ReplaceAll(script, "PROVIDER", provider))
	must(a.store.RemoveComputerAgent("codex"))
	must(b.store.SetShareWorkspaceAgent(provider, true))
	b.server.ReportPresence(ctx)
	a.server.ReportPresence(ctx)
	peers := a.server.Status().Peers
	if len(peers) != 1 || !peers[0].Ready.NativeTools || len(peers[0].Agents) != 1 || !peers[0].Agents[0].SplitWorkspace {
		t.Fatalf("missing native permission %+v", peers)
	}
	access := "standard"
	if afterTimeout {
		access = "full"
	}
	id, err := a.OwnerStartWithAgentHost(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "inspect", Provider: provider, Model: model, OpID: "native", AgentComputer: peers[0].ID, Access: access})
	must(err)
	snap, err := a.store.LocalTaskLaunchSettings(id)
	must(err)
	peer, endpoint, ok := localagent.ParseNetworkEndpointID(snap.Endpoint.ID)
	if !ok || peer != peers[0].ID {
		t.Fatal("endpoint")
	}
	url, token, err := a.EnsureModelProxyLoopback()
	must(err)
	defer a.closeModelProxy()
	done := make(chan struct{})
	go func() { defer close(done); b.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-done }()
	snap.Endpoint.BaseURL = url + "/proxy/" + peer + "/" + endpoint
	snap.Endpoint.APIKey = token
	dir := filepath.Join(a.root, "game")
	must(os.MkdirAll(dir, 0700))
	must(os.WriteFile(filepath.Join(dir, "source.txt"), []byte("original"), 0600))
	if provider == "antigravity" && !afterTimeout {
		var pic bytes.Buffer
		must(png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 16, 16))))
		must(os.WriteFile(filepath.Join(dir, "icon.PNG"), pic.Bytes(), 0600))
		must(os.WriteFile(filepath.Join(dir, "..", "outside.png"), pic.Bytes(), 0600))
		pic.Reset()
		must(jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil))
		must(os.WriteFile(filepath.Join(dir, "photo.jpeg"), pic.Bytes(), 0600))
		webp, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
		must(err)
		must(os.WriteFile(filepath.Join(dir, "icon.webp"), webp, 0600))
	}
	opts := localagent.RunOptions{Snapshot: snap, Workspace: dir, OwnerChat: true, InitialUser: "inspect", JournalPath: filepath.Join(a.root, "native.jsonl")}
	wantFile := "done"
	if liveNote {
		wantFile = "corrected"
		intents, err := a.store.NextTaskRunIntents(10)
		must(err)
		if len(intents) != 1 {
			t.Fatalf("wanted one task launch, got %v", intents)
		}
		run, _, err := a.store.BeginTaskRun(intents[0], "native-note-fixture")
		must(err)
		must(a.store.RecordTaskRunProcess(run.ID, platform.Observation{PID: 7, PGID: 7, StartToken: "fixture", BootID: "fixture"}))
		session, err := core.NewSessionUUID()
		must(err)
		must(a.store.BindTaskSession(run.ID, session))
		opts.Sink, opts.OwnerChat = pairedNoteSink{a.store, run}, false
		sent := false
		opts.Emit = func(ev localagent.Event) {
			if ev.Type == "command_start" && strings.Contains(ev.Text, "source.txt") && !sent {
				must(a.store.AddCoordinatorNote("Game", id, "native-live-note", "Уточнение: запиши исправленный результат"))
				sent = true
			}
		}
		defer func() {
			if !sent {
				t.Error("did not send the note during a tool step")
			}
		}()
	}

	if afterTimeout {
		opts.FullAccess = true
		opts.Emit = func(event localagent.Event) {
			if event.Type == "command_end" && event.Description == "local:command_timeout:1" && scenario == "refused" {
				must(b.store.SetShareWorkspaceAgent(provider, false))
			}
		}
	}
	result, err := localagent.Run(ctx, opts)
	if afterTimeout {
		attempts, readErr := os.ReadFile(filepath.Join(dir, "attempts"))
		must(readErr)
		if string(attempts) != "started\n" {
			t.Fatalf("command ran more than once: %q", attempts)
		}
	}
	if scenario == "refused" {
		if result.Completed || result.Steps != 1 || err == nil ||
			!strings.Contains(err.Error(), "команды (1 с)") ||
			!strings.Contains(err.Error(), "Доступ к агенту закрыт (HTTP 403)") ||
			strings.Contains(err.Error(), snap.Endpoint.BaseURL) {
			t.Fatal(result, err)
		}
		return
	}
	must(err)
	data, err := os.ReadFile(filepath.Join(dir, "answer.txt"))
	must(err)
	if !result.Completed || result.FinalText != "official agent done" || result.Steps != steps || string(data) != wantFile {
		t.Fatal(result)
	}
	if liveNote {
		run := opts.Sink.(pairedNoteSink).run
		_, err := a.store.FinishTaskRun(run.ID, core.RunEvidence{ExitObserved: true, GroupEmpty: true, ProviderOK: true})
		must(err)
		task, err := a.store.TaskByID(id)
		must(err)
		if task.State != "done" {
			t.Fatalf("original run did not publish its report: %s", task.State)
		}
		intents, err := a.store.NextTaskRunIntents(10)
		must(err)
		if len(intents) != 0 {
			t.Fatalf("acknowledged note enqueued another run: %v", intents)
		}
		opts.Emit, opts.Sink, opts.OwnerChat = nil, nil, true
	}

	journal, err := os.ReadFile(opts.JournalPath)
	must(err)
	if bytes.Contains(journal, []byte("iVBORw0KGgo")) {
		t.Fatal("image persisted in journal")
	}
	must(b.store.SetShareWorkspaceAgent(provider, false))
	opts.JournalPath = filepath.Join(a.root, "revoked.jsonl")
	if _, err = localagent.Run(ctx, opts); err == nil {
		t.Fatal("revoked agent started")
	}
}

func TestNetworkOnlyPresence(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s, _ := netComputer(t, ctx, "project")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	peer := core.NetPeer{ID: "host", Name: "MacBook", Host: true, Age: 1, Ready: &core.NetReady{SharedModels: []broker.PresenceLocalModel{
		{ID: "ep-mac", Model: "Qwen3", Name: "Qwen 3", Mode: "managed", State: "unloaded", ShareScope: "my_network"},
		{ID: "ep-secret", Model: "Internal", Name: "Private", Mode: "managed", State: "loaded", ShareScope: "local"},
	}}}
	must(s.store.SetNetwork("personal", "dev-b", []core.NetPeer{peer}))
	presence, err := s.presence()
	must(err)
	if len(presence.LocalAgents) != 1 || presence.LocalAgents[0].NetworkEndpoint != "net:host:ep-mac" || presence.LocalAgents[0].Harness != "kotel" {
		t.Fatal("missing or private binding", presence.LocalAgents)
	}
	found := false
	for _, a := range presence.Agents {
		if a.Agent == "local" && a.DefaultAccess == "full" && len(a.Models) == 1 && a.Models[0] == presence.LocalAgents[0].ID {
			found = true
		}
	}
	if !found || !s.store.LocalWorkerMissing() {
		t.Fatal("implicit worker registration")
	}
	exe, err := os.Executable()
	must(err)
	must(s.store.SetComputerAgent("local", exe, "", "worker"))
	must(s.store.SetAgentPaused("local", true))
	presence, err = s.presence()
	must(err)
	if len(presence.LocalAgents) > 0 {
		t.Fatal("paused worker offered a network model")
	}
}

// The project can read a complete call before the broker acknowledges it
// to the host. Hold the first response open to force that ordering.
func TestNativeResultBeforeAcknowledgement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	project, host := pairedModelComputers(t, ctx)
	const provider = "antigravity"
	model := fixtureWorkspaceHost(t, host, provider, strings.ReplaceAll(nativeScript, "PROVIDER", provider))
	if err := host.store.SetShareWorkspaceAgent(provider, true); err != nil {
		t.Fatal(err)
	}
	host.server.ReportPresence(ctx)
	project.server.ReportPresence(ctx)
	n, _ := project.server.Network()
	hn, _ := host.server.Network()
	done := make(chan struct{})
	go func() { defer close(done); host.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-done; host.bg.Wait() }()
	const id = "1234567890abcdef1234567890abcdef"
	turn := func(req localagent.NativeExchange, status int) localagent.NativeReply {
		t.Helper()
		req.Session = id
		body, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := project.server.DoModelProxy(ctx, n, hn.Self, localagent.NativeEndpoint(provider, n.BrokerID), http.MethodPost, localagent.NativeTurnPath, body)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		if resp.StatusCode != status {
			t.Fatalf("turn status %d, want %d", resp.StatusCode, status)
		}
		var reply localagent.NativeReply
		if status == http.StatusForbidden {
			return reply
		}
		if status == http.StatusConflict {
			var problem struct{ Error struct{ Message string } }
			want := "Неожиданный ответ инструмента"
			if req.Recover {
				want = "Ответ агента недоступен"
			}
			if err := json.NewDecoder(resp.Body).Decode(&problem); err != nil || problem.Error.Message != want {
				t.Fatalf("unexpected conflict: %v %v", problem, err)
			}
			return reply
		}
		if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	tools := localagent.NewToolbox("", false, false, false, nil, time.Minute).Definitions()
	var defs []localagent.ToolDef
	for _, d := range tools {
		if d.Function.Name == "read_file" || d.Function.Name == "write_file" {
			defs = append(defs, d)
		}
	}
	first := turn(localagent.NativeExchange{Sequence: 1, Model: model, Brief: "inspect", Tools: defs}, http.StatusOK)
	if first.Call == nil || first.Call.Function.Name != "read_file" {
		t.Fatal("expected read")
	}
	lookup := localagent.NativeExchange{Sequence: 2, Recover: true}
	turn(lookup, http.StatusConflict)
	wrong := "another tool result"
	lookup.ExpectedResultID = &wrong
	turn(lookup, http.StatusConflict)
	lookup.ExpectedResultID = &first.Call.ID
	if pending := turn(lookup, http.StatusOK); !pending.TurnPending || pending.Sequence != 2 || pending.Call != nil {
		t.Fatal("expected confirmation that the original result is still pending")
	}
	// Updating the executable must block new launches until a fresh
	// capability probe, without revoking an already isolated process.
	agent, err := host.store.WorkspacePresence(provider)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(agent.CLI, agent.CLI+".old"); err != nil {
		t.Fatal(err)
	}
	if _, ok := host.workspaceLauncher(agent); ok {
		t.Fatal("launched an unverified replacement")
	}
	result := localagent.NativeExchange{Sequence: 2, ResultID: first.Call.ID, Output: "original"}
	second := turn(result, http.StatusOK)
	if second.Call == nil || second.Call.Function.Name != "write_file" {
		t.Fatal("expected write")
	}
	cached := turn(lookup, http.StatusOK)
	if cached.Call == nil || cached.Call.ID != second.Call.ID {
		t.Fatal("lost response was not recovered")
	}
	result.Sequence = 3
	turn(result, http.StatusConflict)
	final := turn(localagent.NativeExchange{Sequence: 3, ResultID: second.Call.ID, Output: "done"}, http.StatusOK)
	if turn(localagent.NativeExchange{Sequence: 3, Recover: true}, http.StatusOK).Final != final.Final {
		t.Fatal("final reply lost")
	}
	if err := host.store.SetShareWorkspaceAgent(provider, false); err != nil {
		t.Fatal(err)
	}
	turn(localagent.NativeExchange{Sequence: 3, Recover: true}, http.StatusForbidden)
	if final.Final != "official agent done" {
		t.Fatal("missing final answer")
	}
}

// Hold all five sessions at a project tool barrier, then complete each
// through the same broker. These are legacy clients without reply lookup.
func TestFiveNativeSessions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	host, project := pairedModelComputers(t, ctx)
	const provider = "antigravity"
	model := fixtureWorkspaceHost(t, host, provider, strings.ReplaceAll(nativeScript, "PROVIDER", provider))
	if err := host.store.SetShareWorkspaceAgent(provider, true); err != nil {
		t.Fatal(err)
	}
	host.server.ReportPresence(ctx)
	project.server.ReportPresence(ctx)
	n, _ := project.server.Network()
	hn, _ := host.server.Network()
	done := make(chan struct{})
	go func() { defer close(done); host.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-done; host.bg.Wait() }()
	turn := func(i int, req localagent.NativeExchange) localagent.NativeReply {
		t.Helper()
		req.Session = strings.Repeat(string(rune('a'+i)), 32)
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := project.server.DoModelProxy(ctx, n, hn.Self, localagent.NativeEndpoint(provider, n.BrokerID), http.MethodPost, localagent.NativeTurnPath, raw)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var reply localagent.NativeReply
		if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&reply) != nil || reply.Error != "" || reply.Sequence != 0 {
			t.Fatalf("session %d: %d %v", i, resp.StatusCode, reply.Error)
		}
		return reply
	}
	var defs []localagent.ToolDef
	for _, d := range localagent.NewToolbox("", false, false, false, nil, time.Minute).Definitions() {
		if d.Function.Name == "read_file" || d.Function.Name == "write_file" {
			defs = append(defs, d)
		}
	}
	var active [5]string
	for i := range active {
		first := turn(i, localagent.NativeExchange{Model: model, Brief: "inspect", Tools: defs})
		if first.Call == nil || first.Call.Function.Name != "read_file" {
			t.Fatal("missing initial read", i)
		}
		active[i] = first.Call.ID
	}
	for i, id := range active {
		next := turn(i, localagent.NativeExchange{ResultID: id, Output: "original"})
		if next.Call == nil || next.Call.Function.Name != "write_file" {
			t.Fatal("missing write", i)
		}
		final := turn(i, localagent.NativeExchange{ResultID: next.Call.ID, Output: "done"})
		if final.Final != "official agent done" {
			t.Fatal("missing final", i)
		}
	}
}

func TestNativeAgentExitBeforeRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	t.Setenv("HOME", t.TempDir())
	prefix, _, _ := strings.Cut(nativeScript, "assert call('read_file'")
	prefix = strings.ReplaceAll(prefix, "PROVIDER", "antigravity")
	for _, tc := range []struct{ name, calls, want string }{
		{"unconfirmed", "", "[mcp_unconfirmed]"},
		{"initialized", "rpc('initialize', protocolVersion='2024-11-05')\n", "[mcp_initialized]"},
		{"listed", "rpc('tools/list')\n", "[mcp_tools_listed]"},
		{"read", "call('read_task')\n", "Агент не подтвердил выполнение"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			session := &nativeSession{ctx: ctx, model: "gemini-4-hydrogen-medium", brief: "fictional task"}
			script := prefix + tc.calls + "print('private fixture output')\nsys.exit(7)\nPY\n"
			reply := runNativeAgent(session, core.AgentPresence{Agent: "antigravity"}, []string{"/bin/sh", "-c", script, "fixture", "--no-server"})
			if !strings.HasPrefix(reply.Error, tc.want) || strings.Contains(reply.Error, "private fixture output") || reply.Final != "" {
				t.Fatalf("incorrect startup diagnosis: %+v", reply)
			}
		})
	}

	reply := runNativeAgent(&nativeSession{ctx: t.Context(), model: "gemini-4-hydrogen-medium"},
		core.AgentPresence{Agent: "antigravity"}, []string{filepath.Join(t.TempDir(), "missing-cli")})
	if reply.Error == "" || strings.Contains(reply.Error, "[mcp_") || reply.Final != "" {
		t.Fatalf("CLI launch failure: %+v", reply)
	}
}

func TestNativeDiscoveryEvidence(t *testing.T) {
	w := &nativeSession{ctx: context.Background(), brief: "fixture"}
	if !strings.Contains(w.unreadReason(), "не зафиксировал подключение") {
		t.Fatal(w.unreadReason())
	}
	for _, tc := range []struct{ path, method, want string }{
		{"/other", "tools/list", "[mcp_unconfirmed]"},
		{"/fixture", "initialize", "[mcp_initialized]"},
		{"/fixture", "resources/list", "Есть подключение MCP"},
		{"/fixture", "tools/list", "[mcp_tools_listed]"},
	} {
		r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"id":1,"method":"`+tc.method+`"}`))
		resp := httptest.NewRecorder()
		w.serve("/fixture", resp, r)
		if !strings.Contains(w.unreadReason(), tc.want) || w.read.Load() {
			t.Fatal(tc.method, w.unreadReason())
		}
		if w.listed.Load() && !strings.Contains(resp.Body.String(), `"name":"read_task"`) {
			t.Fatal("missing tool")
		}
	}
}

// A single periodic check is shared by all sessions. Model listing can fail
// briefly without a logout. A definite logout must still stop every session.
func TestNativeSharedStatusDuringParallelWork(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	host, project := pairedModelComputers(t, ctx)
	const provider = "antigravity"
	const script = `#!/bin/sh
case "$1" in
--version)
  if [ ! -f "$0.checked" ]; then touch "$0.checked"; exit 1; fi
  echo 1.6.4;;
models)
  echo probe >> "$0.probes"
  case $(wc -l < "$0.probes" | tr -d ' ') in
  1|2) exit 1;;
  3) printf 'gemini-helium\tHelium\n';;
  *) echo 'Error: Please sign in to view available models. Launch the CLI without arguments to sign in.' >&2; exit 1;;
  esac;;
--help) printf '%s\n' --model --effort --settings -p --disable-slash-commands --sandbox --output-format --no-server;;
*) exit 7;;
esac
`
	model := fixtureWorkspaceHost(t, host, provider, script)
	if err := host.store.SetShareWorkspaceAgent(provider, true); err != nil {
		t.Fatal(err)
	}
	host.server.ReportPresence(ctx)
	project.server.ReportPresence(ctx)
	hn, _ := host.server.Network()
	pn, _ := project.server.Network()
	id := nativeID{network: hn, peer: pn.Self, provider: provider}
	agent, program := host.nativeGrant(id, model)
	if len(program) == 0 {
		t.Fatal("missing initial grant")
	}
	var sessions [5]*nativeSession
	for i := range sessions {
		live, stop := context.WithCancel(ctx)
		defer stop()
		s := &nativeSession{ctx: live, cancel: stop, model: model, cli: agent.CLI, environment: agent.Environment, replies: make(chan localagent.NativeReply, 1), lease: time.AfterFunc(time.Minute, stop)}
		defer s.lease.Stop()
		s.replies <- localagent.NativeReply{}
		sessions[i] = s
	}
	done := make(chan struct{})
	go func() { host.refreshAgentAuthentication(ctx); close(done) }()
	for {
		host.agentAuthentication.RLock()
		waiting := host.agentAuthentication.agents[provider].rechecking
		host.agentAuthentication.RUnlock()
		if waiting != nil {
			break
		}
		select {
		case <-done:
			t.Fatal("no shared check")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if _, program := host.nativeGrant(id, model); len(program) != 0 {
		t.Error("new launch allowed before confirmation")
	}
	for i, s := range sessions {
		if _, status, _ := host.nextNativeReply(ctx, id, s, localagent.NativeExchange{Sequence: 1}); status != http.StatusOK {
			t.Errorf("session %d interrupted after temporary status failure: HTTP %d", i, status)
		}
	}
	<-done
	host.refreshAgentAuthentication(ctx)
	for i, s := range sessions {
		if _, status, _ := host.nextNativeReply(ctx, id, s, localagent.NativeExchange{Sequence: 2}); status != http.StatusForbidden || s.ctx.Err() == nil {
			t.Errorf("session %d survived logout: HTTP %d", i, status)
		}
	}
	if raw, err := os.ReadFile(agent.CLI + ".probes"); err != nil || strings.Count(string(raw), "probe") != 4 {
		t.Fatal("unexpected number of status checks", err, string(raw))
	}
}

func TestNativeCancelledRecheckKeepsSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	t.Setenv("HOME", t.TempDir())
	ctx, stopPair := context.WithTimeout(t.Context(), 25*time.Second)
	defer stopPair()
	host, project := pairedModelComputers(t, ctx)
	const provider = "antigravity"
	model := fixtureWorkspaceHost(t, host, provider)
	if err := host.store.SetShareWorkspaceAgent(provider, true); err != nil {
		t.Fatal(err)
	}
	host.server.ReportPresence(t.Context())
	project.server.ReportPresence(t.Context())
	network, _ := host.server.Network()
	peer, _ := project.server.Network()
	id := nativeID{network: network, peer: peer.Self, provider: provider}
	agent, program := host.nativeGrant(id, model)
	if len(program) == 0 {
		t.Fatal("fixture is missing a grant")
	}

	live, stop := context.WithCancel(t.Context())
	defer stop()
	session := &nativeSession{ctx: live, cancel: stop, model: model, cli: agent.CLI, environment: agent.Environment,
		last: localagent.NativeReply{Sequence: 1, Final: "verified"}}
	host.agentAuthentication.Lock()
	confirmed := host.agentAuthentication.agents[provider]
	rechecking := make(chan struct{})
	host.agentAuthentication.agents[provider] = agentAuthentication{rechecking: rechecking}
	host.agentAuthentication.Unlock()
	defer close(rechecking)

	request := localagent.NativeExchange{Sequence: 1, Recover: true}
	poll, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	if _, status, message := host.nextNativeReply(poll, id, session, request); status != 0 || live.Err() != nil {
		t.Fatalf("interrupted lookup ended the session: HTTP %d %q, session %v", status, message, live.Err())
	}
	host.agentAuthentication.Lock()
	host.agentAuthentication.agents[provider] = confirmed
	host.agentAuthentication.Unlock()
	if reply, status, message := host.nextNativeReply(t.Context(), id, session, request); status != http.StatusOK || reply.Final != "verified" {
		t.Fatalf("lost cached reply: HTTP %d %q, reply %+v", status, message, reply)
	}
}

func TestNativeAntigravityStartupRecovery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	prefix, _, _ := strings.Cut(nativeScript, "assert call('read_file'")
	prefix = strings.ReplaceAll(prefix, "PROVIDER", "antigravity")
	_, success, _ := strings.Cut(nativeScript, "assert not os.path.exists('answer.txt')")
	success = strings.ReplaceAll(success, "PROVIDER", "antigravity")
	for _, tc := range []struct {
		name, fault string
		attempts    int
		ok          bool
	}{
		{"exit before read", "if n==1: sys.exit(1)", 2, true},
		{"clean exit before read", "if n==1: sys.exit(0)", 2, true},
		{"persistent failure", "sys.exit(1)", 2, false},
		{"after delivery", "call('read_task'); sys.exit(1)", 1, false},
		{"no discovery", "", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			path := filepath.Join(t.TempDir(), "attempts")
			t.Setenv("KOTEL_ATTEMPT_LOG", path)
			script := prefix + `
with open(os.environ['KOTEL_ATTEMPT_LOG'],'a+') as f:
    f.seek(0)
    urls=f.read().splitlines()
    assert url not in urls
    n=len(urls)+1
    print(url,file=f)
`
			if tc.fault == "" {
				script += "sys.exit(1)\n"
			}
			script += "rpc('tools/list')\n" + tc.fault + "\nassert 'fixture' in call('read_task')['content'][0]['text']\n" + success
			w := &nativeSession{ctx: ctx, model: "gemini-4-neon-medium", brief: "fixture"}
			reply := runNativeAgent(w, core.AgentPresence{Agent: "antigravity"}, []string{"/bin/sh", "-c", script, "fixture", "--no-server"})
			data, err := os.ReadFile(path)
			if err != nil || bytes.Count(data, []byte("\n")) != tc.attempts || (reply.Final == "official agent done") != tc.ok || (reply.Error == "") != tc.ok {
				t.Fatalf("attempts=%d err=%v reply=%+v", bytes.Count(data, []byte("\n")), err, reply)
			}
		})
	}
}

func TestNativeImagePreviewZoom(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1100, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 1100; x++ {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+3] = byte(x*y), 255
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	var p nativeImagePreview
	content, failed := p.open(b.Bytes())
	if failed || len(content) != 2 || len(content[0]["data"].([]byte)) > inlinePictureBytes || !strings.Contains(content[1]["text"].(string), p.id) {
		t.Fatal("missing bounded preview or reference")
	}
	request := func(x int) json.RawMessage {
		raw, _ := json.Marshal(map[string]any{"image_id": p.id, "x": x, "y": 500, "width": 32, "height": 24})
		return raw
	}
	good := request(900)
	crop := p.inspect(good)
	if crop["isError"] != false {
		t.Fatal("valid crop failed")
	}
	data := crop["content"].([]map[string]any)[0]["data"].([]byte)
	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds() != image.Rect(0, 0, 32, 24) || len(data) > inlinePictureBytes {
		t.Fatal("incorrect crop")
	}
	if p.inspect(request(-1))["isError"] != true || p.inspect(request(1090))["isError"] != true {
		t.Fatal("accepted invalid region")
	}
	p.open(b.Bytes())
	if p.inspect(good)["isError"] != true {
		t.Fatal("reused stale preview id")
	}
}
