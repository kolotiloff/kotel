package supervisor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/updatefeed"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise real broker framing, multiple windows, durable request delivery
// and the idle handoff. No program is executed or installed.
func TestSignedUpdateOverLocalBroker(t *testing.T) {
	for _, mode := range []string{"direct", "mac-window", "mac-coordinator", "mac-github", "mac-self", "mac-bad-signature"} {
		t.Run(mode, func(t *testing.T) { checkSignedUpdate(t, mode) })
	}
}

func checkSignedUpdate(t *testing.T, mode string) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_DATA_HOME", "LocalAppData"} {
		t.Setenv(name, home)
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	version, build, trust, system := buildinfo.Version, buildinfo.Build, buildinfo.UpdatePublicKey, updateOS
	t.Cleanup(func() {
		buildinfo.Version, buildinfo.Build, buildinfo.UpdatePublicKey, updateOS = version, build, trust, system
	})
	buildinfo.Version, buildinfo.Build, buildinfo.UpdatePublicKey, updateOS = "0.0.0-preview.474", "474", base64.StdEncoding.EncodeToString(pub), "linux"
	github := mode == "mac-self" || mode == "mac-github" || mode == "mac-bad-signature"
	// Only the original multi-window case needs a full transfer window.
	size := 2*updatefeed.ChunkSize + 9
	if mode == "direct" {
		size = updatefeed.WindowParts*updatefeed.ChunkSize + 9
	}
	if github {
		size = 1024
	}
	data := bytes.Repeat([]byte{42}, size)
	hash := sha256.Sum256(data)
	sign := func(b []byte) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(key, b)) }
	m := updatefeed.Manifest{Schema: 1, ClientAPI: 1, Build: 475, Version: "0.0.0-preview.475", OS: runtime.GOOS, Arch: runtime.GOARCH, Revision: strings.Repeat("1", 40), Length: int64(len(data)), SHA256: hex.EncodeToString(hash[:]), Signature: sign(data)}
	raw, _ := json.Marshal(m)
	target := runtime.GOOS + "-" + runtime.GOARCH
	manifest := "update-" + target + ".json"
	files := map[string][]byte{manifest: raw, manifest + ".sig": []byte(sign(raw)), m.SHA256 + ".zip": data}
	var downloads *atomic.Int32
	if github {
		if mode == "mac-bad-signature" {
			files[manifest+".sig"] = []byte(sign(data))
		}
		downloads = serveTestRelease(t, m, files)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	host, _ := netComputer(t, ctx, "sender")
	remote, _ := netComputer(t, ctx, "receiver")
	if err := host.server.Enable(broker.ScopeLocal, freeLocalPort(t)); err != nil {
		t.Fatal(err)
	}
	invite, err := host.server.Invite(host.server.Status().Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = remote.server.Connect(ctx, invite.Code, "Receiver"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		host.server.ReportPresence(ctx)
		remote.server.ReportPresence(ctx)
	}
	n, ok := remote.server.Network()
	if !ok {
		t.Fatal("no network")
	}
	host.networkRound(ctx)
	remote.networkRound(ctx)
	ch, err := updatefeed.LocalChannel()
	if err != nil || !strings.HasPrefix(ch.Directory, home) {
		t.Fatal("expected an isolated channel")
	}
	dir := t.TempDir()
	if github {
		checkMacGitHubRequest(t, ctx, host, remote, n.Self, ch, m, downloads, mode)
		return
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ch.CacheTarget(ctx, target, dir); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "fixture")
	if err := os.WriteFile(program, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteProgramPath(remote.root, program); err != nil {
		t.Fatal(err)
	}
	if mode != "direct" {
		updateOS = "darwin"
	}
	starts := 0
	remote.startUpdate = func(path string, r RemoteUpdate) error {
		starts++
		pin, err := PackageJob(remote.root, r)
		if err != nil || pin.Digest != m.SHA256 || path != program {
			t.Fatal("package substitution", err)
		}
		r.State = core.UpdateDone
		return FinishRemoteUpdate(remote.root, r)
	}
	var id string
	if mode == "mac-window" {
		request, _ := json.Marshal(map[string]string{"device": n.Self, "source": "receipt"})
		result, err := host.Server(ctx, "send-update", request)
		receipt, ok := result.(core.NetUpdate)
		if err != nil || !ok || receipt.State != core.UpdateWaiting || receipt.Computer != n.Self || !core.IsPackageUpdate(receipt.ID) {
			t.Fatalf("missing receipt: %+v %v", result, err)
		}
		id = receipt.ID
		if _, err := host.Server(ctx, "send-update", request); err == nil {
			t.Fatal("second click started another transfer")
		}
	} else {
		project := ""
		if mode == "mac-coordinator" {
			project = "Game"
		}
		id, err = host.store.RequestPackageUpdate(n.Self, project)
		if err != nil {
			t.Fatal(err)
		}
	}
	// One upload per network turn, including sends during a fetch and
	// sends made while collecting replies. The receiver still gets all parts.
	local, _ := host.server.Network()
	previous := 0
	checked := false
	for i := 0; i < updatefeed.WindowParts+10; i++ {
		for _, s := range []*Supervisor{host, remote} {
			s.networkRound(ctx)
			if problem := s.networkProblem(); problem != "" {
				t.Fatal(problem)
			}
		}
		pending, err := host.store.NetPending(local.BrokerID, updatefeed.WindowParts+1)
		if err != nil {
			t.Fatal(err)
		}
		if previous > 1 {
			checked = true
			if previous-len(pending) > 1 {
				t.Fatalf("sent multiple package parts without yielding: %d -> %d", previous, len(pending))
			}
		}
		previous = len(pending)
		updates, err := host.store.NetUpdates()
		if err != nil {
			t.Fatal(err)
		}
		if mode != "direct" && len(updates) == 1 && updates[0].State == core.UpdateUpdating {
			raw, err := os.ReadFile(filepath.Join(ch.Directory, "paired-install.json"))
			var signal struct {
				ID, Digest string
				Until      int64
			}
			job, ok := readUpdateFile(filepath.Join(remote.root, remoteUpdateMarker))
			if err != nil || json.Unmarshal(raw, &signal) != nil || signal.ID != id || signal.Digest != m.SHA256 ||
				signal.Until <= time.Now().Unix() || !ok || job.ID != id || job.Digest != m.SHA256 ||
				updates[0].ID != id || !checked || starts != 0 {
				t.Fatalf("incorrect macOS handoff: signal=%+v job=%+v status=%+v starts=%d err=%v", signal, job, updates, starts, err)
			}
			return
		}
		if len(updates) == 1 && updates[0].State == core.UpdateDone && updates[0].ID == id && updates[0].Version == m.Version && starts == 1 {
			if !checked {
				t.Fatal("did not observe a transfer window")
			}
			return
		}
	}
	updates, _ := host.store.NetUpdates()
	t.Fatalf("unexpected installation attempts %d, status %+v", starts, updates)
}

// Redirect the updater's HTTPS transport to an isolated signed release. Keep
// the production API, asset URL, manifest and archive checks in the path.
func serveTestRelease(t *testing.T, m updatefeed.Manifest, files map[string][]byte) *atomic.Int32 {
	t.Helper()
	const base = "https://github.com/kolotiloff/kotel/releases/"
	tag := "v" + m.Version
	assets := []map[string]any{}
	for name, data := range files {
		assets = append(assets, map[string]any{"id": len(assets) + 1, "name": name, "size": len(data), "state": "uploaded", "browser_download_url": base + "download/" + tag + "/" + name})
	}
	listing, _ := json.Marshal([]map[string]any{{"tag_name": tag, "html_url": base + "tag/" + tag, "assets": assets}})
	var downloads atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "api.github.com" {
			w.Write(listing)
			return
		}
		name := filepath.Base(r.URL.Path)
		if strings.HasSuffix(name, ".zip") {
			downloads.Add(1)
		}
		w.Write(files[name])
	}))
	original := http.DefaultTransport
	transport := server.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.ServerName = server.Certificate().DNSNames[0]
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if strings.HasSuffix(addr, ":443") {
			addr = server.Listener.Addr().String()
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = original; transport.CloseIdleConnections(); server.Close() })
	return &downloads
}

