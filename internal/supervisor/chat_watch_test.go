package supervisor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/mcp"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// A desktop message alone must wake the already running owner watch.
// Use the actual store, supervisor, control socket and background command.
func TestChatWatchInbox(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.MkdirTemp("", "cw")
	check(err)
	defer os.RemoveAll(root)
	st := mustStore(t, root)
	defer st.Close()
	svc := broker.NewService(ctx, root)
	defer svc.Close()
	s := &Supervisor{store: st, server: svc, ctx: ctx, root: root}
	old := core.TemporaryFolder
	core.TemporaryFolder = func(string) bool { return false }
	defer func() { core.TemporaryFolder = old }()
	folder, err := filepath.EvalSymlinks(mkdir(t, filepath.Join(root, "Game")))
	check(err)
	check(st.CreateProject("Game", folder))
	owner, err := core.NewChatID()
	check(err)
	_, _, err = st.ClaimCoordinator("Game", owner, platform.Observation{})
	check(err)
	call := func(q broker.ChatRequest) chatWindow {
		t.Helper()
		raw, _ := json.Marshal(q)
		v, err := s.TeamChat(ctx, raw)
		check(err)
		return v.(chatWindow)
	}
	v := call(broker.ChatRequest{Action: "open"})
	h := call(broker.ChatRequest{Action: "history", Scope: v.Scope, Self: v.Self, Room: "all"})
	r := call(broker.ChatRequest{Action: "open_project", Scope: v.Scope, Self: v.Self, Op: h.Projects[0].Key})
	ln, err := control.Listen(root)
	check(err)
	defer ln.Close()
	ready := make(chan struct{}, 1)
	go control.ServeDuringStartup(ln, s, func(q control.Request) (control.Response, bool) {
		if q.Cmd == "wait-coordinator-event" {
			return control.Response{}, true
		}
		if q.Cmd == "coordinator-chat" {
			status, err := s.ProjectConversation(ctx, q.Project, q.ConversationID, q.Payload)
			if err != nil {
				return control.Response{Error: err.Error()}, true
			}
			raw, _ := json.Marshal(status)
			select {
			case ready <- struct{}{}:
			default:
			}
			return control.Response{OK: true, Overview: raw}, true
		}
		return control.Response{}, false
	})
	var output bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- mcp.CoordinatorWatchMain(filepath.Join(root, dbName), []string{"--project", "Game", "--owner-chat", owner, "--after", "77"}, &output)
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("watch exited before message: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("watch did not check chat")
	}
	raw, _ := json.Marshal(broker.ChatRequest{Action: "send", Scope: v.Scope, Self: v.Self, Room: "c:" + r.Room, Text: "private fixture", Op: strings.Repeat("3", 32), Audience: r.Rooms[1].Board.Audience})
	_, err = s.TeamChat(ctx, raw)
	check(err)
	if s.flushTeamChat(ctx) {
		t.Fatal("message not flushed")
	}
	select {
	case err := <-done:
		check(err)
	case <-time.After(10 * time.Second):
		t.Fatal("watch did not wake for chat")
	}
	line := output.String()
	if !strings.Contains(line, "coordinator_chat") || !strings.Contains(line, "chat_unread=1") || !strings.Contains(line, "after=77") || strings.Contains(line, "private fixture") {
		t.Fatal(line)
	}
	inbox, err := s.ProjectConversation(ctx, "Game", owner, []byte(`{"action":"inbox"}`))
	check(err)
	msg := inbox.(map[string]any)["messages"].([]broker.ChatPost)
	if len(msg) != 1 || msg[0].Text != "private fixture" || msg[0].CoordinatorIdentity == nil || !msg[0].IsMyOwner {
		t.Fatal("watch consumed message or lost owner identity")
	}
	if cursor, err := st.LatestTaskEvent("Game"); err != nil || cursor != 0 {
		t.Fatal(cursor, err)
	}
}
