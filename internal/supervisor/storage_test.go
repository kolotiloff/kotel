package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/storageusage"
)

func TestNetworkStorageCleanup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	host, target := pairedModelComputers(t, ctx)
	if err := host.store.SetComputerName("VPS"); err != nil {
		t.Fatal(err)
	}
	host.server.ReportPresence(ctx)
	hostFiles := storageFixtureShelf(t, host.root)
	files := storageFixtureShelf(t, target.root)
	v, err := target.syncStorage(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	targetID := v.Self
	v, err = host.syncStorage(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	find := func(v broker.StorageView, id string) broker.StorageDevice {
		t.Helper()
		for _, d := range v.Devices {
			if d.ID == id {
				return d
			}
		}
		t.Fatal("missing device", id)
		return broker.StorageDevice{}
	}
	d := find(v, targetID)
	if d.Report == nil || d.Report.Cache != 2<<20 || d.Report.Free <= 0 {
		t.Fatal(d)
	}
	// Export only synthetic usage data for the real window's screenshot fixture.
	clientView, e := target.syncStorage(ctx, false)
	if e != nil {
		t.Fatal(e)
	}
	if out := os.Getenv("KOTEL_STORAGE_FIXTURE"); out != "" {
		raw, e := json.Marshal(clientView)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	req := broker.NetworkManageRequest{Action: "storage-clean", Device: targetID, Storage: &broker.StorageRequest{Network: v.Network, Revision: v.Revision, Kind: "cache", Preview: d.Report.Preview}}
	if _, err = host.server.Storage(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err = host.server.Storage(ctx, req); err == nil {
		t.Fatal("duplicate cleanup queued")
	}
	v, err = target.syncStorage(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	d = find(v, targetID)
	if d.Pending != nil || d.Result != "Очистка завершена" || d.Report.Cache != 0 {
		t.Fatalf("%+v", d)
	}
	for i, f := range files {
		_, e := os.Stat(f)
		if i < 2 && e != nil || i == 2 && !os.IsNotExist(e) {
			t.Fatal(f, e)
		}
	}
	if _, err = host.server.Storage(ctx, req); err == nil {
		t.Fatal("stale preview accepted")
	}
	// Verify a paired computer can request cleanup on the gateway itself.
	gateway := find(v, v.Host)
	req.Device, req.Storage.Preview = gateway.ID, gateway.Report.Preview
	if _, err = target.server.Storage(ctx, req); err != nil {
		t.Fatal(err)
	}
	v, err = host.syncStorage(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	gateway = find(v, v.Host)
	if gateway.Pending != nil || gateway.Report.Cache != 0 || gateway.Result != "Очистка завершена" {
		t.Fatal(gateway)
	}
	for i, path := range hostFiles {
		_, err := os.Stat(path)
		if i < 2 && err != nil || i == 2 && !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	p := storageusage.Default()
	p.Keep = 55
	req = broker.NetworkManageRequest{Action: "storage-rules", Storage: &broker.StorageRequest{Network: v.Network, Revision: v.Revision, Policy: &p}}
	v, err = target.server.Storage(ctx, req)
	if err != nil || v.Rules.For(v.Host) != p {
		t.Fatal(v, err)
	}
	if _, err = host.server.Storage(ctx, req); err == nil {
		t.Fatal("stale network policy accepted")
	}
	p.Keep = 123
	req.Device = targetID
	req.Storage.Revision = v.Revision
	raw, _ := json.Marshal(req)
	out, err := host.storageAction(ctx, "storage-rules", raw)
	if err != nil {
		t.Fatal(err)
	}
	result := out.(broker.StorageView)
	if result.Rules.For(targetID).Keep != 123 || result.Rules.For(v.Host).Keep != 55 {
		t.Fatal(result.Rules)
	}
	req.Storage.Network = "other"
	if _, err = target.server.Storage(ctx, req); err == nil {
		t.Fatal("foreign network accepted")
	}
}

func storageFixtureShelf(t *testing.T, root string) []string {
	t.Helper()
	dir := filepath.Join(root, "updates")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var files []string
	for i, ch := range []string{"a", "b", "c"} {
		id := strings.Repeat(ch, 64)
		file := filepath.Join(dir, id+".zip")
		if err := os.WriteFile(file, bytes.Repeat([]byte(ch), 2<<20), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Now().Add(-time.Duration(i+2) * 24 * time.Hour)
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		if i == 0 {
			if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"sha256":"`+id+`"}`), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return files
}
