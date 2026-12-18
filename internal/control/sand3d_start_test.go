package control

import (
	"github.com/kolotiloff/agent-messenger/internal/core"
	"testing"
)

type sand3DStartCapture struct {
	Handler
	starts []core.StartTaskRequest
}

func (c *sand3DStartCapture) OwnerStartWithAgentHost(r core.StartTaskRequest) (string, error) {
	c.starts = append(c.starts, r)
	return "ok", nil
}
func TestSand3DControlStart(t *testing.T) {
	h := &sand3DStartCapture{}
	r := Request{Cmd: "task-owner-start-sand3d", Project: "Game", Computer: "dev-1", Provider: "local", Model: "la-test", Text: "create", Access: "standard", Confirmation: "fixture", Attachments: []core.TaskAttachment{{Path: "dust-1.jpg", Data: []byte("abc")}}}
	if !dispatch(h, r).OK || len(h.starts) != 1 {
		t.Fatal("could not dispatch")
	}
	x := h.starts[0]
	if !x.RequireSand3D || !x.ByOwner || x.Computer != r.Computer || x.Model != r.Model || x.OpID != r.Confirmation || x.Access != r.Access || len(x.Attachments) != 1 || string(x.Attachments[0].Data) != "abc" {
		t.Fatal("protected start lost fields")
	}
	r.AgentComputer = "dev-2"
	if dispatch(h, r).OK {
		t.Fatal("split cloud route accepted")
	}
	r.AgentComputer = ""
	r.Provider = "codex"
	if dispatch(h, r).OK || len(h.starts) != 1 {
		t.Fatal("wrong provider accepted")
	}
}
