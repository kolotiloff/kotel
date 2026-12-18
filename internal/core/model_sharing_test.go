package core

import (
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestTeamModelSharing(t *testing.T) {
	s := newTaskFixture(t).st
	self := "ta-" + strings.Repeat("a", 32)
	other := "ta-" + strings.Repeat("b", 32)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SetNetwork("net", "mac", nil))
	ch := broker.TeamChannel{Network: broker.Network{BrokerID: "net", Self: "mac"}, Self: self}
	must(s.SaveTeamCatalog(ch, nil))
	const local, api = localagent.EndpointModeManaged, localagent.EndpointModeRemote
	p := s.ModelSharing(self)
	if p.Scope(local, "local") != "my_network" || p.Scope(api, "team") != "local" || p.Local || p.API {
		t.Fatal("private defaults", p)
	}
	if s.SetModelSharing(other, api, true) == nil || s.SetModelSharing(self, "proxy", true) == nil {
		t.Fatal("invalid scope accepted")
	}
	must(s.SetModelSharing(self, local, true))
	p = s.ModelSharing(self)
	if p.Scope(local, "my_network") != "all" || p.Scope(api, "all") != "my_network" {
		t.Fatal("local grant leaked", p)
	}
	must(s.SetModelSharing(self, api, true))
	must(s.SetModelSharing(self, local, false))
	p = s.ModelSharing(self)
	if p.Scope(local, "all") != "my_network" || p.Scope(api, "team") != "team" || p.Scope(api, "local") != "local" || p.Scope(localagent.EndpointModeNetworkProxy, "all") != "local" {
		t.Fatal("API scope leaked", p)
	}
	ch.Self = other
	must(s.SaveTeamCatalog(ch, nil))
	if s.ModelSharing(other).API || s.SetModelSharing(self, api, true) == nil {
		t.Fatal("stale team grant")
	}
	must(s.SetNetwork("other", "mac", nil))
	if s.ModelSharing(self).API {
		t.Fatal("grant survived a change of personal network")
	}
}
