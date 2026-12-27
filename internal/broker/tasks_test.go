package broker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Shared task lists (T-047): each computer posts its own tasks and gets the
// lists of the others, never its own; a newer list replaces the older one;
// a list over the limits is refused whole.
func TestSharedTaskLists(t *testing.T) {
	host := newService(t, t.TempDir())
	if err := host.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	code, err := host.Invite(host.Status().Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	member := newService(t, t.TempDir())
	if err := member.Connect(ctx(t), code.Code, "Ноутбук"); err != nil {
		t.Fatal(err)
	}
	hostNet, _ := host.Network()
	memberNet, _ := member.Network()

	mine := []SharedTask{{ID: "t-1", Project: "Game", Title: "Меню", Agent: "codex", State: "done", CreatedAt: "2026-11-08T10:00:00Z", FinishedAt: "2026-11-08T10:05:00Z", Report: "Готово", Tokens: 5500}}
	others, err := host.ShareTasks(ctx(t), hostNet, mine)
	if err != nil || len(others) != 0 {
		t.Fatalf("host alone: %+v %v", others, err)
	}
	theirs := []SharedTask{{ID: "t-2", Project: "Game", Title: "Сборка", Agent: "claude", State: "running", CreatedAt: "2026-11-08T11:00:00Z"}}
	others, err = member.ShareTasks(ctx(t), memberNet, theirs)
	if err != nil || len(others) != 1 || others[0].Peer != HostPeer || len(others[0].Tasks) != 1 || others[0].Tasks[0] != mine[0] {
		t.Fatalf("member sees %+v %v", others, err)
	}
	if others[0].Age < 0 || others[0].Age > 5 {
		t.Fatalf("age %d", others[0].Age)
	}
	// The host now sees the member's list under the member's name.
	others, err = host.ShareTasks(ctx(t), hostNet, nil)
	if err != nil || len(others) != 1 || others[0].Name != "Ноутбук" || others[0].Tasks[0].ID != "t-2" {
		t.Fatalf("host sees %+v %v", others, err)
	}
	// The host's empty list replaced its earlier one.
	others, err = member.ShareTasks(ctx(t), memberNet, theirs)
	if err != nil || len(others) != 1 || len(others[0].Tasks) != 0 {
		t.Fatalf("after an empty list %+v %v", others, err)
	}
	// Over the limits: refused, nothing stored.
	long := []SharedTask{{ID: "t-3", Project: "Game", Title: strings.Repeat("я", MaxSharedTitle+1), Agent: "codex", State: "done", CreatedAt: "2026-11-08T11:00:00Z"}}
	if _, err := member.ShareTasks(ctx(t), memberNet, long); err == nil {
		t.Fatal("a title over the limit was accepted")
	}
	many := make([]SharedTask, MaxSharedTasks+1)
	for i := range many {
		many[i] = SharedTask{ID: "t", Project: "Game", Title: "x", Agent: "codex", State: "done", CreatedAt: "2026-11-08T11:00:00Z"}
	}
	if _, err := member.ShareTasks(ctx(t), memberNet, many); err == nil {
		t.Fatal("too many tasks were accepted")
	}
	others, _ = host.ShareTasks(ctx(t), hostNet, nil)
	if len(others) != 1 || len(others[0].Tasks) != 1 || others[0].Tasks[0].ID != "t-2" {
		t.Fatalf("a refused list changed the stored one: %+v", others)
	}
}

func TestSharedTaskWritingFallsBackToReading(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var input sharedRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Tasks) != 1 || input.Tasks[0].ChatWrite {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !input.Tasks[0].Chat {
			t.Error("read capability was dropped along with write")
		}
		writeJSON(w, http.StatusOK, sharedResponse{BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"})
	}))
	defer server.Close()
	fingerprint := sha256.Sum256(server.Certificate().Raw)
	conn := Connection{Address: strings.TrimPrefix(server.URL, "https://"), Fingerprint: hex.EncodeToString(fingerprint[:]), BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"}
	tasks := []SharedTask{{ID: "task-1", Project: "Game", Title: "Work", Agent: "codex", State: "running",
		CreatedAt: "2026-11-19T09:19:00Z", Chat: true, ChatWrite: true}}
	if _, err := PostSharedTasks(ctx(t), conn, tasks); err != nil || calls.Load() != 2 || !tasks[0].ChatWrite {
		t.Fatalf("legacy broker read fallback: %d posts, %v", calls.Load(), err)
	}
}

func TestSharedTaskDetailsWithLegacyBroker(t *testing.T) {
	const brokerID = "brk-0000000000000000"
	const deviceID = "dev-0000000000000000"
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var input struct {
			Tasks []struct {
				ID, Project, Title, Agent, State string
				CreatedAt                        string `json:"created_at"`
			}
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&input); err != nil || len(input.Tasks) != 2 || input.Tasks[0].ID != "task-1" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, sharedResponse{BrokerID: brokerID, DeviceID: deviceID})
	}))
	defer server.Close()
	fingerprint := sha256.Sum256(server.Certificate().Raw)
	conn := Connection{Address: strings.TrimPrefix(server.URL, "https://"), Fingerprint: hex.EncodeToString(fingerprint[:]), BrokerID: brokerID, DeviceID: deviceID}
	tasks := []SharedTask{
		{ID: "task-1", Project: "Game", Title: "Work", Agent: "codex", State: "running",
			CreatedAt: "2026-11-19T09:19:00Z", StartedAt: "2026-11-19T09:20:00Z", Model: "gpt-6.2-sol[effort=medium]", KeepOpen: true, Edit: &TaskEditRevision{Title: 3, Archive: 1}, Chat: true},
		{ID: "task-2", Project: "Game", Title: "Follow-up", Agent: "codex", State: "running",
			CreatedAt: "2026-11-19T09:21:00Z", PendingLaunch: true, WaitsForLock: "shared cache"},
	}
	if _, err := PostSharedTasks(ctx(t), conn, tasks); err != nil || calls.Load() != 6 {
		t.Fatalf("legacy broker fallback: %d posts, %v", calls.Load(), err)
	}
	if !tasks[0].Chat || tasks[0].Edit == nil || !tasks[0].KeepOpen || tasks[0].Model == "" || tasks[0].StartedAt == "" || !tasks[1].PendingLaunch || tasks[1].WaitsForLock == "" {
		t.Fatal("fallback modified the caller's snapshot")
	}
}

