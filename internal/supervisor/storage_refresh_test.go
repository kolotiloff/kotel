package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
)

func startStorageTestLoops(ctx context.Context, s *Supervisor) func() {
	if s.storageWake == nil {
		s.storageWake = make(chan struct{}, 1)
	}
	ctx, cancel := context.WithCancel(ctx)
	var loops sync.WaitGroup
	loops.Add(2)
	go func() { defer loops.Done(); s.storageLoop(ctx) }()
	go func() { defer loops.Done(); s.runNetwork(ctx, 30*time.Second) }()
	return func() { cancel(); loops.Wait() }
}

// All measurements and status transitions below must happen through the same
// actions available to the Storage pane. Only the normal network and storage
// loops service the request; polling a snapshot must never trigger a scan.
type storageTestWindow struct {
	*testing.T
	supervisor *Supervisor
	payload    json.RawMessage
}

func (w storageTestWindow) action(action string) (broker.StorageView, error) {
	out, err := w.supervisor.Server(w.supervisor.ctx, action, w.payload)
	if err != nil {
		return broker.StorageView{}, err
	}
	return out.(broker.StorageView), nil
}

func (w storageTestWindow) refresh() broker.StorageView {
	w.Helper()
	v, err := w.action("storage-refresh")
	if err != nil {
		w.Fatal(err)
	}
	for _, d := range v.Devices {
		if d.Refresh == nil || d.Refresh.ID == "" {
			w.Fatalf("%s has no refresh request: %+v", d.Name, d)
		}
	}
	return v
}

