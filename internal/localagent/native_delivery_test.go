package localagent

import (
	"context"
	"encoding/json"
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

func TestNativeRefusalCategories(t *testing.T) {
	for _, tc := range []struct {
		status        int
		message, want string
	}{
		{403, "Сессия агента недоступна", "не нашёл сессию"},
		{409, "Сессия завершена", "уже завершена"},
		{409, "Неожиданный ответ инструмента", "порядок сообщений"},
		{403, "private", "отклонил"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": tc.message, "detail": "private"}})
		}))
		_, err := nativeExchange(t.Context(), EndpointConfig{BaseURL: srv.URL, APIKey: "private"}, NativeExchange{})
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
			t.Error(tc.status, err)
		}
	}
}

func TestNativeLongFollowupAndImages(t *testing.T) {
	var starts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q NativeExchange
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			t.Error("bad request")
			return
		}
		if q.Stop {
			fmt.Fprint(w, "{}")
			return
		}
		if q.Recover {
			if q.Brief != "" || q.Sequence != 1 || q.ResultID != "" {
				t.Error("replayed launch")
			}
			json.NewEncoder(w).Encode(NativeReply{Sequence: 1, Final: "done\nKOTEL_IMAGES [\"one.png\",\"two.png\",\"three.png\",\"four.png\"]"})
			return
		}
		starts.Add(1)
		if !strings.Contains(q.Brief[:min(6000, len(q.Brief))], "latest note") || !strings.Contains(q.Brief, "KOTEL_IMAGES") || !strings.Contains(q.Brief, "old context") {
			t.Error("lost context or note")
		}
		w.Header().Set(ModelGatewayHeader, "transport")
		w.WriteHeader(502)
	}))
	defer srv.Close()
	sink := &fakeSink{taskText: fmt.Sprintf(`{"task":"%s","run":2,"owner_notes":"latest note"}`, strings.Repeat("x", 23000))}
	j, err := OpenJournal(filepath.Join(t.TempDir(), "test.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	opts := RunOptions{Sink: sink, Workspace: t.TempDir(), Snapshot: TaskSnapshot{Endpoint: EndpointConfig{BaseURL: srv.URL, APIKey: "private"}}}
	_, err = runNativeWorkspace(t.Context(), opts, j, []Message{{Role: "user", Content: "old context"}}, "test", "model", func(Event) {})
	if err != nil || starts.Load() != 1 || sink.reported != "done" || len(sink.images) != 4 {
		t.Fatal(err, starts.Load(), sink.reported, sink.images)
	}
}

func TestDiffWaitAndCancellation(t *testing.T) {
	for _, cmd := range []string{"cm diff a", "cm diff Assets/Sample.cs", `powershell -NoProfile -Command "Write-Host 'compare'; cm diff Assets/First.cs; cm diff Assets/Second.cs"`, "cd dir && cm diff cs:1", `"C:\Program Files\cm.exe" diff file`, "for %f in (a) do cm diff %f"} {
		if !interactiveDiff.MatchString(cmd) {
			t.Error(cmd)
		}
	}
	if interactiveDiff.MatchString("scm diff a") || interactiveDiff.MatchString("echo cm diff") {
		t.Fatal("unrelated command")
	}
	if runtime.GOOS == "windows" {
		t.Skip("POSIX sleep fixture")
	}
	in := commandInput{Command: "cm diff file"}
	if in.interactiveTimeout(time.Hour) != time.Minute || in.interactiveTimeout(3*time.Second) != 3*time.Second || (commandInput{Command: "sleep 90"}).interactiveTimeout(time.Hour) != time.Hour {
		t.Fatal("wrong inherited timeout")
	}
	in.TimeoutSeconds = 120
	if in.interactiveTimeout(2*time.Minute) != 2*time.Minute {
		t.Fatal("explicit timeout changed")
	}
	for _, paired := range []bool{false, true} {
		box := NewToolbox(t.TempDir(), false, true, false, nil, time.Hour)
		box.splitWorkspace = paired
		box.onProgress = func(string) {}
		sub, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		result := box.execRunCommand(sub, `{"command":"cm() { sleep 10; }; cm diff file"}`)
		if !result.IsError || result.Detail != "local:stopped" {
			t.Fatal(result)
		}
		result = box.execRunCommand(t.Context(), `{"command":"cm() { sleep 10; }; cm diff file","timeout_seconds":1}`)
		if !result.IsError || result.Detail != "local:command_timeout:1" || !strings.Contains(result.Output, "cm cat") {
			t.Fatal(result)
		}
		result = box.execRunCommand(t.Context(), `{"command":"cm() { echo ok; }; cm diff file"}`)
		if result.IsError || strings.TrimSpace(result.Output) != "ok" {
			t.Fatal(result)
		}
	}
}

// A lookup can overtake a submitted tool result after the broker drops
// its connection. The first cache miss is not proof of non-delivery.
func TestNativeLookupBeforeToolResult(t *testing.T) {
	for _, message := range []string{"Ответ агента недоступен", "Сессия завершена", "Доступ к агенту закрыт"} {
		t.Run(message, func(t *testing.T) {
			var writes, lookups atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req NativeExchange
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.Session != "fixture" || req.Sequence != 3 {
					t.Error("wrong request")
					return
				}
				if !req.Recover {
					writes.Add(1)
					if req.ResultID != "tool" || req.Output != "done" {
						t.Error("missing tool result")
					}
					w.Header().Set(ModelGatewayHeader, "transport")
					w.Header().Set(ModelGatewayReasonHeader, "interrupted")
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				if req.ResultID != "" || req.Output != "" || req.Brief != "" || req.Stop {
					t.Error("lookup repeated work")
				}
				if lookups.Add(1) == 1 {
					status := http.StatusConflict
					if message == "Доступ к агенту закрыт" {
						status = http.StatusForbidden
					}
					w.WriteHeader(status)
					fmt.Fprintf(w, `{"error":{"message":%q}}`, message)
					return
				}
				json.NewEncoder(w).Encode(NativeReply{Sequence: 3, Final: "received"})
			}))
			defer srv.Close()
			reply, err := nativeTurn(t.Context(), EndpointConfig{BaseURL: srv.URL, APIKey: "private"}, NativeExchange{Session: "fixture", Sequence: 3, ResultID: "tool", Output: "done"})
			if writes.Load() != 1 {
				t.Fatal("resubmitted a tool result")
			}
			if message == "Ответ агента недоступен" {
				if err != nil || reply.Final != "received" || lookups.Load() != 2 {
					t.Fatal("lost late reply", err)
				}
			} else if err == nil || lookups.Load() != 1 {
				t.Fatal("ignored explicit refusal", err)
			}
		})
	}
}

