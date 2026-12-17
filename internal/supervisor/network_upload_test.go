package supervisor

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

// Hold the first upload at the broker. The version request and its response
// must make a complete round trip before the upload is allowed to finish.
func TestControlDuringPackageUpload(t *testing.T) {
	t.Run("roundtrip", func(t *testing.T) { checkPackageUpload(t, false) })
	t.Run("cancel", func(t *testing.T) { checkPackageUpload(t, true) })
}

func checkPackageUpload(t *testing.T, stop bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	origin, _ := netComputer(t, ctx, "origin")
	server, err := broker.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	arrived := make(chan string, 16)
	release := make(chan struct{})
	handler := server.Handler()
	endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/send" {
			var req struct {
				OpID string `json:"op_id"`
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || json.Unmarshal(body, &req) != nil {
				http.Error(w, "invalid", 400)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			select {
			case arrived <- req.OpID:
			case <-ctx.Done():
				return
			}
			if req.OpID == "pkg.data.first" {
				select {
				case <-release:
				case <-ctx.Done():
					return
				}
			}
		}
		handler.ServeHTTP(w, r)
	}))
	defer endpoint.Close()
	defer cancel()
	if err := origin.server.Connect(ctx, timingInvitation(t, server, endpoint), "Origin"); err != nil {
		t.Fatal(err)
	}
	n, ok := origin.server.Network()
	if !ok {
		t.Fatal("no network")
	}
	peer := server.HostPeerID()
	db, err := sql.Open("sqlite", filepath.Join(origin.root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, part := range []string{"first", "second"} {
		if _, err := db.Exec(`INSERT INTO net_outbox(broker,recipient,op_id,kind,task_id,body,created_at) VALUES (?,?,?,'package_part','upd-p0000000000000000','{"kind":"package_part"}',?)`, n.BrokerID, peer, "pkg.data."+part, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); origin.runNetwork(ctx, time.Hour) }()
	defer func() { cancel(); <-done }()
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-arrived:
			if got != want {
				t.Fatalf("received %s before %s", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("expected %s, problem: %s", want, origin.networkProblem())
		}
	}
	expect("pkg.data.first")
	if stop {
		cancel()
		<-done
		rows, err := origin.store.NetPending(n.BrokerID, 5)
		if err != nil || len(rows) != 2 || rows[0].OpID != "pkg.data.first" || rows[1].OpID != "pkg.data.second" {
			t.Fatalf("unconfirmed package lost or reordered: %v %v", rows, err)
		}
		return
	}
	// The bare test broker has no host supervisor to publish presence.
	if err := origin.store.SetNetwork(n.BrokerID, n.Self, []core.NetPeer{{ID: peer, Host: true, Name: "Host"}}); err != nil {
		t.Fatal(err)
	}
	id, err := origin.store.RequestAgentVersion(peer, "codex")
	if err != nil {
		t.Fatal(err)
	}
	origin.wakeTaskOutbox()
	expect(id)
	reply, _ := json.Marshal(map[string]string{"kind": "agent_version", "task": id, "agent": "codex", "text": "1.2.3"})
	if err := server.Send(peer, n.Self, "reply."+id, reply); err != nil {
		t.Fatal(err)
	}
	for {
		v, err := origin.store.AgentVersion(id)
		if err != nil {
			t.Fatal(err)
		}
		if v.Version == "1.2.3" {
			break
		}
		select {
		case op := <-arrived:
			t.Fatalf("unexpected send during upload: %s", op)
		case <-ctx.Done():
			t.Fatalf("inbox blocked by upload: %s", origin.networkProblem())
		case <-time.After(10 * time.Millisecond):
		}
	}
	close(release)
	expect("pkg.data.second")
	for {
		rows, err := origin.store.NetPending(n.BrokerID, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		select {
		case op := <-arrived:
			t.Fatalf("duplicate send: %s", op)
		case <-ctx.Done():
			t.Fatal("missing delivery acknowledgement")
		case <-time.After(10 * time.Millisecond):
		}
	}
}
