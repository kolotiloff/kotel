package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestLocalTaskBriefKeepsOperatorsReadable(t *testing.T) {
	for _, brief := range []core.TaskBrief{
		{Run: 1, Task: "0 < x-y <= k && n >= 0", Title: "a & b", Rules: "Use <name>"},
		{Run: 2, FollowUp: "a > b && c <= d", OwnerNotes: "x < y", HeldReport: "A&B"},
	} {
		brief.Note = "Keep literal \\u003c and a quoted \"value\"\n"
		raw, err := encodeLocalTaskBrief(brief)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{brief.Task, brief.Title, brief.Rules, brief.FollowUp, brief.OwnerNotes, brief.HeldReport} {
			if value != "" && !strings.Contains(raw, value) {
				t.Errorf("missing verbatim %q in %s", value, raw)
			}
		}
		var got core.TaskBrief
		if strings.ContainsAny(raw, "\r\n") || json.Unmarshal([]byte(raw), &got) != nil || !reflect.DeepEqual(got, brief) {
			t.Fatalf("brief did not round-trip as one JSON line: %q", raw)
		}
	}
}

func TestApplyLocalWorkerModelOverridePreservesEndpointModelForAgentSelector(t *testing.T) {
	snap := localagent.TaskSnapshot{
		Agent: localagent.AgentConfig{
			ID:     "la-mxiyyijh-kbn5lmy4",
			Name:   "Qwen-3",
			Effort: localagent.EffortMedium,
		},
		Endpoint: localagent.EndpointConfig{
			ID:    "ep-1",
			Model: "Qwen3-4B-Q4_K_M",
		},
	}

	gotEffort := applyLocalWorkerModelOverride(&snap, "la-mxiyyijh-kbn5lmy4[effort=high]", "")
	if gotEffort != "high" {
		t.Fatalf("effort = %q, want high", gotEffort)
	}
	if got := snap.EffectiveModel(); got != "Qwen3-4B-Q4_K_M" {
		t.Fatalf("EffectiveModel() = %q, want Qwen3-4B-Q4_K_M", got)
	}
}

func TestApplyLocalWorkerModelOverrideAllowsStandaloneOverride(t *testing.T) {
	snap := localagent.TaskSnapshot{
		Endpoint: localagent.EndpointConfig{
			Model: "old-model",
		},
	}
	gotEffort := applyLocalWorkerModelOverride(&snap, "Qwen4-35B-A3B", "low")
	if gotEffort != "low" {
		t.Fatalf("effort = %q, want low", gotEffort)
	}
	if got := snap.EffectiveModel(); got != "Qwen4-35B-A3B" {
		t.Fatalf("EffectiveModel() = %q, want Qwen4-35B-A3B", got)
	}
}

