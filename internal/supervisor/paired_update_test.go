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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Exercise real broker framing, multiple windows, durable request delivery
// and the idle handoff. No program is executed or installed.
func TestSignedUpdateOverLocalBroker(t *testing.T) {
	for _, mode := range []string{"direct", "mac-window", "mac-coordinator"} {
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
	data := bytes.Repeat([]byte{42}, updatefeed.WindowParts*updatefeed.ChunkSize+9)
	hash := sha256.Sum256(data)
	sign := func(b []byte) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(key, b)) }
	m := updatefeed.Manifest{Schema: 1, ClientAPI: 1, Build: 475, Version: "0.0.0-preview.475", OS: runtime.GOOS, Arch: runtime.GOARCH, Revision: strings.Repeat("1", 40), Length: int64(len(data)), SHA256: hex.EncodeToString(hash[:]), Signature: sign(data)}
	raw, _ := json.Marshal(m)
	dir := t.TempDir()
	target := runtime.GOOS + "-" + runtime.GOARCH
	for name, b := range map[string][]byte{"update-" + target + ".json": raw, "update-" + target + ".json.sig": []byte(sign(raw)), m.SHA256 + ".zip": data} {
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