func TestNativeUnattendedCommands(t *testing.T) {
	for _, tc := range []struct {
		command, stdin string
		want           time.Duration
	}{
		{"cm undo README && cm update", "", 5 * time.Minute},
		{"export PATH=/bin\ncm log -l 5 || cm find changeset", "", 5 * time.Minute},
		{"python -c \"subprocess.run(['cm', 'diff', f])\"", "", time.Minute},
		{"python -", "subprocess.check_output([\n\"cm.exe\",\n\"diff\", name])", time.Minute},
		{"python -", "subprocess.run(['scm', 'diff', name])", time.Hour},
		{"echo cm log && build", "", time.Hour},
		{"build", "cm diff documentation", time.Hour},
		{"python -B -", "subprocess.run(['cm', 'update'])", 5 * time.Minute},
		{"cm cat foo", "", time.Hour},
		{"build", "", time.Hour},
	} {
		in := commandInput{Command: tc.command, Stdin: tc.stdin}
		if got := in.workspaceTimeout(NativeCommandLimit, true); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.command, got, tc.want)
		}
		if got := in.workspaceTimeout(10*time.Second, true); got != 10*time.Second {
			t.Error("raised a tighter limit")
		}
		in.TimeoutSeconds = 3600
		if got := in.workspaceTimeout(time.Hour, true); got != time.Hour {
			t.Error("changed an explicit timeout")
		}
	}
	if got := (commandInput{Command: "cm update"}).workspaceTimeout(time.Hour, false); got != time.Hour {
		t.Error("changed a local command")
	}
}

func TestNativeCommandTimeoutThenRefusal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	var launches, uploads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q NativeExchange
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		switch {
		case q.Stop:
			fmt.Fprint(w, "{}")
		case q.Sequence == 1 && q.Brief != "":
			launches.Add(1)
			json.NewEncoder(w).Encode(NativeReply{Sequence: 1, Call: &ToolCall{ID: "first", Type: "function", Function: ToolFunction{Name: "run_command", Arguments: `{"command":"sleep 10","timeout_seconds":1}`}}})
		case q.Sequence == 2 && q.ResultID == "first" && q.Failed && strings.Contains(q.Output, "timed out"):
			uploads.Add(1)
			http.Error(w, "private details", 403)
		default:
			t.Error("unexpected request")
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	j, err := OpenJournal(filepath.Join(t.TempDir(), "test.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	opts := RunOptions{InitialUser: "task", FullAccess: true, Workspace: t.TempDir(), Snapshot: TaskSnapshot{Endpoint: EndpointConfig{BaseURL: srv.URL, APIKey: "private"}}}
	_, err = runNativeWorkspace(t.Context(), opts, j, nil, "test", "model", func(Event) {})
	if err == nil || !strings.Contains(err.Error(), "команды (1 с)") || !strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), "private") || launches.Load() != 1 || uploads.Load() != 1 {
		t.Fatal(err, launches.Load(), uploads.Load())
	}
}

func TestRunCommandIncompleteOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX inherited pipe fixture")
	}
	box := NewToolbox(t.TempDir(), false, true, false, nil, 10*time.Second)
	// The shell exits successfully. Its bounded child keeps stdout open
	// past the pipe grace period, so the complete check is unconfirmed.
	if err := os.WriteFile(filepath.Join(box.Workspace, "go"), []byte("#!/bin/sh\n/bin/sleep 5 &\n"), 0700); err != nil {
		t.Fatal(err)
	}
	args := `{"command":"./go test ./..."}`
	result := box.execRunCommand(t.Context(), args)
	if !result.commandExitUnknown() || !strings.Contains(result.Output, "output did not close") {
		t.Fatalf("incomplete command looked like a confirmed shell exit: %+v", result)
	}
	reviewer := newReviewTracker(RunOptions{}, ProfileForEffort("medium", 0, 0))
	reviewer.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{})
	reviewer.ObserveTool("run_command", args, result)
	reviewer.ObserveTool("run_command", `{"command":"go build ./..."}`, ToolOutcome{Detail: "local:exec:0"})
	if _, unresolved := reviewer.NeedsVerification(); !unresolved {
		t.Fatal("a different successful check hid the interrupted test")
	}
}
