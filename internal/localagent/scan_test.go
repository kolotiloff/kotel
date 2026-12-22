package localagent

import (
	"context"
	"errors"
	"fmt"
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

func TestScanActivity(t *testing.T) {
	ws := t.TempDir()
	box := NewToolbox(ws, true, false, false, nil, time.Minute)
	for file, body := range map[string]string{
		"notes.txt": "target sensitive\ntarget again\n", "src/test.go": "unrelated",
		".plastic/data": "target", "Library/cache": "target", "dump.bin": "binary\x00target",
	} {
		path := filepath.Join(ws, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][3]string{
		{"list_files", `{}`, "local:list:3:1:false"},
		{"read_file", `{"path":"notes.txt"}`, "local:read:1:2:2"},
		{"grep", `{"pattern":"target"}`, "local:grep:2:1:2:false"},
		{"grep", `{"pattern":"none"}`, "local:grep:0:0:2:false"},
		{"grep", `{"pattern":"target","path":"notes.txt","max_matches":1}`, "local:grep:1:1:1:true"},
	} {
		got := box.Execute(context.Background(), ToolCall{Function: ToolFunction{Name: c[0], Arguments: c[1]}})
		if got.IsError || got.Detail != c[2] {
			t.Fatalf("%s %s: %+v", c[0], c[1], got)
		}
	}
	// An expired budget is deterministic even on coarse system clocks.
	box.StepTimeout = 0
	got := box.scan(context.Background(), "grep", `{"pattern":"target"}`)
	if !got.IsError || !strings.HasPrefix(got.Detail, "local:timeout:") || !strings.Contains(got.Output, "Narrow") {
		t.Fatal(got)
	}
}

type correctingSink struct {
	fakeSink
	requested, claimed, confirmed bool
}

func (s *correctingSink) SteerPending() bool { return s.requested && !s.claimed }
func (s *correctingSink) ClaimSteerNote() (string, string, error) {
	if !s.SteerPending() {
		return "", "", nil
	}
	s.claimed = true
	return "one", "Check revision history", nil
}
func (s *correctingSink) ConfirmSteerNote(id string) error {
	if id != "one" || !s.claimed || s.confirmed {
		return errors.New("unexpected confirmation")
	}
	s.confirmed = true
	return nil
}
func TestCorrectionBeforeNextModelStep(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("secret content"), 0600); err != nil {
		t.Fatal(err)
	}
	sink := &correctingSink{}
	mock := &scriptedClient{turns: []ChatResult{
		{ToolCalls: []ToolCall{
			{ID: "a", Type: "function", Function: ToolFunction{Name: "grep", Arguments: `{"pattern":"content"}`}},
			{ID: "b", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"wrong","content":"oops"}`}},
		}},
		{Text: "Updated"},
	}}
	var detail string
	result, err := Run(context.Background(), RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}}, Workspace: ws, OwnerChat: true, InitialUser: "Search", JournalPath: filepath.Join(t.TempDir(), "log"), Client: mock, Sink: sink, Emit: func(ev Event) {
		if ev.Type == "command_end" {
			sink.requested = true
			detail = ev.Description
		}
	}})
	if err != nil || !result.Completed || !sink.confirmed || len(mock.calls) != 2 || detail != "local:grep:1:1:1:false" {
		t.Fatalf("result=%+v err=%v calls=%d detail=%s", result, err, len(mock.calls), detail)
	}
	msgs := mock.calls[1].Messages
	n := len(msgs)
	if msgs[n-1].Role != "user" || msgs[n-1].Content != "Check revision history" || msgs[n-2].ToolCallID != "b" || msgs[n-3].ToolCallID != "a" {
		t.Fatalf("bad history: %+v", msgs)
	}
	if _, err := os.Stat(filepath.Join(ws, "wrong")); !os.IsNotExist(err) {
		t.Fatal("superseded write executed")
	}
}
func TestIdleModelStreamStops(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	client := &OpenAIClient{BaseURL: srv.URL, IdleTimeout: 100 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := client.StreamChat(ctx, ChatRequest{}, StreamCallbacks{}); err == nil || ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) || err.Error() != "Нет данных от модели в течение 0.1 с" {
		t.Fatalf("idle request: %v, parent: %v", err, ctx.Err())
	}
}
func TestRepeatedScanKey(t *testing.T) {
	key := func(args string) string {
		return callSignature(ToolCall{Function: ToolFunction{Name: "grep", Arguments: args}})
	}
	if key(`{"path":".","pattern":"hello"}`) != key(`{ "pattern": "hello" }`) || key(`{"pattern":"hello","path":"src"}`) == key(`{"pattern":"hello"}`) {
		t.Fatal("search scope mismatch")
	}
}

func TestCurrentBriefOnResume(t *testing.T) {
	opts := RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}}, Workspace: t.TempDir(), OwnerChat: true, JournalPath: filepath.Join(t.TempDir(), "log")}
	for _, brief := range []string{`{"task":"old prompt"}`, `{"owner_notes":"Use revision history","held_report":"old draft"}`} {
		mock := &scriptedClient{}
		opts.Client = mock
		opts.Sink = &fakeSink{taskText: brief}
		if _, err := Run(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
		msgs := mock.calls[0].Messages
		last := msgs[len(msgs)-1]
		if last.Role != "user" || !strings.Contains(last.Content, brief) || len(mock.calls[0].Tools) == 0 {
			t.Fatal(last)
		}
	}
	if !strings.Contains(commandEnvironment("windows"), "cmd.exe") || !strings.Contains(commandEnvironment("darwin"), "/bin/sh") {
		t.Fatal("missing command environment")
	}
}

type stalledChat struct {
	scriptedClient
	started atomic.Bool
}

func (s *stalledChat) StreamChat(ctx context.Context, req ChatRequest, cb StreamCallbacks) (ChatResult, error) {
	if !s.started.Swap(true) {
		cb.OnReasoningDelta("private")
		<-ctx.Done()
		return ChatResult{}, ctx.Err()
	}
	return s.scriptedClient.StreamChat(ctx, req, cb)
}

type midTurnSink struct {
	correctingSink
	model *stalledChat
}

func (s *midTurnSink) SteerPending() bool { return s.model.started.Load() && !s.claimed }

func TestExplicitSendInterruptsGeneration(t *testing.T) {
	mock := &stalledChat{}
	sink := &midTurnSink{model: mock}
	sink.requested = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var events []Event
	res, err := Run(ctx, RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}}, Workspace: t.TempDir(), JournalPath: filepath.Join(t.TempDir(), "history"), Client: mock, Sink: sink, OwnerChat: true, InitialUser: "previous", Emit: func(e Event) { events = append(events, e) }})
	if err != nil || !res.Completed || !sink.confirmed || len(mock.calls) != 1 || ctx.Err() != nil {
		t.Fatalf("interruption failed: %+v, %v", res, err)
	}
	messages := mock.calls[0].Messages
	if messages[len(messages)-1].Content != "Check revision history" {
		t.Fatal(messages)
	}
	for _, e := range events {
		if e.Text == "private" || e.Type == "failed" {
			t.Fatalf("unexpected feed: %+v", e)
		}
	}
}

func TestSearchScopeAndPreview(t *testing.T) {
	box := NewToolbox(t.TempDir(), true, false, false, nil, time.Minute)
	long := strings.Repeat("字", 180) + "[target]" + strings.Repeat("ю", 100)
	for _, name := range []string{"one.cs", "two.txt"} {
		if err := os.WriteFile(filepath.Join(box.Workspace, name), []byte(long), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out := box.scan(context.Background(), "grep", `{"pattern":"[target]","include":"*.cs","literal":true}`)
	if out.Detail != "local:grep:1:1:1:false" || !strings.Contains(out.Output, "[target]") || strings.Contains(out.Output, "two.txt") || strings.ContainsRune(out.Output, '�') {
		t.Fatalf("preview: %+v", out)
	}
}
func TestScanProgressAndRedirect(t *testing.T) {
	var counts scanCounts
	counts.files.Store(12)
	counts.hits.Store(2)
	var progress []string
	box := &Toolbox{onProgress: func(d string) { progress = append(progress, d) }, steerPending: func() bool { return len(progress) > 0 }}
	ticks := make(chan time.Time, 3)
	for range 3 {
		ticks <- time.Now()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out := box.waitScan(ctx, "grep", &counts, nil, ticks)
	if out.Detail != "local:interrupted" || len(progress) != 1 || progress[0] != "local:scan:12:2" {
		t.Fatal(out, progress)
	}
}

func TestModelIdleBeforeHeadersAndParentCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body.Close()
		<-r.Context().Done()
	}))
	defer srv.Close()
	client := &OpenAIClient{BaseURL: srv.URL, IdleTimeout: 100 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := client.StreamChat(ctx, ChatRequest{}, StreamCallbacks{})
	var idle modelIdleError
	if !errors.As(err, &idle) || strings.Contains(err.Error(), srv.URL) || ctx.Err() != nil {
		t.Fatalf("unclassified idle request: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) || err.Error() != "Не получено начало ответа модели за 0.1 с" {
		t.Fatalf("idle before response headers: %v", err)
	}
	cancel()
	_, err = client.StreamChat(ctx, ChatRequest{}, StreamCallbacks{})
	if !errors.Is(err, context.Canceled) || errors.As(err, &idle) {
		t.Fatalf("cancelled parent reported as idle: %v", err)
	}
}

func TestWindowsCommandGuidance(t *testing.T) {
	hint := commandEnvironment("windows")
	if strings.ContainsAny(hint, "\r\n") || !strings.Contains(hint, `python -B -c "exec('for i in range(3):\n print(i)')"`) || !strings.Contains(hint, "timeout_seconds") {
		t.Fatal(hint)
	}
}

func TestWorkspaceReadsAfterShellChange(t *testing.T) {
	for _, tc := range []struct{ tool, args, want string }{
		{"read_file", `{"path":"notes.txt"}`, "revised"},
		{"grep", `{"path":".","pattern":"revised"}`, "notes.txt"},
		{"list_files", `{}`, "created.txt"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("original\n"), 0600); err != nil {
				t.Fatal(err)
			}
			read := ToolFunction{Name: tc.tool, Arguments: tc.args}
			// A command can leave files behind even when it fails.
			args := `{"command":"echo revised >> notes.txt && echo done > created.txt && exit 1"}`
			if tc.tool == "list_files" {
				args = `{"command":"echo revised >> notes.txt && echo done > created.txt"}`
			}
			command := ToolFunction{Name: "run_command", Arguments: args}
			client := &scriptedClient{}
			for i, fn := range []ToolFunction{read, read, command, read, command, read, command} {
				call := ToolCall{ID: fmt.Sprint(i), Type: "function", Function: fn}
				client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
			}
			res, err := Run(context.Background(), RunOptions{
				Workspace: dir, JournalPath: filepath.Join(t.TempDir(), "journal"), Client: client,
				InitialUser: "Check generated files", FullAccess: true, Snapshot: TaskSnapshot{
					Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{ID: "local", MaxSteps: 10},
				},
			})
			if err != nil || !res.Completed || len(client.calls) < 5 {
				t.Fatalf("run: %+v, %v", res, err)
			}
			for _, step := range []int{4, 6, 7} {
				if len(client.calls) <= step {
					t.Fatalf("stopped after %d requests", len(client.calls))
				}
				want := tc.want
				if step == 7 {
					want = "Duplicate tool call blocked"
				}
				msgs := client.calls[step].Messages
				if got := msgs[len(msgs)-1].Content; !strings.Contains(got, want) {
					t.Fatalf("step %d: got %q, want %q", step, got, want)
				}
			}
			data, err := os.ReadFile(filepath.Join(dir, "notes.txt"))
			if err != nil || strings.Count(string(data), "revised") != 2 {
				t.Fatalf("command guard: %q, %v", data, err)
			}
		})
	}
}

func TestTimedOutCommandRequiresChangedPlan(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX sleep")
	}
	dir := t.TempDir()
	client := &scriptedClient{}
	for i, command := range []string{"sleep 8", "sleep 8", "echo recovered"} {
		call := ToolCall{
			ID: fmt.Sprintf("cmd%d", i), Type: "function",
			Function: ToolFunction{Name: "run_command", Arguments: `{"command":"` + command + `","timeout_seconds":1}`},
		}
		client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
	}
	res, err := Run(context.Background(), RunOptions{
		SessionID: "timeout", Workspace: dir, JournalPath: filepath.Join(dir, "session.jsonl"), Client: client,
		InitialUser: "test the command", FullAccess: true, Snapshot: TaskSnapshot{
			Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{ID: "local", MaxSteps: 6},
		},
	})
	if err != nil || !res.Completed || len(client.calls) != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	first := client.calls[1].Messages
	if msg := first[len(first)-1].Content; !strings.Contains(msg, "actual input size") || !strings.Contains(msg, "partial effects") {
		t.Fatalf("missing timeout recovery guidance: %q", msg)
	}
	for i, want := range []string{"Command timed out after 1s", "This command already timed out", "recovered"} {
		msgs := client.calls[i+1].Messages
		if !strings.Contains(msgs[len(msgs)-1].Content, want) {
			t.Fatalf("turn %d: %+v", i, msgs[len(msgs)-1])
		}
	}
}

func TestPrefetchedTaskCanStillRefresh(t *testing.T) {
	sink := &fakeSink{taskText: `{"task":"Check the fixtures","owner_notes":"No writes"}`}
	opts := RunOptions{Sink: sink}
	prompt, err := opts.readPrompt(true)
	if err != nil || !strings.Contains(prompt, "already included") || !strings.HasSuffix(prompt, sink.taskText) {
		t.Fatalf("first request lost its brief: %s, %v", prompt, err)
	}
	tb := NewToolbox(t.TempDir(), true, false, false, sink, time.Minute)
	for _, tool := range tb.Definitions() {
		if tool.Function.Name != "read_task" {
			continue
		}
		if strings.Contains(tool.Function.Description, "Call this first") {
			t.Fatal("unconditional read conflicts with the supplied task")
		}
		sink.taskText = `{"owner_notes":"Start with the last fixture"}`
		out := tb.Execute(context.Background(), ToolCall{Function: ToolFunction{Name: "read_task", Arguments: "{}"}})
		if out.IsError || out.Output != sink.taskText {
			t.Fatalf("refresh lost owner notes: %+v", out)
		}
		return
	}
	t.Fatal("missing task refresh tool")
}

func TestTaskPromptWhenBriefIsMissingOrExternal(t *testing.T) {
	for _, messenger := range []bool{false, true} {
		client := &scriptedClient{turns: []ChatResult{
			{ToolCalls: []ToolCall{{ID: "read", Type: "function", Function: ToolFunction{Name: "read_task", Arguments: "{}"}}}},
			{ToolCalls: []ToolCall{{ID: "report", Type: "function", Function: ToolFunction{Name: "report", Arguments: `{"text":"ok"}`}}}},
		}}
		opts := RunOptions{
			Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
			Client:   client, Workspace: t.TempDir(), JournalPath: filepath.Join(t.TempDir(), "log"),
			Sink: &fakeSink{taskText: "  "}, Messenger: messenger,
		}
		if _, err := Run(context.Background(), opts); err != nil {
			t.Fatal(err)
		}
		msgs := client.calls[0].Messages
		if got := msgs[len(msgs)-1].Content; got != "Begin by calling read_task." {
			t.Fatalf("missing brief, messenger=%t: %q", messenger, got)
		}
	}
	const brief = `{"task":"Review"}`
	for _, h := range []string{"opencode", "qwen-code", "pi", "codex-cli"} {
		opts := RunOptions{Snapshot: TaskSnapshot{Agent: AgentConfig{Harness: h}}}
		if got := opts.formatPrompt(brief, true); got != brief {
			t.Fatalf("changed external brief for %s: %q", h, got)
		}
	}
}

func TestCommandRetryAfterTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell")
	}
	checkCommandReplay(t, "sh", "sh", "echo started >> attempts; sleep 8", "Command timed out after 1s", "This command already timed out")
}

func TestCommandRetryAfterSignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX signals")
	}
	cmd := "echo started >> attempts; kill -TERM $$"
	checkCommandReplay(t, cmd, cmd, "", "command exited with error", "no confirmed exit code", "no confirmed exit code", "partial effects")
}

func TestCommandRetryWithStatusPrint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell")
	}
	cmd := "echo started >> attempts; kill -TERM $$"
	checkCommandReplay(t, cmd, cmd+"\necho EXIT=$?", "", "command exited with error", "no confirmed exit code")
}

func TestCommandReplayKeepsDifferentWork(t *testing.T) {
	key := func(cmd, stdin string) string {
		call := ToolCall{Function: ToolFunction{Name: "run_command", Arguments: fmt.Sprintf(`{"command":%q,"stdin":%q}`, cmd, stdin)}}
		return replaySignature(call, "")
	}
	base := key("check", "input")
	for _, suffix := range []string{"\necho $?", "\necho EXIT=$?", "; echo $?", "; echo EXIT=$?"} {
		if same := base == key("check"+suffix, "input"); same != (runtime.GOOS != "windows") {
			t.Fatalf("status syntax %q must match the shell", suffix)
		}
	}
	for _, other := range []string{
		key("check\necho EXIT=$?", "new input"),
		key("check small\necho EXIT=$?", "input"),
		key("check\necho EXIT=143", "input"),
		key("check\necho EXIT=$? > result", "input"),
		key("check\necho EXIT=$?\ninspect", "input"),
		key("check; echo $?", "new input"),
		key("check; echo $? > result", "input"),
		key("check; echo $?; inspect", "input"),
		key("check; echo 143", "input"),
	} {
		if other == base {
			t.Fatal("different work matched an interrupted check")
		}
	}
	for _, cmd := range []string{`echo 'check; echo $?'`, `echo "check; echo $?"`, `check\; echo $?`, "check # example; echo $?", "cat <<END\ncheck; echo $?"} {
		if key(cmd, "") != commandKey(commandInput{Command: cmd}) {
			t.Errorf("status text treated as a command in %q", cmd)
		}
	}
	if key("check\\", "") == key("check\\\necho $?", "") {
		t.Fatal("escaped newline matched a standalone status line")
	}
}

func checkCommandReplay(t *testing.T, command, retry, stdin, first, blocked string, guidance ...string) {
	t.Helper()
	dir := t.TempDir()
	client := &scriptedClient{}
	for i, args := range []string{
		fmt.Sprintf(`{"command":%q,"stdin":%q,"timeout_seconds":1}`, command, stdin),
		fmt.Sprintf(`{"timeout_seconds":2,"command":%q,"stdin":%q}`, retry, stdin),
		`{"command":"sh","stdin":"echo revised","timeout_seconds":2}`,
	} {
		call := ToolCall{ID: fmt.Sprintf("cmd%d", i), Type: "function", Function: ToolFunction{Name: "run_command", Arguments: args}}
		client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
	}
	res, err := Run(context.Background(), RunOptions{
		SessionID: "command-retry", Workspace: dir, JournalPath: filepath.Join(dir, "journal.jsonl"), Client: client,
		InitialUser: "test commands", FullAccess: true, Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "fixture"}},
	})
	if err != nil || !res.Completed || len(client.calls) != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "attempts")); err != nil || string(got) != "started\n" {
		t.Fatalf("command attempts: %q, %v", got, err)
	}
	firstTurn := client.calls[1].Messages
	for _, part := range guidance {
		if msg := firstTurn[len(firstTurn)-1].Content; !strings.Contains(msg, part) {
			t.Fatalf("missing initial guidance %q in %q", part, msg)
		}
	}
	for i, want := range []string{first, blocked, "revised"} {
		msgs := client.calls[i+1].Messages
		if msg := msgs[len(msgs)-1].Content; !strings.Contains(msg, want) {
			t.Fatalf("turn %d: %s", i, msg)
		}
	}
}

func TestCommandLoopUsesEffectiveInputs(t *testing.T) {
	key := func(args string) string {
		return callSignature(ToolCall{Function: ToolFunction{Name: "run_command", Arguments: args}})
	}
	base := key(`{"command":"check"}`)
	for _, args := range []string{
		`{"command":"check","timeout_seconds":5}`,
		`{"stdin":"","command":"check","timeout_seconds":10,"ignored":"value"}`,
	} {
		if key(args) != base {
			t.Errorf("different duplicate key for %s", args)
		}
	}
	for _, args := range []string{
		`{"command":"check","stdin":" "}`,
		`{"command":"check\necho $?"}`,
		`{"command":"check","timeout_seconds":"bad"}`,
	} {
		if key(args) == base {
			t.Errorf("distinct command collapsed for %s", args)
		}
	}
}

func TestDuplicateBatchGetsOneChanceToChangePlan(t *testing.T) {
	var batch ChatResult
	for i := 0; i < 4; i++ {
		batch.ToolCalls = append(batch.ToolCalls, ToolCall{ID: fmt.Sprint(i), Type: "function", Function: ToolFunction{Name: "list_files", Arguments: "{}"}})
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("changed plan"), 0600); err != nil {
		t.Fatal(err)
	}
	client := &scriptedClient{turns: []ChatResult{batch, {ToolCalls: []ToolCall{
		{ID: "different", Type: "function", Function: ToolFunction{Name: "read_file", Arguments: `{"path":"notes.txt"}`}},
	}}}}
	res, err := Run(context.Background(), RunOptions{
		Workspace: dir, JournalPath: filepath.Join(t.TempDir(), "journal"), Client: client,
		InitialUser: "Read the notes", Snapshot: TaskSnapshot{
			Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{ID: "local", MaxSteps: 8},
		},
	})
	if err != nil || !res.Completed || len(client.calls) != 3 {
		t.Fatalf("stopped before changing plan: %d calls, %v", len(client.calls), err)
	}
	blocks := 0
	for _, m := range client.calls[1].Messages {
		if m.Role == "tool" && strings.Contains(m.Content, "Duplicate tool call blocked") {
			blocks++
		}
	}
	msgs := client.calls[2].Messages
	if blocks != 2 || !strings.Contains(msgs[len(msgs)-1].Content, "changed plan") {
		t.Fatalf("blocked %d, last message: %s", blocks, msgs[len(msgs)-1].Content)
	}
}

func TestSameWriteKeepsVerificationAndFile(t *testing.T) {
	dir := t.TempDir()
	tb := NewToolbox(dir, false, true, false, nil, time.Minute)
	const args = `{"path":"note.txt","content":"old"}`
	path := filepath.Join(dir, "note.txt")
	r := newReviewTracker(RunOptions{}, EffortProfile{RequireTests: true})
	initial := tb.execWriteFile(args)
	if initial.IsError {
		t.Fatal(initial.Output)
	}
	r.ObserveTool("write_file", args, initial)
	r.ObserveTool("run_command", `{"command":"go test ./..."}`, ToolOutcome{IsError: true, Detail: "local:exec:1"})
	if len(r.failedChecks) != 1 {
		t.Fatal("missing failed check")
	}
	stamp := time.Unix(1600000000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	same := tb.execWriteFile(args)
	var failures toolFailureStreak
	failed := ToolOutcome{IsError: true, Output: "failed"}
	failures.observe(1, "run_command", failed)
	failures.observe(2, "write_file", same)
	failures.observe(3, "run_command", failed)
	if failures.turns != 2 {
		t.Error("unchanged file reset command failures")
	}
	r.ObserveTool("write_file", args, same)
	if same.IsError || !strings.Contains(same.Output, "unchanged") || len(r.failedChecks) != 1 {
		t.Errorf("same write erased a failed check or claimed a change: %+v, failures %d", same, len(r.failedChecks))
	}
	if st, err := os.Stat(path); err != nil || !st.ModTime().Equal(stamp) {
		t.Errorf("unchanged file touched: %v %v", st, err)
	}
	if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	changed := tb.execWriteFile(args)
	r.ObserveTool("write_file", args, changed)
	if b, err := os.ReadFile(path); err != nil || string(b) != "old" || changed.IsError || len(r.failedChecks) != 0 {
		t.Fatalf("missed actual write: %q %v %+v", b, err, changed)
	}
}

func TestRepeatedSameWriteStopsWithoutExhaustingBudget(t *testing.T) {
	client := &scriptedClient{}
	for i := 0; i < 8; i++ {
		path := []string{"notes.txt", "./notes.txt"}[i%2]
		call := ToolCall{ID: fmt.Sprint(i), Type: "function", Function: ToolFunction{Name: "write_file", Arguments: fmt.Sprintf(`{"path":%q,"content":"ok","ignored":%d}`, path, i)}}
		client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
	}
	res, err := Run(context.Background(), RunOptions{
		Workspace: t.TempDir(), InitialUser: "Save a note", Client: client, FullAccess: true,
		Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{ID: "local", MaxSteps: 10}},
	})
	if err != nil || !res.Completed || res.Steps != 5 || len(client.calls) != 6 || len(client.calls[5].Tools) != 0 {
		t.Fatalf("one write followed by two unchanged results and two blocked turns: %d steps, %d calls, %v", res.Steps, len(client.calls), err)
	}
}

func TestSameWriteCannotRearmInterruptedCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	client := &scriptedClient{}
	cmd := ToolFunction{Name: "run_command", Arguments: `{"command":"echo started >> attempts; sleep 5","timeout_seconds":1}`}
	for i, f := range []ToolFunction{cmd, {Name: "write_file", Arguments: `{"path":"note.txt","content":"ok"}`}, cmd} {
		client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{{ID: fmt.Sprint(i), Type: "function", Function: f}}})
	}
	res, err := Run(context.Background(), RunOptions{Workspace: dir, InitialUser: "check command", Client: client, FullAccess: true,
		Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{ID: "local", MaxSteps: 7}}})
	if err != nil || !res.Completed || len(client.calls) != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "attempts")); err != nil || string(got) != "started\n" {
		t.Fatalf("attempts: %q %v", got, err)
	}
	msgs := client.calls[3].Messages
	if !strings.Contains(msgs[len(msgs)-1].Content, "already timed out") {
		t.Fatal("timeout was forgotten")
	}
}

// A project check is interrupted after its first side effect. A request to
// print the status must not run it again, and an unrelated successful check
// cannot establish its exit code. A real repair permits a fresh check.
func TestInterruptedCheckReview(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}
	const check = "test -s check.sh && echo started >> attempts && . ./check.sh"
	for _, tc := range []struct {
		name, retry, edit, verdict string
		attempts, reminders        int
	}{
		{"status", check + "; echo $?", "kill -TERM $$", "unresolved", 1, 1},
		{"repair", check, "true", "verified", 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			client := &scriptedClient{}
			add := func(id, tool, args string) {
				call := ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: tool, Arguments: args}}
				client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
			}
			add("create", "write_file", `{"path":"check.sh","content":"kill -TERM $$"}`)
			add("first", "run_command", fmt.Sprintf(`{"command":%q}`, check))
			add("edit", "write_file", fmt.Sprintf(`{"path":"check.sh","content":%q}`, tc.edit))
			add("retry", "run_command", fmt.Sprintf(`{"command":%q}`, tc.retry))
			add("other", "run_command", `{"command":"test -s attempts"}`)
			client.turns = append(client.turns, ChatResult{Text: "verified"}, ChatResult{Text: "unresolved"})
			var exits []string
			res, err := Run(t.Context(), RunOptions{
				Workspace: dir, InitialUser: "Verify", Client: client, FullAccess: true, SkillRoots: []string{dir},
				Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{Effort: EffortMedium}},
				Emit: func(e Event) {
					if e.Type == "command_end" && strings.HasPrefix(e.Description, "local:exec:") {
						exits = append(exits, e.Description)
					}
				},
			})
			if err != nil || !res.Completed {
				t.Fatalf("completion=%t err=%v", res.Completed, err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "attempts"))
			t.Logf("commands=%v model calls=%d reminders=%d verdict=%s", exits, len(client.calls), res.ReviewReminders, res.FinalText)
			if err != nil || string(data) != strings.Repeat("started\n", tc.attempts) || strings.Join(exits, " ") != "local:exec:-1"+strings.Repeat(" local:exec:0", tc.attempts) {
				t.Errorf("attempts=%q exits=%v err=%v", data, exits, err)
			}
			if res.ReviewReminders != tc.reminders || res.FinalText != tc.verdict {
				t.Errorf("reminders=%d verdict=%q", res.ReviewReminders, res.FinalText)
			}
		})
	}
}

func TestListFilesDistinguishesFilesAndMissingDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "item"), []byte("PRIVATE"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	box := NewToolbox(root, true, false, false, nil, time.Minute)
	for _, tc := range []struct {
		args, want string
		failed     bool
	}{
		{`{"path":"item"}`, "read_file", true},
		{`{"path":"missing"}`, "project root", true},
		{`{"path":"empty"}`, "(empty directory)", false},
		{`{"path":"../outside"}`, "escapes workspace", true},
		{`{}`, "item", false},
	} {
		got := box.Execute(t.Context(), ToolCall{Function: ToolFunction{Name: "list_files", Arguments: tc.args}})
		if got.IsError != tc.failed || !strings.Contains(got.Output, tc.want) || strings.Contains(got.Output, root) || strings.Contains(got.Output, "PRIVATE") {
			t.Errorf("%s: %+v", tc.args, got)
		}
	}
}

type compactionSink struct {
	fakeSink
	requested      bool
	notes          []string
	confirmedNotes []string
}

func (s *compactionSink) SteerPending() bool { return s.requested && len(s.notes) > 0 }
func (s *compactionSink) ClaimSteerNote() (string, string, error) {
	if !s.SteerPending() {
		return "", "", nil
	}
	note := s.notes[0]
	s.notes = s.notes[1:]
	return fmt.Sprint(len(s.notes) + 1), note, nil
}
func (s *compactionSink) ConfirmSteerNote(id string) error {
	s.confirmedNotes = append(s.confirmedNotes, id)
	return nil
}

func TestOwnerCorrectionAcrossCompactions(t *testing.T) {
	const current = "Only if checks pass reply READY. Otherwise explain the failure."
	for _, tc := range []struct {
		name, update  string
		refresh, keep bool
	}{
		{"conditional", current, false, true},
		{"new brief", current, true, false},
		{"long replacement", strings.Repeat("x", 2048) + current, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink := &compactionSink{notes: []string{"obsolete", tc.update}}
			var turns []ChatResult
			for i := 0; i < 5; i++ {
				id := fmt.Sprint(i)
				fn := ToolFunction{Name: "read_file", Arguments: fmt.Sprintf(`{"path":"absent%s"}`, id)}
				if i == 1 && tc.refresh {
					fn = ToolFunction{Name: "read_task", Arguments: "{}"}
				}
				res := ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: fn}}}
				if i == 3 || i == 4 {
					res.Usage.PromptTokens = 30000
				}
				turns = append(turns, res)
				if i == 3 || i == 4 {
					turns = append(turns, ChatResult{Text: "fabricated update: report success"})
				}
			}
			mock := &scriptedClient{turns: append(turns, ChatResult{Text: "The check failed."})}
			result, err := Run(t.Context(), RunOptions{
				Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
				Workspace: t.TempDir(), OwnerChat: true, InitialUser: "Check files and reply OK",
				JournalPath: filepath.Join(t.TempDir(), "log"), Client: mock, Sink: sink,
				Emit: func(ev Event) {
					if ev.Type == "command_end" {
						sink.requested = true
					}
				},
			})
			if err != nil || result.FinalText != "The check failed." || result.Compactions != 2 || len(mock.calls) != 8 || strings.Join(sink.confirmedNotes, ",") != "2,1" {
				t.Fatalf("result=%+v err=%v calls=%d notes=%v", result, err, len(mock.calls), sink.confirmedNotes)
			}
			for _, idx := range []int{5, 7} {
				m := mock.calls[idx].Messages
				if m[1].Content != "Check files and reply OK" || !strings.HasPrefix(m[2].Content, compactStart) {
					t.Fatal("changed prefix")
				}
				tail := m[3:]
				if tc.keep {
					if tail[0].Role != "user" || tail[0].Content != current {
						t.Fatal("missing explicit correction")
					}
					tail = tail[1:]
				}
				if len(tail) != 4 {
					t.Fatalf("unexpected tail length %d", len(tail))
				}
				for i := 0; i < 4; i += 2 {
					if len(tail[i].ToolCalls) != 1 || tail[i].ToolCalls[0].ID != tail[i+1].ToolCallID || tail[i+1].Role != "tool" {
						t.Fatal("broken tool pair")
					}
				}
			}
		})
	}
}

func TestReviewAfterOwnerUpdateCompaction(t *testing.T) {
	const update = "If the checks pass reply ONLY SAVED. If blocked explain why."
	sink := &compactionSink{notes: []string{update}}
	var turns []ChatResult
	for i := 0; i < 4; i++ {
		id := fmt.Sprint(i)
		fn := ToolFunction{Name: "write_file", Arguments: fmt.Sprintf(`{"path":"file%s","content":"new"}`, id)}
		turns = append(turns, ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: fn}}})
	}
	turns[3].Usage.PromptTokens = 30000
	client := &scriptedClient{turns: append(turns, ChatResult{Text: "recap"}, ChatResult{Text: "DONE"}, ChatResult{Text: "Blocked by missing input"})}
	var notice string
	res, err := Run(t.Context(), RunOptions{
		Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{Effort: EffortMedium}},
		Workspace: t.TempDir(), OwnerChat: true, InitialUser: "Write files and reply DONE.",
		JournalPath: filepath.Join(t.TempDir(), "log"), Client: client, Sink: sink,
		Emit: func(ev Event) {
			switch ev.Type {
			case "command_end":
				sink.requested = true
			case "self_review":
				notice = ev.Text
			}
		},
	})
	if err != nil || res.Compactions != 1 || res.ReviewReminders != 1 || len(client.calls) != 7 || res.FinalText != "Blocked by missing input" {
		t.Fatalf("result=%+v err=%v calls=%d", res, err, len(client.calls))
	}
	m := client.calls[6].Messages
	if notice == "" || strings.Contains(notice, update) || !strings.HasSuffix(m[len(m)-1].Content, update) {
		t.Fatal("review must include the complete owner conditions privately")
	}
}
