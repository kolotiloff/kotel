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
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Same member, same TLS endpoint. The control path must make progress
// before the model and package gates are released, regardless of latency.
func TestQueueCrossTraffic(t *testing.T) {
	for _, mode := range []string{"idle", "held-model", "held-upload", "both"} {
		t.Run(mode, func(t *testing.T) {
			runQueueProbe(t, mode == "held-model" || mode == "both", mode == "held-upload" || mode == "both")
		})
	}
}

func runQueueProbe(t *testing.T, model, upload bool) {
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	origin, _ := netComputer(t, ctx, "origin")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := broker.Open(t.TempDir())
	check(err)
	defer b.Close()
	peer := b.HostPeerID()
	check(b.Report(peer, broker.Presence{Name: "Host"}))
	handler := b.Handler()
	modelSeen, releaseModel := make(chan struct{}), make(chan struct{})
	chunkSeen, releaseChunk := make(chan struct{}), make(chan struct{})
	var modelPosts, chunks atomic.Int32
	type stamp struct {
		id              string
		entered, stored time.Time
	}
	received := make(chan stamp, 64)
	endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if strings.HasPrefix(r.URL.Path, "/v1/models/proxy/") {
			raw, err := io.ReadAll(r.Body)
			if err != nil || string(raw) != "{}" || r.Method != "POST" || modelPosts.Add(1) != 1 {
				t.Error("unexpected model request")
				w.WriteHeader(400)
				return
			}
			close(modelSeen)
			select {
			case <-releaseModel:
			case <-ctx.Done():
				return
			}
			if upload {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				conn.Close() // entire request received, no response bytes
			} else {
				w.WriteHeader(502)
			}
			return
		}
		if r.URL.Path != "/v1/send" {
			handler.ServeHTTP(w, r)
			return
		}
		var msg broker.OutgoingMessage
		raw, err := io.ReadAll(r.Body)
		if err != nil || json.Unmarshal(raw, &msg) != nil {
			t.Error("bad send")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if msg.OpID == "pkg.data.first" {
			if chunks.Add(1) != 1 {
				t.Error("duplicate upload")
				return
			}
			close(chunkSeen)
			select {
			case <-releaseChunk:
			case <-ctx.Done():
				return
			}
		}
		handler.ServeHTTP(w, r)
		select {
		case received <- stamp{msg.OpID, start, time.Now()}:
		case <-ctx.Done():
		}
	}))
	defer endpoint.Close()
	defer stop()
	check(origin.server.Connect(ctx, timingInvitation(t, b, endpoint), "Origin"))
	n, ok := origin.server.Network()
	if !ok {
		t.Fatal("no network")
	}
	origin.server.ReportPresence(ctx)
	origin.networkRound(ctx)
	await := func(gate <-chan struct{}) {
		t.Helper()
		select {
		case <-gate:
		case <-ctx.Done():
			t.Fatal("gate timed out")
		}
	}
	result := make(chan *httptest.ResponseRecorder, 1)
	if model {
		go func() {
			resp, err := origin.server.DoModelProxy(ctx, n, peer, "fixture", "POST", "/v1/responses", []byte("{}"))
			recorder := httptest.NewRecorder()
			writeModelProxyResponse(recorder, resp, err)
			result <- recorder
		}()
		await(modelSeen)
	}
	db, err := sql.Open("sqlite", filepath.Join(origin.root, dbName))
	check(err)
	defer db.Close()
	enqueue := func(id, kind, task string, payload []byte) {
		raw, err := json.Marshal(map[string]any{"kind": kind, "task": task, "payload": payload})
		check(err)
		_, err = db.ExecContext(ctx, "INSERT INTO net_outbox(broker,recipient,op_id,kind,task_id,body,created_at) VALUES (?,?,?,?,?,?,?)", n.BrokerID, peer, id, kind, task, string(raw), time.Now().UTC().Format(time.RFC3339Nano))
		check(err)
	}
	const packageID = "upd-p0000000000000000"
	if upload {
		enqueue("pkg.data.first", "package_part", packageID, make([]byte, 128<<10))
	}
	done := make(chan struct{})
	go func() { defer close(done); origin.runNetwork(ctx, time.Hour) }()
	defer func() { stop(); <-done }()
	if upload {
		await(chunkSeen)
	}

	var cursor int64
	read := func(id string) stamp {
		t.Helper()
		select {
		case s := <-received:
			page, err := b.Inbox(peer, cursor)
			check(err)
			if s.id != id || len(page) != 1 || page[0].OpID != id || page[0].From != n.Self || page[0].Seq <= cursor {
				t.Fatal("missing, duplicate or reordered frame")
			}
			cursor = page[0].Seq
			return s
		case <-ctx.Done():
			t.Fatalf("blocked control, problem=%s", origin.networkProblem())
			return stamp{}
		}
	}
	var elapsed [5][]time.Duration
	probe := func(sample bool) {
		start := time.Now()
		id, err := origin.store.RequestAgentVersion(peer, "codex")
		check(err)
		origin.wakeTaskOutbox()
		s := read(id)
		reply, err := json.Marshal(map[string]string{"kind": "agent_version", "task": id, "agent": "codex", "text": "1.2.3"})
		check(err)
		check(b.Send(peer, n.Self, "reply."+id, reply))
		answered := time.Now()
		for {
			v, err := origin.store.AgentVersion(id)
			check(err)
			if v.Version == "1.2.3" {
				break
			}
			if ctx.Err() != nil {
				t.Fatal("reply stalled")
			}
			time.Sleep(time.Millisecond)
		}
		end := time.Now()
		if sample {
			for i, d := range []time.Duration{s.entered.Sub(start), s.stored.Sub(s.entered), answered.Sub(s.stored), end.Sub(answered), end.Sub(start)} {
				elapsed[i] = append(elapsed[i], d)
			}
		}
	}
	for range 24 {
		probe(true)
	}
	enqueue("cancel.task", "cancel", "task", nil)
	origin.wakeTaskOutbox()
	read("cancel.task")
	if model {
		close(releaseModel)
		select {
		case r := <-result:
			src, why := "upstream", ""
			if upload {
				src, why = "transport", "interrupted"
			}
			if r.Code != 502 || r.Header().Get(localagent.ModelGatewayHeader) != src || r.Header().Get(localagent.ModelGatewayReasonHeader) != why || modelPosts.Load() != 1 {
				t.Fatal("wrong failure classification or replay")
			}
			t.Logf("502 source=%s reason=%q posts=%d", src, why, modelPosts.Load())
		case <-ctx.Done():
			t.Fatal("model did not return")
		}
	}
	probe(false) // fresh control, never repeat a model call
	if upload {
		enqueue("update.cancel", "update_cancel_request", packageID, nil)
		origin.wakeTaskOutbox()
		turn, _, err := origin.store.NetDeliveryTurn(n.BrokerID, broker.SendBatchLimit, nil)
		check(err)
		if len(turn) != 1 || !turn[0].IsPackagePart() || len(core.DuringPackageUpload(turn)) != 0 {
			t.Fatal("update cancellation passed the package")
		}
		close(releaseChunk)
		read("pkg.data.first")
		read("update.cancel")
	}
	for {
		pending, err := origin.store.NetPending(n.BrokerID, 1)
		check(err)
		if len(pending) == 0 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("outbox still pending")
		}
		time.Sleep(time.Millisecond)
	}
	rest, err := b.Inbox(peer, cursor)
	check(err)
	if len(rest) != 0 || len(received) != 0 || (model && modelPosts.Load() != 1) {
		t.Fatal("unexpected replay")
	}
	for i, label := range []string{"start_to_handler", "send_handler", "fake_peer", "reply_to_read", "total"} {
		a := elapsed[i]
		slices.Sort(a)
		t.Logf("%s n=%d median=%.3fms p95=%.3fms", label, len(a), float64(a[11]+a[12])/2e6, float64(a[22])/1e6)
	}
}
