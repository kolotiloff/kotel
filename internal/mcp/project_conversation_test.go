package mcp

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestTeamChatCoordinatorTool(t *testing.T) {
	st := newCoordinatorStore(t)
	root, err := os.MkdirTemp("", "cc")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ln, err := control.Listen(root)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c := &coordinator{store: st, project: "Game", chat: "active", dataRoot: root}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	invoke := func(args string) (any, error) {
		return c.call(ctx, json.RawMessage(`{"name":"coordinator_chat","arguments":`+args+`}`))
	}
	if _, err := invoke(`{"action":"inbox"}`); err == nil {
		t.Fatal("unbound read")
	}
	if _, _, err := st.ClaimCoordinator("Game", c.chat, platform.Observation{}); err != nil {
		t.Fatal(err)
	}
	observer := &coordinator{store: st, project: "Game", chat: "independent", dataRoot: root}
	if _, e := observer.call(ctx, json.RawMessage(`{"name":"coordinator_chat","arguments":{"action":"inbox"}}`)); e == nil || !strings.Contains(e.Error(), "administrator_chat") {
		t.Fatal("observer needs the private tool hint", e)
	}
	for _, args := range []string{`{"action":"send","project":"Other"}`, `{"action":"history","thread":"other"}`, `{"action":"join"}`} {
		if _, e := observer.call(ctx, json.RawMessage(`{"name":"administrator_chat","arguments":`+args+`}`)); e == nil {
			t.Fatal("accepted routing override", args)
		}
	}
	if name, err := st.CoordinatorChat("Game"); err != nil || name != c.chat {
		t.Fatal("observer replaced coordinator")
	}
	projects, err := st.ChatProjects()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range projects {
		if p.Local == "Game" {
			if err := st.SetProjectChatRoute("Game", core.ProjectChatRoute{Session: c.chat, Key: p.Key, Verifier: "fixture"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := invoke(`{"action":"send","project":"Other"}`); err == nil {
		t.Fatal("caller-selected project")
	}
	go control.ServeDuringStartup(ln, nil, func(q control.Request) (control.Response, bool) {
		if q.Cmd != "coordinator-chat" || q.Project != "Game" || q.ConversationID != "active" {
			return control.Response{Error: "wrong route"}, true
		}
		if strings.Contains(string(q.Payload), `"mention"`) {
			var msg core.CoordinationRequest
			if json.Unmarshal(q.Payload, &msg) != nil || msg.Action != "send_directed" || msg.Mention != "c:other" {
				return control.Response{Error: "lost address"}, true
			}
			return control.Response{OK: true, Overview: json.RawMessage(`{"recorded":true}`)}, true
		}
		if strings.Contains(string(q.Payload), `"seq":12`) {
			return control.Response{OK: true, Overview: json.RawMessage(`{"images":[{"mimeType":"image/png","data":"YWJj"}]}`)}, true
		}
		if strings.Contains(string(q.Payload), `"room"`) {
			var msg core.CoordinationRequest
			if json.Unmarshal(q.Payload, &msg) != nil || msg.Room != "workers" || msg.Action != "workers_inbox" {
				return control.Response{Error: "lost workers room action"}, true
			}
			return control.Response{OK: true, Overview: json.RawMessage(`{"messages":[]}`)}, true
		}
		return control.Response{OK: true, Overview: json.RawMessage(`{"unread":1,"latest":12}`)}, true
	})
	if _, err := invoke(`{"action":"send","text":"check","mention":"c:other","op_id":"test"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(`{"action":"inbox","room":"workers"}`); err != nil {
		t.Fatal(err)
	}
	out, err := invoke(`{"action":"status"}`)
	if err != nil || !strings.Contains(string(out.(json.RawMessage)), "latest") {
		t.Fatal(err)
	}
	pic, err := invoke(`{"action":"images","seq":12}`)
	if err != nil {
		t.Fatal(err)
	}
	parts := pic.(imagesResult).reply()["content"].([]map[string]any)
	raw, _ := json.Marshal(parts[1])
	if len(parts) != 2 || parts[1]["type"] != "image" || !strings.Contains(string(raw), `"data":"YWJj"`) {
		t.Fatal("missing image content")
	}
	v, err := c.wait(ctx, 0, 3*time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	reply := v.(map[string]any)
	if reply["coordinator_chat"] != true || reply["chat_unread"] != 1 || reply["chat_seq"] != int64(12) || reply["cursor"] != int64(0) {
		t.Fatal(reply)
	}
	version := ""
	for i := 0; i < 2; i++ {
		out, err := c.tasks(ctx, "", 0, version)
		if err != nil {
			t.Fatal(err)
		}
		res := out.(map[string]any)
		if res["chat_unread"] != 1 || res["chat_seq"] != int64(12) || (i == 1 && res["unchanged"] != true) {
			t.Fatal(res)
		}
		version = res["version"].(string)
	}
	task, _, err := st.StartTask(core.StartTaskRequest{Project: "Game", OpID: "status", Provider: "claude", Text: "test"})
	if err != nil {
		t.Fatal(err)
	}
	finishRun(t, st, task, core.DispositionAsk, "question")
	both, err := c.wait(ctx, 0, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	batch := both.(map[string]any)
	if batch["chat_unread"] != 1 || len(batch["events"].([]core.TaskEvent)) == 0 || batch["cursor"] == int64(12) {
		t.Fatal(batch)
	}
	if _, _, err := st.ClaimCoordinator("Game", "new", platform.Observation{}); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(`{"action":"history"}`); err == nil {
		t.Fatal("retired chat retained access")
	}
}

func TestTeamChatEventWait(t *testing.T) {
	root, err := os.MkdirTemp("", "cw")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ln, err := control.Listen(root)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// The first hint is stale. Only the second read has an eligible message.
	steps := make(chan [3]string, 5)
	steps <- [3]string{"status", "events-v1", `{"eventCursor":"initial"}`}
	steps <- [3]string{"watch", "initial", `{"changed":true}`}
	steps <- [3]string{"status", "events-v1", `{"eventCursor":"next","through":5,"latest":5}`}
	steps <- [3]string{"watch", "next", `{"changed":true}`}
	steps <- [3]string{"status", "events-v1", `{"unread":1,"latest":12}`}
	close(steps)
	go control.ServeDuringStartup(ln, nil, func(q control.Request) (control.Response, bool) {
		step, ok := <-steps
		var msg core.CoordinationRequest
		if !ok || q.Cmd != "coordinator-chat" || json.Unmarshal(q.Payload, &msg) != nil || msg.Action != step[0] || msg.Op != step[1] {
			return control.Response{Error: "unexpected chat request"}, true
		}
		return control.Response{OK: true, Overview: json.RawMessage(step[2])}, true
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	ready := make(chan struct{})
	chat := conversationSignal(ctx, root, "Game", "active", ready)
	select {
	case <-ready:
		if state := <-chat; !state.pending() || state.Latest != 12 || len(steps) != 0 {
			t.Fatal("event was not revalidated", state)
		}
	case <-ctx.Done():
		t.Fatal("no immediate wake")
	}
}