func TestWaitingSinceWithPreviousBroker(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input sharedRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Tasks) != 1 {
			t.Error("expected one task")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		task := input.Tasks[0]
		if task.State != "waiting_owner" || task.Model != "example" {
			t.Error("lost waiting state or model")
		}
		if (calls.Add(1) == 1) != (task.WaitingSince != "") {
			t.Error("expected the wait time only on the first attempt")
		}
		if task.WaitingSince != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, sharedResponse{BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"})
	}))
	defer server.Close()
	fp := sha256.Sum256(server.Certificate().Raw)
	conn := Connection{Address: strings.TrimPrefix(server.URL, "https://"), Fingerprint: hex.EncodeToString(fp[:]), BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"}
	tasks := []SharedTask{{ID: "task", Project: "Game", Agent: "codex", State: "waiting_owner", Model: "example", CreatedAt: "2026-12-15T12:00:00Z", WaitingSince: "2026-12-15T12:00:24Z"}}
	if _, err := PostSharedTasks(ctx(t), conn, tasks); err != nil || calls.Load() != 2 || tasks[0].WaitingSince == "" {
		t.Fatalf("question fallback: %v, %d calls", err, calls.Load())
	}
}

func TestArchiveDeadlineWithPreviousBroker(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		var input sharedRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Tasks) != 1 {
			t.Error("expected one task")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		task := input.Tasks[0]
		if !task.KeepOpen || task.ActiveDurationMS == nil || *task.ActiveDurationMS != 23500 {
			t.Error("lost placement or duration")
		}
		if n == 1 {
			if task.ArchiveAt == 0 {
				t.Error("missing deadline")
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if task.ArchiveAt != 0 {
			t.Error("expected fallback without deadline")
		}
		writeJSON(w, http.StatusOK, sharedResponse{BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"})
	}))
	defer server.Close()
	fp := sha256.Sum256(server.Certificate().Raw)
	conn := Connection{Address: strings.TrimPrefix(server.URL, "https://"), Fingerprint: hex.EncodeToString(fp[:]), BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"}
	ms := int64(23500)
	tasks := []SharedTask{{ID: "task", Project: "Game", Agent: "codex", State: "done", CreatedAt: "2026-12-15T12:00:00Z", FinishedAt: "2026-12-15T12:00:24Z", KeepOpen: true, ArchiveAt: 1797336084000, ActiveDurationMS: &ms}}
	if _, err := PostSharedTasks(ctx(t), conn, tasks); err != nil || calls.Load() != 2 || tasks[0].ArchiveAt == 0 {
		t.Fatalf("deadline fallback: %v, %d calls", err, calls.Load())
	}
}

func TestSharedTaskTimingWithPreviousBroker(t *testing.T) {
	const stamp = "2026-12-14T10:02:00Z"
	var duration int64
	tasks := []SharedTask{
		{ID: "one", Project: "Game", Agent: "local", State: "running", CreatedAt: stamp, StartedAt: stamp, ActiveStartedAt: stamp, Chat: true, ChatWrite: true, Model: "Qwen3", Edit: &TaskEditRevision{Title: 2}},
		{ID: "two", Project: "Game", Agent: "local", State: "done", CreatedAt: stamp, ActiveDurationMS: &duration},
	}
	for _, legacy := range []bool{false, true} {
		var calls atomic.Int32
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := calls.Add(1)
			var input sharedRequest
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Tasks) != 2 {
				t.Error("invalid snapshot")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			a, b := input.Tasks[0], input.Tasks[1]
			if !a.ChatWrite || !a.Chat || a.Model != "Qwen3" || a.StartedAt != stamp || a.Edit == nil || a.Edit.Title != 2 {
				t.Error("lost unrelated fields")
			}
			if n == 1 && (a.ActiveStartedAt != stamp || b.ActiveDurationMS == nil || *b.ActiveDurationMS != 0) {
				t.Error("missing timing on first post")
			}
			if legacy && (a.ActiveStartedAt != "" || b.ActiveDurationMS != nil) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, sharedResponse{BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"})
		}))
		defer server.Close()
		fingerprint := sha256.Sum256(server.Certificate().Raw)
		conn := Connection{Address: strings.TrimPrefix(server.URL, "https://"), Fingerprint: hex.EncodeToString(fingerprint[:]), BrokerID: "brk-0000000000000000", DeviceID: "dev-0000000000000000"}
		want := int32(1)
		if legacy {
			want = 2
		}
		if _, err := PostSharedTasks(ctx(t), conn, tasks); err != nil || calls.Load() != want {
			t.Fatalf("legacy=%t posts=%d err=%v", legacy, calls.Load(), err)
		}
		if tasks[0].ActiveStartedAt != stamp || tasks[1].ActiveDurationMS != &duration {
			t.Fatal("modified caller timing")
		}
	}
}

