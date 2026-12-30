package broker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/storageusage"
)

func storageEntry(t *testing.T, v StorageView, id string) StorageDevice {
	t.Helper()
	for _, d := range v.Devices {
		if d.ID == id {
			return d
		}
	}
	t.Fatalf("missing storage device %s", id)
	return StorageDevice{}
}

func TestStorageRefreshWakesHostAndMembersOnce(t *testing.T) {
	host, a, b := joined(t)
	network, _ := a.Network()
	req := NetworkManageRequest{Action: "storage-refresh", Storage: &StorageRequest{Network: network.BrokerID}}
	var wg sync.WaitGroup
	const count = 6
	ids := make(chan string, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := a.Storage(context.Background(), req)
			if err != nil {
				t.Errorf("start refresh: %v", err)
				return
			}
			for _, d := range v.Devices {
				if d.Refresh == nil || d.Refresh.Status != "pending" {
					t.Errorf("unexpected refresh for %s: %+v", d.ID, d.Refresh)
					return
				}
			}
			ids <- v.Devices[0].Refresh.ID
		}()
	}
	wg.Wait()
	close(ids)
	var round string
	for id := range ids {
		if id == "" || round != "" && id != round {
			t.Fatalf("concurrent IDs %q and %q", round, id)
		}
		round = id
	}
	for _, service := range []*Service{host, b} {
		n, _ := service.Network()
		wait, cancel := context.WithTimeout(ctx(t), time.Second)
		ready, batch, err := service.WaitInboxPage(wait, n, 0)
		cancel()
		if err != nil || !ready || len(batch) != 1 || batch[0].From != network.Self || string(batch[0].Body) != `{"kind":"storage_refresh"}` {
			t.Fatalf("wake for %s: %v %+v %v", n.Self, ready, batch, err)
		}
	}
	messages, err := a.Inbox(ctx(t), network, 0)
	if err != nil || len(messages) != 0 {
		t.Fatalf("initiator inbox %+v %v", messages, err)
	}
}