func (w storageTestWindow) await(request broker.StorageView, statuses ...string) map[string]broker.StorageDevice {
	w.Helper()
	if len(request.Devices) != len(statuses) {
		w.Fatalf("expected %d devices, got %+v", len(statuses), request.Devices)
	}
	// The requested statuses are keyed by identity, independent of display order:
	// gateway first, member second for a pair.
	want := map[string]string{request.Host: statuses[0]}
	for _, d := range request.Devices {
		if d.ID != request.Host {
			want[d.ID] = statuses[1]
		}
	}
	if len(want) != len(statuses) {
		w.Fatalf("invalid host or device identities: %+v", request)
	}
	var last map[string]broker.StorageDevice
	var lastErr error
	start := time.Now()
	for time.Since(start) < 8*time.Second {
		v, err := w.action("storage-status")
		lastErr = err
		if err == nil {
			last = make(map[string]broker.StorageDevice, len(v.Devices))
			for _, d := range v.Devices {
				last[d.ID] = d
			}
			ok := len(last) == len(want)
			for _, requested := range request.Devices {
				d := last[requested.ID]
				ok = ok && d.Refresh != nil && d.Refresh.ID == requested.Refresh.ID && d.Refresh.Status == want[d.ID] && d.Report != nil
			}
			if ok {
				w.Logf("%v reached in %v", statuses, time.Since(start).Round(time.Millisecond))
				return last
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	for id, d := range last {
		w.Logf("%s refresh=%+v report=%+v", id, d.Refresh, d.Report)
	}
	w.Fatalf("waiting for %v timed out (last status error %v)", statuses, lastErr)
	return nil
}

func TestPairedStorageRefresh(t *testing.T) {
	isolateUser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	gateway, member := pairedModelComputers(t, ctx)
	host, _ := gateway.server.Network()
	peer, _ := member.server.Network()
	payload, err := json.Marshal(broker.NetworkManageRequest{Storage: &broker.StorageRequest{Network: host.BrokerID}})
	if err != nil {
		t.Fatal(err)
	}
	local := storageTestWindow{t, gateway, payload}
	remote := storageTestWindow{t, member, payload}
	stopGateway := startStorageTestLoops(ctx, gateway)
	stopMember := startStorageTestLoops(ctx, member)
	defer func() { stopGateway(); stopMember() }()

	// The cache is warm on both devices. A click at the member must remeasure
	// both devices immediately, including the gateway's own disk.
	for _, window := range []storageTestWindow{local, remote} {
		if _, err := window.action("storage-list"); err != nil {
			t.Fatal(err)
		}
	}
	baseline := local.await(local.refresh(), "fresh", "fresh")
	sizes := map[string]int64{host.Self: 101001, peer.Self: 207003}
	for _, s := range []*Supervisor{gateway, member} {
		n, _ := s.server.Network()
		shelf := mkdir(t, filepath.Join(s.root, "updates"))
		if err := os.WriteFile(filepath.Join(shelf, "storage-probe.bin"), make([]byte, sizes[n.Self]), 0600); err != nil {
			t.Fatal(err)
		}
	}
	observed, err := remote.action("storage-status")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range observed.Devices {
		prev := baseline[d.ID]
		if d.Report == nil || !d.Report.Measured.Equal(prev.Report.Measured) || d.Report.Packages != prev.Report.Packages {
			t.Fatalf("status read changed the last measurement for %s", d.ID)
		}
	}
	clicked := time.Now()
	measured := remote.await(remote.refresh(), "fresh", "fresh")
	t.Logf("member refresh click to both fresh measurements: %v", time.Since(clicked).Round(time.Millisecond))
	for id, d := range measured {
		prev := baseline[id]
		if d.Refresh.ID == prev.Refresh.ID || !d.Report.Measured.After(prev.Report.Measured) || d.Report.Packages-prev.Report.Packages < sizes[id] {
			t.Fatalf("warm cache was not bypassed for %s: before %+v, after %+v", id, prev.Report, d.Report)
		}
	}

	// A member which has just suspended may still count as online. Its last
	// good value remains visible until its durable request is consumed.
	stopMember()
	missed := local.refresh()
	var pending broker.StorageDevice
	for _, d := range missed.Devices {
		if d.ID == peer.Self {
			pending = d
		}
	}
	if pending.Refresh == nil || (pending.Refresh.Status != "pending" && pending.Refresh.Status != "offline") ||
		pending.Report == nil || !pending.Report.Measured.Equal(measured[peer.Self].Report.Measured) {
		t.Fatalf("detached device lost its pending request or last report: %+v", pending)
	}
	stopGateway()
	gateway.server.Close()
	if _, err := remote.action("storage-status"); err == nil {
		t.Fatal("paired computer still reached the closed gateway")
	}
	gateway.server.Start()
	if restored, ok := gateway.server.Network(); !ok || restored != host {
		t.Fatalf("gateway identity changed at restart: %+v", restored)
	}
	stopGateway = startStorageTestLoops(ctx, gateway)
	stopMember = startStorageTestLoops(ctx, member)
	recovered := remote.await(missed, "fresh", "fresh")
	if !recovered[peer.Self].Report.Measured.After(pending.Report.Measured) {
		t.Fatal("reconnected member acknowledged an old report")
	}

	// An invalid update shelf makes measurement fail deterministically on
	// every supported OS. The other device must still finish.
	invalid := filepath.Join(member.root, "updates", "current.json")
	if err := os.Mkdir(invalid, 0700); err != nil {
		t.Fatal(err)
	}
	failed := local.await(local.refresh(), "fresh", "error")[peer.Self]
	if failed.Refresh.Detail == "" || !failed.Report.Measured.Equal(recovered[peer.Self].Report.Measured) {
		t.Fatalf("failed measurement needs a reason and last successful report: %+v %+v", failed.Refresh, failed.Report)
	}
	if err := os.Remove(invalid); err != nil {
		t.Fatal(err)
	}
	repaired := remote.await(remote.refresh(), "fresh", "fresh")[peer.Self]
	if repaired.Refresh.ID == failed.Refresh.ID || !repaired.Report.Measured.After(failed.Report.Measured) {
		t.Fatal("repaired member did not publish a new measurement")
	}
}

func TestStandaloneStorageRefresh(t *testing.T) {
	isolateUser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, _ := netComputer(t, ctx, "standalone")
	stop := startStorageTestLoops(ctx, s)
	defer stop()
	window := storageTestWindow{t, s, json.RawMessage(`{"storage":{"network":""}}`)}
	request := window.refresh()
	measured := window.await(request, "fresh")
	if report := measured[request.Self].Report; report == nil || report.Total <= 0 {
		t.Fatal("standalone measurement missing", report)
	}
}