func checkMacGitHubRequest(t *testing.T, ctx context.Context, host, remote *Supervisor, peer string, ch updatefeed.Channel, m updatefeed.Manifest, downloads *atomic.Int32, mode string) {
	t.Helper()
	updateOS = "darwin"
	if _, err := ch.Load(); !os.IsNotExist(err) {
		t.Fatal("expected an empty channel", err)
	}
	remote.networkWake = make(chan struct{}, 1)
	task, _, err := remote.store.StartTask(core.StartTaskRequest{Project: "Game", OpID: "before-update", Provider: "codex", Text: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if mode == "mac-self" {
		if _, err = remote.store.RequestNetUpdate("", "Game"); err != nil {
			t.Fatal(err)
		}
	} else {
		request, _ := json.Marshal(map[string]string{"device": peer})
		if _, err = host.Server(ctx, "update", request); err != nil {
			t.Fatal(err)
		}
	}
	round := func() core.NetUpdate {
		t.Helper()
		host.networkRound(ctx)
		remote.networkRound(ctx)
		host.networkRound(ctx)
		if mode == "mac-self" {
			u, ok, err := remote.store.LocalUpdate()
			if err != nil || !ok {
				t.Fatalf("local status %+v %v", u, err)
			}
			return u
		}
		updates, err := host.store.NetUpdates()
		if err != nil || len(updates) != 1 || host.networkProblem()+remote.networkProblem() != "" {
			t.Fatalf("status %+v %v %s %s", updates, err, host.networkProblem(), remote.networkProblem())
		}
		return updates[0]
	}
	u := round()
	if u.State != core.UpdateQueued || core.IsPackageUpdate(u.ID) || remote.macDownload != nil {
		t.Fatalf("expected queued direct update %+v", u)
	}
	if _, err := remote.store.CancelTask(task); err != nil {
		t.Fatal(err)
	}
	if status := round(); status.State != core.UpdateUpdating {
		t.Fatalf("starting %+v", status)
	}
	select {
	case <-remote.networkWake:
	case <-time.After(15 * time.Second):
		t.Fatal("no wake after GitHub download")
	}
	status := round()
	signalPath := filepath.Join(ch.Directory, "paired-install.json")
	raw, err := os.ReadFile(signalPath)
	if mode == "mac-bad-signature" {
		if status.State != core.UpdateFailed || !os.IsNotExist(err) || downloads.Load() != 0 || remote.updateBusy() {
			t.Fatalf("bad signature accepted: %+v %v", status, err)
		}
		return
	}
	var signal struct{ ID, Digest string }
	job, ok := readUpdateFile(filepath.Join(remote.root, remoteUpdateMarker))
	if status.State != core.UpdateUpdating || err != nil || json.Unmarshal(raw, &signal) != nil || signal.ID != u.ID || signal.Digest != m.SHA256 ||
		!ok || job.ID != u.ID || job.Digest != m.SHA256 || job.Build != m.Build || job.Revision != m.Revision || job.Version != m.Version || downloads.Load() != 1 {
		t.Fatalf("handoff %+v %+v %+v downloads=%d err=%v", status, signal, job, downloads.Load(), err)
	}
	if RelaunchedPackage(remote.root) {
		t.Fatal("old build reported installation")
	}
	// Simulate the relaunched app reporting the installed package.
	job.State = core.UpdateDone
	if err := FinishRemoteUpdate(remote.root, job); err != nil {
		t.Fatal(err)
	}
	if result := round(); result.State != core.UpdateDone || result.Version != m.Version || result.ID != u.ID || downloads.Load() != 1 {
		t.Fatalf("final %+v", result)
	}
}
