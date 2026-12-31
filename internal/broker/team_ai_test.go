package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTeamInferenceIsolation(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	gateway := b.Handler()
	device := hash("fixture-device")
	register := func(key string) string {
		t.Helper()
		member := teamID(hash(key))
		if _, err := b.db.Exec("INSERT INTO team_members(id,key_hash) VALUES(?,?)", member, hash(key)); err != nil {
			t.Fatal(err)
		}
		return sourceID(member, device)
	}
	source, caller := register("source"), register("caller")
	call := func(key, id, action string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", teamAIPath, bytes.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("X-Device", device)
		r.Header.Set("X-Source", id)
		r.Header.Set("X-Target", source)
		r.Header.Set("X-Action", action)
		r.Header.Set("X-Request", "ticket")
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("want %d got %d", status, w.Code)
		}
	}
	pub := TeamSource{ID: source, Name: "Source", Models: []PresenceLocalModel{{ID: "first", Name: "Public", ShareScope: "team", Model: "fixture"}}}
	ask := TeamSource{ID: caller, Name: "Consumer"}
	expect(call("unregistered", source, "sync", pub), 403)
	expect(call("caller", source, "sync", pub), 409)
	expect(call("caller", caller, "sync", pub), 400)
	expect(call("source", source, "sync", pub), 200)
	lookup := func(want bool) {
		t.Helper()
		resp := call("caller", caller, "sync", ask)
		expect(resp, 200)
		if strings.Contains(resp.Body.String(), source) != want {
			t.Fatal("unexpected source visibility")
		}
	}
	lookup(true)
	legacy := pub
	legacy.Agents = []TeamAgent{{Agent: "codex", Models: []string{"old"}}}
	expect(call("source", source, "sync", legacy), 200)
	response := call("caller", caller, "sync", ask)
	expect(response, 200)
	if strings.Contains(response.Body.String(), "codex") || !strings.Contains(response.Body.String(), "first") {
		t.Fatal("legacy inventory did not keep only the local model")
	}
	expect(call("caller", caller, "request", ModelProxyJob{EndpointID: "workspace-codex-" + source, Method: "POST", Subpath: "/chat/completions", Body: json.RawMessage("{}")}), 400)
	for _, path := range []string{"/admin", "/v1/models?all=true", "/chat/completions/../files", "/capabilities"} {
		expect(call("caller", caller, "request", ModelProxyJob{EndpointID: "first", Method: "GET", Subpath: path}), 400)
	}
	job := ModelProxyJob{EndpointID: "private", Method: "GET", Subpath: "/models"}
	expect(call("caller", caller, "request", job), 403)
	job.EndpointID = "first"
	expect(call("source", source, "request", job), 403)
	// Even a second valid member with the request ID cannot supply an answer.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	job.RequestID = "ticket"
	job.FromPeer = teamID(hash("caller"))
	pending, ok := b.teamAI.hub.enqueue(source, job, ctx)
	if !ok {
		t.Fatal("queue refused test job")
	}
	expect(call("caller", caller, "reply", nil), 410)
	polled := call("source", source, "poll-now", nil)
	expect(polled, 200)
	var received ModelProxyJob
	if json.Unmarshal(polled.Body.Bytes(), &received) != nil || received.RequestID != pending.job.RequestID || pending.dispatchedAt.IsZero() {
		t.Fatal("unauthorized reply consumed the job or busy forwarder lost it")
	}
	expect(call("source", source, "poll-now", nil), 503)
	expect(call("source", source, "sync", TeamSource{ID: source, Name: "Off"}), 200)
	select {
	case _, open := <-pending.streamReady:
		if open {
			t.Fatal("withdrawn request remained open")
		}
	case <-ctx.Done():
		t.Fatal("withdrawal did not wake waiting caller")
	}
	expect(call("source", source, "sync", pub), 200)
	b.teamAI.Lock()
	e := b.teamAI.entries[source]
	e.seen = time.Now().Add(-2 * TeamSourceTTL)
	b.teamAI.entries[source] = e
	b.teamAI.Unlock()
	expect(call("caller", caller, "request", job), 403)
	lookup(false)
	expect(call("source", source, "sync", pub), 200)
	if _, err := b.db.Exec("UPDATE team_members SET revoked=1 WHERE key_hash=?", hash("source")); err != nil {
		t.Fatal(err)
	}
	lookup(false)
	for _, op := range []string{"sync", "poll", "reply", "request"} {
		expect(call("source", source, op, pub), 403)
	}
	expect(call("caller", caller, "request", job), 403)
}

func TestLocalModelWithWorkspacePrefix(t *testing.T) {
	j := ModelProxyJob{EndpointID: "workspace-1", Method: "GET", Subpath: "/models"}
	if !j.ValidTeamRequest() {
		t.Fatal("ordinary local model rejected")
	}
}
