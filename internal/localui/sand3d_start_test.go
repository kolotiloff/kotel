package localui

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSand3DComposerStart(t *testing.T) {
	for _, tc := range []struct{ agent, extra, cmd string }{
		{"local", `,"sand3d":true`, "task-owner-start-sand3d"},
		{"local", `,"sand3d":true,"computer":"dev-1","attachments":[{"path":"dust-1.jpg","data":"YWJj"}]`, "task-owner-start-sand3d"},
		{"local", `,"sand3d":true,"agent_computer":"dev-1"`, ""},
		{"codex", `,"sand3d":true`, ""},
		{"local", `,"attachments":[{"path":"dust-1.jpg","data":"YWJj"}]`, "task-owner-start-with-attachments"},
		{"local", "", "task-owner-start"},
	} {
		d := json.NewDecoder(strings.NewReader(`{"project":"Game","agent":"` + tc.agent + `","model":"la-one","op_id":"trial","text":"create"` + tc.extra + `}`))
		d.DisallowUnknownFields()
		r, ok := decodeTaskMutation("/api/task-start", d)
		if ok != (tc.cmd != "") || r.Cmd != tc.cmd {
			t.Fatalf("agent %s fields %s produced %q", tc.agent, tc.extra, r.Cmd)
		}
	}
}
