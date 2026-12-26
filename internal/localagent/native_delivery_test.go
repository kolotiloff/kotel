package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