func TestInvalidLocalSummaryIsNotSentOrDowngraded(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	fp := sha256.Sum256(server.Certificate().Raw)
	conn := Connection{Address: strings.TrimPrefix(server.URL, "https://"), Fingerprint: hex.EncodeToString(fp[:])}
	task := SharedTask{ID: "task-1", Project: "Game", Agent: "codex", State: "running",
		CreatedAt: "2026-11-19T09:19:00Z", Chat: true, ChatWrite: true, ActiveStartedAt: "private-value"}
	_, err := PostSharedTasks(ctx(t), conn, []SharedTask{task})
	if err == nil || !strings.Contains(err.Error(), "время выполнения") || strings.Contains(err.Error(), "private-value") || calls.Load() != 0 {
		t.Fatalf("invalid snapshot, posts %d, error %v", calls.Load(), err)
	}
}

// The per-field limits count characters, while the request limit counts
// bytes after JSON escaping. A full page of valid summaries can exceed it.
func TestSharedTasksFitEncodedPage(t *testing.T) {
	srv := serve(t, t.TempDir())
	code, err := srv.b.Invite(srv.addr)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := ParseInvitation(code.Code)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := Register(ctx(t), inv, "Member")
	if err != nil {
		t.Fatal(err)
	}
	tasks := make([]SharedTask, MaxSharedTasks)
	title := strings.Repeat("<", MaxSharedTitle)
	report := strings.Repeat(">&", MaxSharedReport/2)
	for i := range tasks {
		tasks[i] = SharedTask{ID: randomProxyID(), Project: "Game", Agent: "local", State: "done", CreatedAt: "2026-12-15T20:00:00Z", Title: title, Report: report, Tokens: 100}
	}
	raw, _ := json.Marshal(sharedRequest{Tasks: tasks})
	if len(raw) <= maxSharedBody || !validSharedTasks(tasks) {
		t.Fatal("expected a valid oversized request")
	}
	if _, err := PostSharedTasks(ctx(t), conn, tasks); err != nil {
		t.Fatalf("page of %d bytes: %v", len(raw), err)
	}
	got, err := srv.b.ShareTasks(srv.b.HostPeerID(), nil)
	if err != nil || len(got) != 1 || len(got[0].Tasks) != len(tasks) {
		t.Fatalf("page not stored: %v", err)
	}
	for i, row := range got[0].Tasks {
		if tasks[i].Report != report || row.Report == "" || !strings.HasPrefix(report, row.Report) {
			t.Fatal("lost preview or mutated source")
		}
		row.Report = report
		if row != tasks[i] {
			t.Fatal("changed task metadata")
		}
	}
}
