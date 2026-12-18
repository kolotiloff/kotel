package broker

import (
	"reflect"
	"sync/atomic"
	"testing"
)

func TestSand3DReadinessDowngrade(t *testing.T) {
	host := newService(t, t.TempDir())
	if err := host.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	code, e := host.Invite(host.Status().Host.Addresses[0])
	if e != nil {
		t.Fatal(e)
	}
	member := newService(t, t.TempDir())
	if e = member.Connect(ctx(t), code.Code, "Worker"); e != nil {
		t.Fatal(e)
	}
	original := Presence{Version: "1.0.43", Ready: &PresenceReady{Accept: true, Projects: []string{"Game"}, SharedReports: true, WorkspaceTools: true, Sand3D: true}, LocalAgents: []PresenceLocalAgent{{ID: "la-one", Name: "CAD", Harness: "kotel", Model: "dust-research-v1-9b"}, {ID: "la-two", Name: "Other", Harness: "pi"}}}
	member.SetPresence(func() (Presence, error) { return original, nil })
	var calls atomic.Int32
	t.Cleanup(func() { olderHost = nil })
	olderHost = func(p Presence) bool { calls.Add(1); return p.Ready != nil && p.Ready.Sand3D }
	for _, want := range []int32{2, 1} {
		calls.Store(0)
		member.ReportPresence(ctx(t))
		peers := host.Status().Peers
		if len(peers) != 1 || calls.Load() != want || !member.Status().Member.Reachable {
			t.Fatalf("unexpected report count %d", calls.Load())
		}
		r := peers[0].Ready
		if r == nil || r.Sand3D || !r.SharedReports || !r.WorkspaceTools || !original.Ready.Sand3D || !reflect.DeepEqual(peers[0].LocalAgents, original.LocalAgents) {
			t.Fatal("unrelated inventory or readiness changed")
		}
	}
}
