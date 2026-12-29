package supervisor

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

const nativeWorkerChatScript = `#!/bin/sh
exec python3 - "$@" <<'PY'
import json, os, urllib.request

url = os.environ['AGENT_MESSENGER_TASK'].split('native:', 1)[1]
def rpc(method, **params):
    raw = json.dumps(dict(method=method, params=params, id=1)).encode()
    with urllib.request.urlopen(url, raw, timeout=8) as response:
        return json.load(response)['result']

def tool(name, **args):
    result = rpc('tools/call', name=name, arguments=args)
    assert not result['isError'], result
    return result['content'][0]['text']

def check_chat():
    rpc('initialize', protocolVersion='2025-06-18')
    brief = tool('read_task')
    assert 'Inspect this project' in brief and 'No progress diary' in brief, brief
    tools = {entry['name']: entry for entry in rpc('tools/list')['tools']}
    assert 'project_chat' in tools, 'project_chat missing from native MCP tools/list: ' + ', '.join(tools)
    description = tools['project_chat']['description']
    assert 'through' in description and 'No progress diary' not in description, description
    assert 'read_task' in description and 'ask_owner' not in description, description
    inbox = json.loads(tool('project_chat', action='inbox'))
    assert inbox['people'] and 'roster_version' not in inbox, inbox
    repeated = json.loads(tool('project_chat', action='inbox'))
    assert 'people' not in repeated and repeated['messages'] == inbox['messages'], repeated
    message, = inbox['messages']
    assert message['text'] == 'Coordinator fixture message', inbox
    reply = json.loads(tool('project_chat', action='send', text='Paired worker reply',
                            op_id='paired-fixture-reply', reply_to=message['seq']))
    assert reply['recorded'], reply
    receipt = json.loads(tool('project_chat', action='read', through=message['seq']))
    assert receipt == dict(through=message['seq'], unread=0, more=False), receipt
    inbox = json.loads(tool('project_chat', action='inbox'))
    assert inbox['unread'] == 0, inbox

try:
    check_chat()
    text = 'Worker read and replied'
except AssertionError as error:
    text = str(error)
session = '00000000-0000-4000-8000-000000000001'
print(json.dumps(dict(event='init', conversation_id=session)))
print(json.dumps(dict(event='result', result=dict(conversation_id=session, status='SUCCESS', response=text))))
PY
`

type nativeWorkerChatSink struct {
	project *Supervisor
	run     core.TaskRun
}

func (s nativeWorkerChatSink) ReadTask(include bool) (string, error) {
	brief, err := s.project.store.ReadTask(s.run.ID, s.run.Receipt, include)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(brief)
	return string(raw), err
}

func (s nativeWorkerChatSink) Report(text, _, _ string, _, _ []string) error {
	return s.project.store.RecordDisposition(s.run.ID, s.run.Receipt, core.DispositionReport, text)
}

func (s nativeWorkerChatSink) Ask(text string) error {
	return s.project.store.RecordDisposition(s.run.ID, s.run.Receipt, core.DispositionAsk, text)
}

func (s nativeWorkerChatSink) AskOwner(text string) error {
	return s.project.store.RecordDisposition(s.run.ID, s.run.Receipt, core.DispositionAskOwner, text)
}

func (s nativeWorkerChatSink) HasProjectChat() bool { return true }

func (s nativeWorkerChatSink) ProjectChat(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	result, err := s.project.WorkerConversation(ctx, s.run.ID, s.run.Receipt, args)
	if err != nil {
		return nil, err
	}
	return json.Marshal(result)
}

