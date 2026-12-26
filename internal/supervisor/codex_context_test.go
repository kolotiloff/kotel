package supervisor

import (
	"encoding/json"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

func TestCodexContextNetwork(t *testing.T) {
	isolateUser(t)
	ctx := t.Context()
	a, _ := netComputer(t, ctx, "Host")
	b, _ := netComputer(t, ctx, "Laptop")
	c, _ := netComputer(t, ctx, "Worker")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const astra = "gpt-6.3-astra"
	const sol = "gpt-6.2-sol"
	window := func(s *Supervisor, model string, want int) {
		t.Helper()
		if got := s.server.CodexWindow(ctx, model); got != want {
			t.Fatalf("%s window %d, want %d", model, got, want)
		}
	}
	for _, model := range []string{astra, astra + "[effort=ultra]", "gpt-6.2-astra[effort=max]", "gpt-6-astra"} {
		window(a, model, 872000)
	}
	for _, model := range []string{"", sol, "unknown-astra", "gpt-6-luna"} {
		window(a, model, 0)
	}
	settings := func(s *Supervisor, revision string, changes modelcatalog.ContextChoices) map[string]any {
		t.Helper()
		payload, err := json.Marshal(broker.CodexContextRequest{Revision: revision, Choices: changes})
		check(err)
		out, err := s.Server(ctx, "codex-context", payload)
		check(err)
		return out.(map[string]any)
	}
	local := settings(a, "", nil)
	if local["network"] != false || local["choices"].(modelcatalog.ContextChoices)[astra] != -1 || local["limits"].(map[string]int)[astra] != 872000 {
		t.Fatal(local)
	}
	saved := settings(a, local["revision"].(string), modelcatalog.ContextChoices{sol: 320000})
	window(a, sol, 320000)
	check(a.server.Enable(broker.ScopeLocal, freeLocalPort(t)))
	for _, p := range []struct {
		s    *Supervisor
		name string
	}{{b, "Laptop"}, {c, "Worker"}} {
		inv, err := a.server.Invite(a.server.Status().Host.Addresses[0])
		check(err)
		check(p.s.server.Connect(ctx, inv.Code, p.name))
	}
	read := settings(b, "", nil)
	if read["network"] != true || read["revision"] == saved["revision"] {
		t.Fatal("missing network scope")
	}
	revision := read["revision"].(string)
	for _, bad := range []modelcatalog.ContextChoices{{astra: 872001}, {astra: -2}, {"unknown": 1}, {astra + "[effort=high]": 1}} {
		if _, err := b.server.CodexContext(ctx, broker.CodexContextRequest{Revision: revision, Choices: bad}); err == nil {
			t.Fatal("invalid context accepted", bad)
		}
	}
	updated := settings(b, revision, modelcatalog.ContextChoices{astra: 412000})
	if _, err := c.server.CodexContext(ctx, broker.CodexContextRequest{Revision: revision, Choices: map[string]int{astra: 0}}); err == nil {
		t.Fatal("stale settings accepted")
	}
	for _, s := range []*Supervisor{a, b, c} {
		window(s, astra+"[effort=ultra]", 412000)
		window(s, astra+"[effort=high]", 412000)
		window(s, sol, 320000)
	}
	settings(c, updated["revision"].(string), modelcatalog.ContextChoices{astra: 0, sol: -1})
	window(a, astra, 0)
	window(b, sol, 872000)
	check(a.server.Revoke(b.server.Status().Member.DeviceID))
	if _, err := b.server.CodexContext(ctx, broker.CodexContextRequest{}); err == nil {
		t.Fatal("revoked member read settings")
	}
	check(a.server.Disable())
	window(c, astra, 0)
	window(c, sol, 872000)
}