func TestStorageRefreshMatchesRoundAndKeepsLastSample(t *testing.T) {
	host, one, two := joined(t)
	n, _ := host.Network()
	an, _ := one.Network()
	bn, _ := two.Network()
	now := time.Now().UTC().Truncate(time.Second)
	// Drive the storage protocol on the same database while explicitly advancing the gateway clock.
	members := []Device{{ID: n.Self}, {ID: an.Self, LastSeen: now.Add(-time.Hour).Format(time.RFC3339)}, {ID: bn.Self, LastSeen: now.Format(time.RFC3339)}}
	call := func(self, action string, q StorageRequest) StorageView {
		t.Helper()
		q.Network = n.BrokerID
		v, err := storageTransaction(host.broker.db, n.BrokerID, self, n.Self, members, NetworkManageRequest{Action: action, Storage: &q}, now)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	sample := &storageusage.Report{Total: 100, Measured: now.Add(-time.Minute)}
	call(an.Self, "storage-sync", StorageRequest{Report: sample})
	initial := call(n.Self, "storage-refresh", StorageRequest{})
	id := storageEntry(t, initial, an.Self).Refresh.ID
	check := func(id, status string, total int64) {
		t.Helper()
		d := storageEntry(t, call(n.Self, "storage-status", StorageRequest{}), id)
		if d.Refresh == nil || d.Refresh.Status != status || total >= 0 && (d.Report == nil || d.Report.Total != total) {
			t.Fatalf("device %s: %+v, report %+v, want %s/%d", id, d.Refresh, d.Report, status, total)
		}
	}
	check(an.Self, "offline", 100)
	members[1].LastSeen = now.Format(time.RFC3339)
	current := storageEntry(t, call(an.Self, "storage-sync", StorageRequest{Kind: StorageRefreshWake}), an.Self)
	if current.Refresh.ID != id || current.Refresh.Status != "pending" {
		t.Fatalf("reconnected: %+v", current.Refresh)
	}
	call(an.Self, "storage-sync", StorageRequest{Kind: StorageRefreshWake, Report: &storageusage.Report{Total: 200, Measured: now}})
	check(an.Self, "pending", 200)
	call(an.Self, "storage-sync", StorageRequest{RefreshID: "stale", Report: &storageusage.Report{Total: 300, Measured: now}})
	check(an.Self, "pending", 200)
	good := &storageusage.Report{Total: 400, Measured: now.Add(time.Second)}
	call(an.Self, "storage-sync", StorageRequest{RefreshID: id, Report: good})
	call(an.Self, "storage-sync", StorageRequest{RefreshID: id, RefreshError: "late"})
	call(an.Self, "storage-sync", StorageRequest{Report: sample})
	check(an.Self, "fresh", 400)
	// A pre-refresh client uses storage-sync with no feature marker.
	call(bn.Self, "storage-sync", StorageRequest{})
	check(bn.Self, "unsupported", -1)
	failed := storageEntry(t, call(n.Self, "storage-sync", StorageRequest{RefreshID: id, RefreshError: "disk unavailable"}), n.Self)
	if failed.Refresh.Status != "error" || failed.Refresh.Detail != "disk unavailable" {
		t.Fatalf("failure: %+v", failed.Refresh)
	}
	next := call(n.Self, "storage-refresh", StorageRequest{})
	if storageEntry(t, next, bn.Self).Refresh.ID == id {
		t.Fatal("completed round reused")
	}
	check(bn.Self, "pending", -1)
	// A responsive device which never supplied a matching result times out. Status remains a read.
	now = now.Add(storageRefreshTTL + time.Second)
	members[2].LastSeen = now.Format(time.RFC3339)
	check(bn.Self, "timeout", -1)
	lateID := storageEntry(t, next, bn.Self).Refresh.ID
	call(bn.Self, "storage-sync", StorageRequest{RefreshID: lateID, Report: good})
	check(bn.Self, "timeout", -1)
}

func TestStorageRefreshOldGateway(t *testing.T) {
	_, a, _ := joined(t)
	incoming := make(chan int, 1)
	old := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(<-incoming) }))
	t.Cleanup(old.Close)
	pin := sha256.Sum256(old.Certificate().Raw)
	a.mu.Lock()
	a.member.Address = strings.TrimPrefix(old.URL, "https://")
	a.member.Fingerprint = hex.EncodeToString(pin[:])
	a.mu.Unlock()
	n, _ := a.Network()
	for _, tc := range []struct {
		status      int
		action      string
		unsupported bool
	}{{400, "storage-refresh", true}, {404, "storage-status", true}, {503, "storage-refresh", false}, {401, "storage-refresh", false}, {400, "storage-clean", false}} {
		incoming <- tc.status
		_, err := a.Storage(ctx(t), NetworkManageRequest{Action: tc.action, Storage: &StorageRequest{Network: n.BrokerID}})
		if err == nil || errors.Is(err, ErrNoStorageRefresh) != tc.unsupported {
			t.Fatalf("%s/%d: %v", tc.action, tc.status, err)
		}
	}
}

func TestStandaloneStorageRefreshSurvivesReopening(t *testing.T) {
	root := t.TempDir()
	first := newService(t, root)
	refresh := NetworkManageRequest{Action: "storage-refresh", Storage: &StorageRequest{}}
	view, err := first.Storage(ctx(t), refresh)
	if err != nil {
		t.Fatal(err)
	}
	id := storageEntry(t, view, HostPeer).Refresh.ID
	first.Close()
	second := newService(t, root)
	for _, action := range []string{"storage-status", "storage-refresh"} {
		view, err = second.Storage(ctx(t), NetworkManageRequest{Action: action, Storage: &StorageRequest{}})
		if err != nil {
			t.Fatal(err)
		}
		d := storageEntry(t, view, HostPeer)
		if d.Refresh.ID != id || d.Refresh.Status != "pending" || d.Report != nil || d.Pending != nil {
			t.Fatalf("after %s: %+v", action, d)
		}
	}
}