func TestLocalAgentSessionAcknowledgement(t *testing.T) {
	for _, ack := range []string{"", "\x00", "\x01"} {
		err := waitForSession(context.Background(), strings.NewReader(ack))
		if (err == nil) != (ack == "\x01") {
			t.Fatalf("ack %q: %v", ack, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitForSession(ctx, strings.NewReader("\x01")); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestLocalAgentFullStackOwnerChatAndResume(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix socket supervisor integration test")
	}
	// Build the real kotel binary so supervisor launches real `kotel local-worker`.
	binPath := filepath.Join(t.TempDir(), "kotel-e2e")
	args := []string{"build"}
	if runtime.GOOS == "darwin" {
		// As in scripts/check.sh, use the system linker for Go 1.22 builds.
		// Keep its UUID and signature intact by skipping the post-link
		// build ID rewrite on this temporary test binary.
		args = append(args, "-ldflags=-linkmode=external -buildid=")
	}
	build := exec.Command("go", append(args, "-o", binPath, ".")...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	for _, h := range []string{"builtin", "opencode", "qwen-code"} {
		t.Run(h, func(t *testing.T) { testLocalOwnerChat(t, binPath, h) })
	}
}

func testLocalOwnerChat(t *testing.T, binPath, harness string) {
	external := harness != "builtin"
	var turnCount atomic.Int32
	stalled := make(chan struct{})
	const correction = "Use revision history"
	var seenMu sync.Mutex
	var seenModels []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Model    string                           `json:"model"`
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		seenMu.Lock()
		seenModels = append(seenModels, req.Model)
		seenMu.Unlock()
		n := turnCount.Add(1)
		reply := "Привет! Я работаю."
		if n > 1 {
			reply = "Продолжаю диалог!"
		}
		if n == 3 {
			close(stalled)
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
				t.Error("model request was not interrupted")
			}
			return
		}
		if n == 4 {
			if len(req.Messages) == 0 || req.Messages[len(req.Messages)-1].Role != "user" || req.Messages[len(req.Messages)-1].Content != correction {
				t.Error("new request did not include the correction as its last user message")
			}
			reply = "Received the correction"
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunk := map[string]any{
			"id":    fmt.Sprintf("chatcmpl-%d", n),
			"model": req.Model,
			"choices": []map[string]any{{
				"index":         0,
				"delta":         map[string]any{"content": reply},
				"finish_reason": "stop",
			}},
			"timings": map[string]any{"predicted_per_second": 87.5},
			"usage": map[string]any{
				"prompt_tokens":         120,
				"prompt_tokens_details": map[string]any{"cached_tokens": 60},
				"completion_tokens":     12,
			},
		}
		b, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
	}))
	defer srv.Close()

	fakeHome := shortRoot(t)
	root := filepath.Join(fakeHome, "r")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	projectDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if external {
		dir := filepath.Join(root, "harnesses", harness)
		pkg := filepath.Join(dir, "1.19.6", "node_modules")
		native := localagent.NativeHarnessPackage()
		write := func(p, s string) {
			if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(s), 0700); err != nil {
				t.Fatal(err)
			}
		}
		write(filepath.Join(dir, "current"), "1.19.6")
		const input = `#!/bin/sh
case "$(cat)" in
  *"Второй вопрос"*) answer="Продолжаю диалог!" ;;
  *"Привет"*) answer="Привет! Я работаю." ;;
  *) exit 2 ;;
esac
`
		if harness == "qwen-code" {
			node, npm := localagent.PrivateNodePaths(filepath.Join(root, "harnesses"))
			write(filepath.Join(pkg, "@qwen-code", "qwen-code", "package.json"), `{"name":"@qwen-code/qwen-code","version":"1.19.6","bin":"cli.js"}`)
			write(filepath.Join(pkg, "@qwen-code", "qwen-code", "cli.js"), "// fixture")
			write(npm, "// fixture")
			write(node, input+`printf '{"type":"result","subtype":"success","result":"%s"}\n' "$answer"
`)
		} else {
			write(filepath.Join(pkg, "opencode-ai", "package.json"), `{"name":"opencode-ai","version":"1.19.6","bin":{"opencode":"bin/opencode.exe"}}`)
			write(filepath.Join(pkg, native, "package.json"), fmt.Sprintf(`{"name":"%s","version":"1.19.6"}`, native))
			write(filepath.Join(pkg, native, "bin", "opencode"), input+`printf '{"type":"text","part":{"text":"%s"}}\n' "$answer"
echo '{"type":"step_finish","part":{"reason":"stop"}}'
`)
		}
	}
	if eval, err := filepath.EvalSymlinks(projectDir); err == nil {
		projectDir = eval
	}

	var daemonLog strings.Builder
	var daemonLogMu sync.Mutex
	logWriter := &lockedWriter{mu: &daemonLogMu, b: &daemonLog}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	daemon := exec.CommandContext(ctx, binPath, "--root", root, "serve", "--allow-model-calls", "--allow-tasks")
	daemon.Env = append(os.Environ(), "HOME="+fakeHome)
	daemon.Stdout = logWriter
	daemon.Stderr = logWriter
	if err := daemon.Start(); err != nil {
		t.Fatalf("start kotel serve: %v", err)
	}
	defer func() {
		_, _ = control.Call(root, control.Request{Cmd: "shutdown"})
		cancel()
		_ = daemon.Wait()
	}()

	// Wait for control socket and project storage to come up.
	deadline := time.Now().Add(15 * time.Second)
	for {
		if resp, err := control.Call(root, control.Request{Cmd: "status"}); err == nil && resp.OK && resp.Status != nil && resp.Status.ProjectStorage == "active" {
			break
		}
		if time.Now().After(deadline) {
			daemonLogMu.Lock()
			out := daemonLog.String()
			daemonLogMu.Unlock()
			t.Fatalf("kotel serve did not become ready; output:\n%s", out)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Create project, save local endpoint + agent through the real supervisor control API.
	if resp, err := control.Call(root, control.Request{Cmd: "project-create", Alias: "Demo", Workspace: projectDir}); err != nil || !resp.OK {
		t.Fatalf("project-create: err=%v resp=%+v", err, resp)
	}
	epRaw := json.RawMessage(fmt.Sprintf(`{
		"id":"ep-qwen3",
		"name":"Qwen3 Local",
		"mode":"remote",
		"base_url":%q,
		"model":"Qwen3-4B-Q4_K_M",
		"engine":"llama.cpp",
		"context_window":32768
	}`, srv.URL+"/v1"))
	if resp, err := control.Call(root, control.Request{Cmd: "local-endpoint-save", Payload: epRaw}); err != nil || !resp.OK {
		t.Fatalf("local-endpoint-save: err=%v resp=%+v", err, resp)
	}
	agRaw := json.RawMessage(`{"id":"la-qwen3","name":"Qwen-3","endpoint_id":"ep-qwen3","effort":"high"}`)
	access := ""
	if external {
		access = "full"
		agRaw = json.RawMessage(fmt.Sprintf(`{"id":"la-qwen3","name":"Qwen-3","endpoint_id":"ep-qwen3","effort":"high","harness":"%s"}`, harness))
	}
	if resp, err := control.Call(root, control.Request{Cmd: "local-agent-save", Payload: agRaw}); err != nil || !resp.OK {
		t.Fatalf("local-agent-save: err=%v resp=%+v", err, resp)
	}

	// Start an owner chat task using the exact selector format chosen in the UI.
	startResp, err := control.Call(root, control.Request{
		Cmd: "task-owner-start", Access: access,
		Project:      "Demo",
		Provider:     "local",
		Model:        "la-qwen3[effort=high]",
		Confirmation: "op-e2e-1",
		Text:         "Привет",
	})
	if err != nil || !startResp.OK {
		t.Fatalf("task-owner-start: err=%v resp=%+v", err, startResp)
	}
	var taskID string
	_ = json.Unmarshal(startResp.Overview, &taskID)
	if taskID == "" {
		t.Fatalf("missing task id in %s", string(startResp.Overview))
	}

	store, err := core.Open(filepath.Join(root, "queue.sqlite"))
	if err != nil {
		t.Fatalf("core.Open: %v", err)
	}
	defer store.Close()

	waitDone := func(wantTurn int32, wantReply string) core.Task {
		t.Helper()
		dl := time.Now().Add(15 * time.Second)
		for time.Now().Before(dl) {
			tk, err := store.TaskByID(taskID)
			if err == nil && (tk.State == "failed" || tk.State == "blocked" || tk.State == "interrupted") {
				t.Fatalf("task ended in state %q (reason=%q)", tk.State, tk.FailureReason)
			}
			if err == nil && tk.State == "done" && (external || turnCount.Load() >= wantTurn) {
				events, _, _ := store.TaskEvents("Demo", core.AudienceOwner, 0, 100)
				var joined strings.Builder
				for _, ev := range events {
					if ev.TaskID == taskID {
						joined.WriteString(ev.Text)
						joined.WriteByte('\n')
					}
				}
				if external && !strings.Contains(joined.String(), wantReply) && wantTurn == 2 {
					time.Sleep(50 * time.Millisecond)
					continue
				}
				if !strings.Contains(joined.String(), wantReply) {
					t.Fatalf("task events=%q, want substring %q", joined.String(), wantReply)
				}
				if external {
					if turnCount.Load() != 0 {
						t.Fatal("external worker fell back to built-in client")
					}
					return tk
				}
				feed, err := store.TaskFeed(taskID)
				if err != nil {
					t.Fatal(err)
				}
				tel, window := feed.Task.Telemetry, feed.Task.ContextWindow
				if tel == nil || tel.TokensPerSec != 87.5 || tel.CacheHitPercent != 50 || tel.Breakdown == nil || window == nil || window.UsedTokens != 132 || window.CapacityTokens != 32768 {
					t.Fatalf("missing local telemetry on turn %d: %+v %+v", wantTurn, tel, window)
				}
				return tk
			}
			time.Sleep(100 * time.Millisecond)
		}
		tk, _ := store.TaskByID(taskID)
		t.Fatalf("timed out waiting for task %s (state=%q reason=%q calls=%d)", taskID, tk.State, tk.FailureReason, turnCount.Load())
		return core.Task{}
	}

	tk1 := waitDone(1, "Привет! Я работаю.")
	if tk1.SessionID == "" {
		t.Fatalf("expected bound SessionID after turn 1, got empty")
	}

	// Continue the same owner chat (tests --resume + session identity match).
	if resp, err := control.Call(root, control.Request{
		Cmd:          "task-owner-note",
		MessageID:    taskID,
		Confirmation: "op-e2e-2",
		Text:         "Второй вопрос",
	}); err != nil || !resp.OK {
		t.Fatalf("task-owner-note: err=%v resp=%+v", err, resp)
	}
	if tk2 := waitDone(2, "Продолжаю диалог!"); tk2.SessionID != tk1.SessionID {
		t.Fatal("session changed on resume")
	}

	if !external {
		// Exercise the actual supervisor, worker and store while inference stalls.
		if err := store.AddOwnerNote(taskID, "op-e2e-3", "Look at the current files"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-stalled:
		case <-time.After(15 * time.Second):
			t.Fatal("worker did not reach the third turn")
		}
		if err := store.AddOwnerNote(taskID, "op-correction", correction); err != nil {
			t.Fatal(err)
		}
		feed, err := store.TaskFeed(taskID)
		if err != nil {
			t.Fatal(err)
		}
		var id string
		for _, item := range feed.Items {
			if item.Text == correction && item.SteerableNote {
				id = item.NoteID
			}
		}
		if id == "" {
			t.Fatal("worker did not offer send now")
		}
		if err := store.SteerOwnerNote(taskID, id); err != nil {
			t.Fatal(err)
		}
		if tk := waitDone(4, "Received the correction"); tk.SessionID != tk1.SessionID || turnCount.Load() != 4 {
			t.Fatal("correction changed session or caused extra requests")
		}
	}

	seenMu.Lock()
	modelsCopy := append([]string(nil), seenModels...)
	seenMu.Unlock()
	for i, m := range modelsCopy {
		if m != "Qwen3-4B-Q4_K_M" {
			t.Fatalf("turn %d sent model %q to OpenAI server, want Qwen3-4B-Q4_K_M", i+1, m)
		}
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *strings.Builder
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}
