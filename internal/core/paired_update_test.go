package core

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/updatefeed"
)

func TestPairedUpdateTransfer(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	channel := func() updatefeed.Channel {
		return updatefeed.Channel{Directory: t.TempDir(), PublicKey: base64.StdEncoding.EncodeToString(pub)}
	}
	sender := channel()
	data := bytes.Repeat([]byte("fixture"), (updatefeed.ChunkSize*updatefeed.WindowParts)/7+9)
	sum := sha256.Sum256(data)
	sign := func(data []byte) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(key, data)) }
	m := updatefeed.Manifest{Schema: 1, Build: 475, Version: "0.0.0-preview.475", Revision: strings.Repeat("a", 40), OS: runtime.GOOS, Arch: runtime.GOARCH, ClientAPI: 1, SHA256: hex.EncodeToString(sum[:]), Length: int64(len(data)), Signature: sign(data)}
	raw, _ := json.Marshal(m)
	target := runtime.GOOS + "-" + runtime.GOARCH
	dir := t.TempDir()
	for name, content := range map[string][]byte{"update-" + target + ".json": raw, "update-" + target + ".json.sig": []byte(sign(raw)), m.SHA256 + ".zip": data} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sender.CacheTarget(context.Background(), target, dir); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"single", "split", "retry-manual", "retry-coordinator", "same-version", "newer-peer", "regular-preview", "changed", "wrong-key", "old", "legacy"} {
		t.Run(scenario, func(t *testing.T) {
			p := newUpdatePair(t)
			if scenario == "split" {
				for _, side := range []*taskFixture{&p.a, &p.b} {
					if err := side.st.Close(); err != nil {
						t.Fatal(err)
					}
					if err := ActivateProjectStorage(context.Background(), side.path); err != nil {
						t.Fatal(err)
					}
					st, err := Open(side.path)
					if err != nil {
						t.Fatal(err)
					}
					side.st = st
					t.Cleanup(func() { st.Close() })
				}
			}
			receiver := channel()
			if scenario == "legacy" {
				if _, err := p.a.st.requestPackage("dev-b", "", sender); err == nil {
					t.Fatal("offered package to an old client")
				}
				return
			}
			version := "0.0.0-preview.474"
			if scenario == "same-version" {
				version = m.Version
			}
			if scenario == "newer-peer" {
				version = "1.0.43"
			}
			if scenario == "regular-preview" {
				version = "1.0.42-preview.272"
			}
			if err := p.a.st.SetNetwork(testBroker, HostPeerID, []NetPeer{{ID: "dev-b", Name: "Receiver", Age: 1, Version: version}}); err != nil {
				t.Fatal(err)
			}
			id, err := p.a.st.requestPackage("dev-b", "", sender)
			if scenario == "same-version" || scenario == "newer-peer" {
				if err == nil || !strings.Contains(err.Error(), "нет более новой версии") || id != "" {
					t.Fatalf("unexpected transfer %q, %v", id, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "wrong-key" {
				receiver.PublicKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
			}
			build := 474
			if scenario == "old" {
				build = 475
			}
			retry := strings.HasPrefix(scenario, "retry-")
			for step := 0; step < 12; step++ {
				if retry && step == 2 {
					// A second click while transfer is in progress cannot enqueue another offer.
					if _, err := p.a.st.requestPackage("dev-b", "", sender); err == nil {
						t.Fatal("duplicate transfer accepted")
					}
				}
				if retry && step == 4 {
					if u := netUpdate(t, p.a.st, "dev-b"); u.State != UpdateFailed {
						t.Fatalf("expected sender failure, got %+v", u)
					}
					project := ""
					if scenario == "retry-coordinator" {
						project = "Game"
					}
					previous := id
					id, err = p.a.st.requestPackage("dev-b", project, sender)
					if err != nil || id == previous {
						t.Fatalf("retry %q: %v", id, err)
					}
				}
				from, to, peer, c := p.a.st, p.b.st, HostPeerID, receiver
				if step%2 == 1 {
					from, to, peer, c = p.b.st, p.a.st, "dev-b", sender
				}
				pending, err := from.NetPending(testBroker, 100)
				if err != nil {
					t.Fatal(err)
				}
				if len(pending) == 0 {
					break
				}
				for _, out := range pending {
					if len(out.Body) > broker.MaxMessageBody {
						t.Fatal("oversized transfer")
					}
					p.seq++
					in := NetIncoming{Seq: p.seq, From: peer, OpID: out.OpID, Body: out.Body}
					b, ok := decodeNetIncoming(in)
					if !ok || b.Task != id {
						t.Fatal("malformed packet")
					}
					if retry && step == 3 {
						// Lose the source between windows. The receiving client still has a partial archive.
						c = channel()
					}
					if b.Kind == "update" {
						if err := to.ApplyNet(testBroker, in); err != nil {
							t.Fatal(err)
						}
					} else {
						if b.Kind == packagePart && b.Package.Offset == 0 && scenario == "changed" {
							b.Package.Part[0] ^= 1
						}
						if b.Kind == packagePull {
							bogus := in
							bogus.From = "other"
							bogus.OpID += ".foreign"
							if err := to.applyPackage(testBroker, bogus, b, c, build); err != nil {
								t.Fatal(err)
							}
							if sent, err := to.NetPending(testBroker, 1); err != nil || len(sent) != 0 {
								t.Fatal("unauthorized read")
							}
						}
						for i := 0; i < 2; i++ {
							if err := to.applyPackage(testBroker, in, b, c, build); err != nil {
								t.Fatal(err)
							}
						}
					}
					if err := from.NetDeliverySent(out); err != nil {
						t.Fatal(err)
					}
				}
			}
			reqs, err := p.b.st.NetUpdateRequests(testBroker)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := receiver.Load(); err == nil {
				t.Fatal("activated before idle")
			}
			if retry || scenario == "single" || scenario == "split" || scenario == "regular-preview" {
				if len(reqs) != 1 || reqs[0].ID != id {
					t.Fatalf("expected one complete request, got %v (sender: %+v)", reqs, netUpdate(t, p.a.st, "dev-b"))
				}
				digest, err := p.b.st.PackageDigest(reqs[0])
				if err != nil || digest != m.SHA256 {
					t.Fatal("lost package binding")
				}
				if _, err := receiver.Activate(strings.Repeat("b", 64), build); err == nil {
					t.Fatal("wrong digest")
				}
				if ready, err := receiver.Activate(digest, build); err != nil || ready != m {
					t.Fatalf("activation: %v", err)
				}
				if _, err := receiver.Load(); err != nil {
					t.Fatal(err)
				}
				reply, want := m.Version, UpdateDone
				if scenario == "regular-preview" {
					// An old receiver can report its public channel as current
					// while the paired package waits for active work.
					reply, want = version, UpdateFailed
				}
				if err := p.b.st.ReplyNetUpdate(reqs[0], UpdateQueued, "", ""); err != nil {
					t.Fatal(err)
				}
				if err := p.b.st.FinishNetUpdate(testBroker, HostPeerID, id, UpdateDone, reply, ""); err != nil {
					t.Fatal(err)
				}
				p.carry(t, false)
				if u := netUpdate(t, p.a.st, "dev-b"); u.State != want || u.Version != reply {
					t.Fatalf("reply %+v, want %s for %s", u, want, reply)
				}
			} else if u := netUpdate(t, p.a.st, "dev-b"); len(reqs) > 0 || (u.State != UpdateFailed && u.State != UpdateRefused) {
				t.Fatalf("bad package accepted: %v, %+v", reqs, u)
			}
		})
	}
}