func TestNativePairedWorkerChat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	isolateUser(t)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	project, folder := netComputer(t, ctx, "native-chat-project")
	host, _ := netComputer(t, ctx, "native-chat-agent")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const provider = "antigravity"
	model := fixtureWorkspaceHost(t, host, provider, nativeWorkerChatScript)
	check(host.store.SetShareWorkspaceAgent(provider, true))
	project.server.SetPersonalChatHandler(project.store.LocalCoordinatorChat)
	check(project.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	invite, err := project.server.Invite(project.server.Status().Host.Addresses[0])
	check(err)
	check(host.server.Connect(ctx, invite.Code, "Antigravity host"))
	host.server.ReportPresence(ctx)
	project.server.ReportPresence(ctx)
	host.server.ReportPresence(ctx)
	project.networkRound(ctx)
	host.networkRound(ctx)
	peers := project.server.Status().Peers
	if len(peers) != 1 || !peers[0].Ready.NativeTools || len(peers[0].Agents) != 1 || !peers[0].Agents[0].SplitWorkspace {
		t.Fatalf("paired model host unavailable: %+v", peers)
	}

	const coordinator = "fixture-coordinator"
	_, _, err = project.store.ClaimCoordinator("Game", coordinator, platform.Observation{})
	check(err)
	view, err := project.TeamChat(ctx, json.RawMessage(`{"action":"open"}`))
	check(err)
	chat := view.(chatWindow)
	rooms := chat.Rooms
	if len(rooms) != 2 || rooms[1].Workers == nil {
		t.Fatalf("missing workers room (state %q, problem %q): %+v", chat.State, chat.Problem, rooms)
	}
	coord := func(input core.CoordinationRequest) map[string]any {
		t.Helper()
		payload, err := json.Marshal(input)
		check(err)
		result, err := project.ProjectConversation(ctx, "Game", coordinator, payload)
		check(err)
		return result.(map[string]any)
	}
	coord(core.CoordinationRequest{Action: "workers_send", Room: "workers", Op: "fixture-coordinator-message",
		Text: "Coordinator fixture message", Audience: rooms[1].Workers.Audience})

	id, err := project.OwnerStartWithAgentHost(core.StartTaskRequest{Project: "Game", ByOwner: true, Text: "Inspect this project",
		Provider: provider, Model: model, OpID: "native-worker-chat", AgentComputer: peers[0].ID, Access: "standard"})
	check(err)
	intents, err := project.store.NextTaskRunIntents(10)
	check(err)
	if len(intents) != 1 {
		t.Fatalf("expected one launch intent for %s, got %+v", id, intents)
	}
	run, _, err := project.store.BeginTaskRun(intents[0], "native-worker-chat-fixture")
	check(err)
	check(project.store.RecordTaskRunProcess(run.ID, platform.Observation{PID: 7, PGID: 7, StartToken: "fixture", BootID: "fixture"}))
	session, err := core.NewSessionUUID()
	check(err)
	check(project.store.BindTaskSession(run.ID, session))
	snap, err := project.store.LocalTaskLaunchSettings(id)
	check(err)
	peer, endpoint, ok := localagent.ParseNetworkEndpointID(snap.Endpoint.ID)
	if !ok || peer != peers[0].ID {
		t.Fatalf("missing paired endpoint: %s", snap.Endpoint.ID)
	}
	proxy, token, err := project.EnsureModelProxyLoopback()
	check(err)
	defer project.closeModelProxy()
	done := make(chan struct{})
	go func() { defer close(done); host.runModelProxyHost(ctx) }()
	defer func() { cancel(); <-done }()
	snap.Endpoint.BaseURL, snap.Endpoint.APIKey = proxy+"/proxy/"+peer+"/"+endpoint, token
	result, err := localagent.Run(ctx, localagent.RunOptions{Snapshot: snap, Workspace: folder,
		JournalPath: filepath.Join(project.root, "worker-chat.jsonl"), Sink: nativeWorkerChatSink{project: project, run: run}})
	check(err)
	if !result.Completed || result.FinalText != "Worker read and replied" {
		t.Fatalf("unexpected paired worker result: %q", result.FinalText)
	}
	posts := coord(core.CoordinationRequest{Action: "workers_history", Room: "workers"})["messages"].([]broker.ChatPost)
	if len(posts) != 2 || posts[0].Text != "Coordinator fixture message" || posts[1].Text != "Paired worker reply" || posts[1].ReplyTo != posts[0].Seq {
		t.Fatalf("missing threaded worker reply: %+v", posts)
	}
}
