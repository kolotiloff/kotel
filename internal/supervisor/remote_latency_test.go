package supervisor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

// Run with KOTEL_REMOTE_TIMING=1. Both clients are ordinary TLS members.
// Only the worker executable and the imposed network delay are synthetic.
func TestRemoteWorkerTiming(t *testing.T) {
	if os.Getenv("KOTEL_REMOTE_TIMING") != "1" {
		t.Skip("opt-in remote CLI transport timing")
	}
	scenario := os.Getenv("KOTEL_REMOTE_SCENARIO")
	workerMode, target := "remote-burst", "done"
	switch scenario {
	case "offline-cancel":
		workerMode, target = "remote-burst-cancelled", "cancelled"
	case "failed", "cancelled":
		workerMode += "-" + scenario
		target = scenario
	case "", "legacy", "asymmetric":
	default:
		t.Fatalf("unknown remote fixture scenario %q", scenario)
	}
	for _, agent := range []string{"codex", "cursor", "claude"} {
		t.Run(agent, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			origin, _ := netComputer(t, ctx, "origin")
			server, err := broker.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			var delayed, cut, dropped atomic.Bool
			resumeReplies := make(chan struct{})
			var sends atomic.Int32
			handler := server.Handler()
			endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if scenario == "legacy" && (r.URL.Path == "/v1/send-batch" || r.URL.Path == "/v1/inbox-watch") {
					http.NotFound(w, r)
					return
				}
				if cut.Load() && strings.HasPrefix(r.URL.Path, "/v1/send") {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						return
					}
					r.Body = io.NopCloser(bytes.NewReader(body))
					if bytes.Contains(body, []byte(`"op_id":"cancel.`)) {
						// Break the TLS connection before the broker can commit.
						if !dropped.Load() {
							conn, _, err := w.(http.Hijacker).Hijack()
							if err != nil {
								t.Error(err)
								return
							}
							_ = conn.Close()
							dropped.Store(true)
							return
						}
					} else {
						// Make the intermediate broker receipt observable even on a fast worker.
						select {
						case <-resumeReplies:
						case <-r.Context().Done():
							return
						case <-ctx.Done():
							return
						}
					}
				}
				if delayed.Load() {
					if strings.HasPrefix(r.URL.Path, "/v1/send") {
						sends.Add(1)
					}
					delay := 80 * time.Millisecond
					if scenario == "asymmetric" && strings.HasPrefix(r.URL.Path, "/v1/inbox") {
						delay = 300 * time.Millisecond
					}
					time.Sleep(delay)
				}
				handler.ServeHTTP(w, r)
			}))
			defer endpoint.Close()
			invite := func() string { return timingInvitation(t, server, endpoint) }
			worker := newTaskHarness(t, workerMode, AdapterLauncher{AllowTasks: true})
			defer worker.stop()
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if err := worker.st.SetComputerAgent(agent, exe, "", "worker"); err != nil {
				t.Fatal(err)
			}
			action := func(name string, in any) {
				t.Helper()
				raw, err := json.Marshal(in)
				if err != nil {
					t.Fatal(err)
				}
				out, err := control.CallContext(ctx, worker.root, control.Request{Cmd: "server", Action: name, Text: string(raw)})
				if err != nil || !out.OK {
					t.Fatalf("%s: %v %s", name, err, out.Error)
				}
			}
			action("connect", map[string]string{"code": invite(), "name": "Executor"})
			action("accept", map[string]bool{"on": true})
			if err := origin.server.Connect(ctx, invite(), "Origin"); err != nil {
				t.Fatal(err)
			}
			peer := ""
			for until := time.Now().Add(20 * time.Second); peer == ""; {
				origin.server.ReportPresence(ctx)
				origin.networkRound(ctx)
				peers, err := origin.store.NetPeers()
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range peers {
					if p.Name == "Executor" && p.Ready != nil && p.Ready.Accept {
						peer = p.ID
					}
				}
				if time.Now().After(until) {
					t.Fatal("executor did not publish readiness")
				}
				if peer == "" {
					time.Sleep(50 * time.Millisecond)
				}
			}
			done := make(chan struct{})
			go func() { defer close(done); origin.runNetwork(ctx, 3*time.Second) }()
			defer func() { cancel(); <-done }()
			delayed.Store(true)
			start := time.Now()
			id, _, err := origin.store.StartTask(core.StartTaskRequest{Project: "Game", Computer: peer, Provider: agent, Text: "Remote probe", OpID: "remote-burst"})
			if err != nil {
				t.Fatal(err)
			}
			origin.WakeTaskQueues()
			var first, launched time.Duration
			stopped, queued, sent := false, false, false
			for {
				if launched == 0 && len(worker.runs()) > 0 {
					launched = time.Since(start)
				}
				feed, err := origin.store.TaskFeed(id)
				if err != nil {
					t.Fatal(err)
				}
				count := 0
				verified := false
				for _, it := range feed.Items {
					if it.Kind == "report" && it.Verified && it.Text == "remote probe complete" {
						verified = true
					}
					if strings.HasPrefix(it.Text, "fixture-line-") {
						if it.Text != "fixture-line-"+strconv.Itoa(count) {
							t.Fatalf("fragment %d out of order: %s", count, it.Text)
						}
						count++
					}
				}
				if first == 0 && count > 0 {
					first = time.Since(start)
				}
				if target == "cancelled" && !stopped && count == 16 {
					cut.Store(scenario == "offline-cancel")
					if state, err := origin.store.CancelTask(id); err != nil || state != "cancelling" {
						t.Fatal(state, err)
					}
					origin.WakeTaskQueues()
					stopped = true
				}
				if scenario == "offline-cancel" && dropped.Load() && !sent && feed.Task.Remote != nil {
					switch feed.Task.Remote.CancelState {
					case "queued":
						if !queued {
							queued = true
							t.Log("stop remains queued after connection loss")
							origin.WakeTaskQueues()
						}
					case "sent":
						if !queued || feed.Task.State != "running" {
							t.Fatal("broker receipt skipped queued state or was mistaken for worker confirmation")
						}
						sent = true
						close(resumeReplies)
						t.Log("stop accepted by broker, waiting for worker confirmation")
					}
				}
				if feed.Task.State == target {
					if scenario == "offline-cancel" && (!sent || len(worker.runs()) != 1) {
						t.Fatal("missing stop receipt or duplicate worker launch")
					}
					if target == "done" && !verified {
						t.Fatal("verified worker report missing at origin")
					}
					if count != 16 || launched == 0 {
						t.Fatalf("incomplete visible reply: %d lines, launch %v", count, launched)
					}
					t.Logf("submit to worker entry %s, first text on origin %s, %s on origin %s, send requests %d", launched.Round(time.Millisecond), first.Round(time.Millisecond), target, time.Since(start).Round(time.Millisecond), sends.Load())
					break
				}
				if time.Since(start) > 30*time.Second || feed.Task.State == "failed" || feed.Task.State == "blocked" {
					t.Fatalf("remote task state %s, %d visible lines", feed.Task.State, count)
				}
				time.Sleep(10 * time.Millisecond)
			}
			waitNoTaskReservations(t)
		})
	}
}

