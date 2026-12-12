package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestComponentDownloadCancelAndLateClicks(t *testing.T) {
	s := &Supervisor{root: t.TempDir()}
	m := &s.localRT
	for _, id := range []string{"opencode", "llama.cpp"} {
		ctx, err := m.startDownloadLocked(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		m.reportDownload(id, 25, 100, "downloading")
		var snapshot any = s.harnesses(nil)
		if id == "llama.cpp" {
			snapshot = s.DiscoverLocalEngines()
		}
		raw, err := json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		token := m.downloads[id].DownloadID
		for _, field := range []string{`"download_id":"` + token + `"`, `"downloaded_bytes":25`, `"total_bytes":100`, `"download_phase":"downloading"`} {
			if !strings.Contains(string(raw), field) {
				t.Fatalf("missing %s in %s", field, raw)
			}
		}
		if m.cancelDownload(id, "") || m.cancelDownload(id, "stale") {
			t.Fatal("stale cancellation")
		}
		payload, _ := json.Marshal(map[string]string{"id": id, "download_id": token})
		if ok, err := s.ComponentAction(context.Background(), "component-cancel", payload); err != nil || ok != true || ctx.Err() == nil {
			t.Fatal(ok, err)
		}
		m.reportDownload(id, 100, 100, "publishing")
		if err := m.finishDownloadLocked(id, ctx.Err()); !errors.Is(err, errDownloadCancelled) {
			t.Fatal(err)
		}
		next, err := m.startDownloadLocked(context.Background(), id)
		if err != nil || m.cancelDownload(id, token) {
			t.Fatal("old cancellation affected new transfer")
		}
		m.reportDownload(id, 100, 100, "publishing")
		if m.cancelDownload(id, m.downloads[id].DownloadID) || next.Err() != nil {
			t.Fatal("cancelled after publication started")
		}
		if err := m.finishDownloadLocked(id, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHarnessDownloadCountsAndChecksArchive(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	http.DefaultTransport = harnessRegistry("1.0.2")
	ctx := context.Background()
	rel, err := getHarnessRelease(ctx, "opencode-ai", "latest")
	if err != nil {
		t.Fatal(err)
	}
	var seen []int64
	report := func(n, total int64, phase string) {
		if total != 5 || phase != "downloading" {
			t.Fatal(total, phase)
		}
		seen = append(seen, n)
	}
	if _, err := downloadHarness(ctx, t.TempDir(), rel, report); err != nil {
		t.Fatal(err)
	}
	if len(seen) < 2 || seen[0] != 0 || seen[len(seen)-1] != 5 {
		t.Fatal(seen)
	}
	rel.Dist.Integrity = "sha512-incorrect"
	if _, err := downloadHarness(ctx, t.TempDir(), rel, report); err == nil {
		t.Fatal("accepted corrupt archive")
	}
}
