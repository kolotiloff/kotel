package broker

import (
	"testing"
	"time"
)

func TestWorkspaceHintsBoundToNetwork(t *testing.T) {
	n := Network{BrokerID: "broker", Self: "self"}
	p := Peer{ID: "work", Version: "1.0.43-preview.307", Computer: "pc", Ready: &PresenceReady{Accept: true}, Agents: []PresenceAgent{{Agent: "codex", Authenticated: true}, {Agent: "cursor"}, {Agent: "claude", Authenticated: true}}}
	s := Service{member: &Connection{BrokerID: n.BrokerID, DeviceID: n.Self}, workspaceSkip: time.Now().Add(time.Minute)}
	h := workspaceHint{WorkspaceSupport{p.Version, []string{"codex", "cursor"}}, n, p.Computer, time.Now().Add(time.Minute)}
	s.workspaceHints = map[string]workspaceHint{p.ID: h}
	got := p
	s.applyWorkspaceHint(&got)
	if !got.Ready.WorkspaceTools || !got.Agents[0].SplitWorkspace || got.Agents[1].SplitWorkspace || got.Agents[2].SplitWorkspace || p.Agents[0].SplitWorkspace || p.Ready.WorkspaceTools {
		t.Fatal("wrong grants or mutated original")
	}
	for _, mutate := range []func(*workspaceHint){func(h *workspaceHint) { h.expires = time.Now() }, func(h *workspaceHint) { h.network.Self = "other" }, func(h *workspaceHint) { h.computer = "another" }, func(h *workspaceHint) { h.Version = "old" }} {
		bad := h
		mutate(&bad)
		s.workspaceHints[p.ID] = bad
		got = p
		s.applyWorkspaceHint(&got)
		if got.Ready.WorkspaceTools {
			t.Fatal("stale grant accepted")
		}
	}
}