func timingInvitation(t *testing.T, server *broker.Broker, endpoint *httptest.Server) string {
	t.Helper()
	code, err := server.Invite(strings.TrimPrefix(endpoint.URL, "https://"))
	if err != nil {
		t.Fatal(err)
	}
	inv, err := broker.ParseInvitation(code.Code)
	if err != nil {
		t.Fatal(err)
	}
	pin := sha256.Sum256(endpoint.Certificate().Raw)
	inv.Fingerprint = hex.EncodeToString(pin[:])
	return inv.String()
}

// A task committed during either slow periodic request must reach the broker
// before the request returns. Use a barrier rather than a latency threshold.
func TestTaskSendDuringNetworkPoll(t *testing.T) {
	for _, path := range []string{"/v1/inbox", "/v1/tasks"} {
		t.Run(strings.TrimPrefix(path, "/v1/"), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			origin, _ := netComputer(t, ctx, "origin")
			server, err := broker.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			blocked, release, sent := make(chan struct{}, 1), make(chan struct{}), make(chan struct{}, 1)
			var count atomic.Int32
			handler := server.Handler()
			endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == path {
					select {
					case blocked <- struct{}{}:
					default:
					}
					select {
					case <-release:
					case <-ctx.Done():
						return
					}
				}
				handler.ServeHTTP(w, r)
				if r.URL.Path == "/v1/send" && count.Add(1) == 1 {
					sent <- struct{}{}
				}
			}))
			defer endpoint.Close()
			if err = origin.server.Connect(ctx, timingInvitation(t, server, endpoint), "Origin"); err != nil {
				t.Fatal(err)
			}
			n, ok := origin.server.Network()
			if !ok {
				t.Fatal("missing network")
			}
			peer := core.NetPeer{ID: server.HostPeerID(), Host: true, Name: "Executor", Agents: []core.NetAgent{{Agent: "codex"}}}
			if err = origin.store.SetNetwork(n.BrokerID, n.Self, []core.NetPeer{peer}); err != nil {
				t.Fatal(err)
			}
			done := make(chan string, 1)
			go func() {
				if path == "/v1/tasks" {
					done <- origin.shareTasks(ctx, n)
				} else {
					done <- origin.exchangeNetworkMessages(ctx, n)
				}
			}()
			defer func() {
				close(release)
				if problem := <-done; problem != "" {
					t.Error(problem)
				}
				if pending, err := origin.store.NetPending(n.BrokerID, 1); err != nil || len(pending) != 0 || count.Load() != 1 {
					t.Errorf("pending %d, sends %d, error %v", len(pending), count.Load(), err)
				}
			}()
			select {
			case <-blocked:
			case <-ctx.Done():
				t.Fatal("poll did not start")
			}
			if _, _, err := origin.store.StartTask(core.StartTaskRequest{Project: "Game", Computer: peer.ID, Provider: "codex", Text: "Probe", OpID: "poll-send"}); err != nil {
				t.Fatal(err)
			}
			origin.WakeTaskQueues()
			select {
			case <-sent:
			case <-ctx.Done():
				t.Fatal("send waited for periodic response")
			}
		})
	}
}

func TestTaskListRefusalDoesNotStopMessageExchange(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	origin, _ := netComputer(t, ctx, "origin")
	server, err := broker.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var reject atomic.Bool
	reject.Store(true)
	handler := server.Handler()
	endpoint := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/tasks" && reject.Load() {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer endpoint.Close()
	if err = origin.server.Connect(ctx, timingInvitation(t, server, endpoint), "Origin"); err != nil {
		t.Fatal(err)
	}
	for round := 0; round <= peersEvery; round++ {
		origin.networkRound(ctx)
		view, err := origin.Server(ctx, "status", nil)
		if err != nil {
			t.Fatal(err)
		}
		st := view.(serverView)
		if st.Network != "" || strings.Contains(st.TaskListError, "400") != (round < peersEvery) {
			t.Fatalf("round %d, messages %q, list %q", round, st.Network, st.TaskListError)
		}
		reject.Store(false)
	}
}
