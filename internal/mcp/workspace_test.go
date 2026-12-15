package mcp

import (
	"context"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

func TestWorkspaceCoordinatorRoute(t *testing.T) {
	st := newCoordinatorStore(t)
	if err := st.SetComputerName("Project Mac"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNetwork("broker", "dev-a", []core.NetPeer{{ID: "dev-b", Name: "PC-1", Age: 1, Ready: &core.NetReady{Accept: true}}}); err != nil {
		t.Fatal(err)
	}
	c := coordinator{store: st, project: "Game"}
	self, err := st.ComputerID()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range [][2]string{{self, "dev-b"}, {"Project Mac", "pc-1"}} {
		w, h, err := c.workspaceRoute(context.Background(), a[0], a[1])
		if err != nil || w != self || h != "dev-b" {
			t.Fatal(w, h, err)
		}
	}
	for _, a := range [][2]string{{"PC-1", "pc-1"}, {"Project Mac", "missing"}, {"PC-1", "Project Mac"}} {
		if _, _, err := c.workspaceRoute(context.Background(), a[0], a[1]); err == nil {
			t.Fatal("unsupported route", a)
		}
	}
	if _, err := resolveComputer([]core.ComputerSummary{{Computer: "one", Name: "PC"}, {Computer: "two", Name: "pc"}}, "Pc"); err == nil {
		t.Fatal("ambiguous name")
	}
}
