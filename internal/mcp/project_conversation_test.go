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
		if strings.Contains(string(q.Payload), `"seq":12`) {
			return control.Response{OK: true, Overview: json.RawMessage(`{"images":[{"mimeType":"image/png","data":"YWJj"}]}`)}, true
		}
		return control.Response{OK: true, Overview: json.RawMessage(`{"unread":1,"latest":12}`)}, true
	})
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
	if reply["coordinator_chat"] != true || reply["cursor"] != int64(0) {
		t.Fatal(reply)
	}
	if _, _, err := st.ClaimCoordinator("Game", "new", platform.Observation{}); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(`{"action":"history"}`); err == nil {
		t.Fatal("retired chat retained access")
	}
}
