package broker

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/journal"
)

func TestModelTimingStages(t *testing.T) {
	dir := t.TempDir()
	journal.Open(dir)
	defer journal.Close()
	job := ModelProxyJob{Method: "POST", Subpath: "/v1/chat/completions", RequestID: "private-id", EndpointID: "private-route", Body: []byte("private-text")}
	start := time.Now().Add(-20 * time.Second)
	first := start.Add(2 * time.Second)
	second := first.Add(14 * time.Second)
	job.LogModelHostTiming(start, first, second, false)
	job.logBrokerTiming(start, first, time.Time{}, true)
	job.logBrokerTiming(start, time.Time{}, time.Time{}, true)
	job.LogModelHostTiming(start, first, time.Time{}, true)
	now := time.Now()
	job.LogModelHostTiming(now, now, now, false)
	job.logBrokerTiming(now, now, now, false)
	job.Subpath = "/verify"
	job.LogModelHostTiming(start, first, second, true)
	job.logBrokerTiming(start, first, second, true)
	data, err := os.ReadFile(filepath.Join(dir, journal.File))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 4 || strings.Contains(string(data), "private") {
		t.Fatal(string(data))
	}
	for i, want := range []string{"host prepare_ms=2000 headers_ms=14000 relay_ms=", "broker queue_ms=2000 attach_ms=-1 stream_ms=-1", "broker queue_ms=-1 attach_ms=-1 stream_ms=-1", "host prepare_ms=2000 headers_ms=-1 relay_ms=-1"} {
		if !strings.Contains(lines[i], want) || strings.Fields(lines[i])[2] != strings.Fields(lines[0])[2] || !strings.Contains(lines[i], "total_ms=") {
			t.Fatal(lines[i])
		}
	}
}

func TestModelTimingCancelledAfterDispatch(t *testing.T) {
	dir := t.TempDir()
	journal.Open(dir)
	defer journal.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	hub := newModelProxyHub()
	done := make(chan struct{})
	go func() {
		defer close(done)
		hub.serveRequest(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "POST", "/", nil), "private-host", ModelProxyJob{Method: "POST", Subpath: "/responses", RequestID: "private-id"})
	}()
	if _, ok := hub.waitForJob(ctx, "private-host"); !ok {
		t.Fatal("no dispatch")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not stop")
	}
	data, err := os.ReadFile(filepath.Join(dir, journal.File))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") || strings.Contains(string(data), "queue_ms=-1") || !strings.Contains(string(data), "attach_ms=-1 stream_ms=-1") || hub.QueueDepth("private-host", "") != 0 {
		t.Fatal(string(data))
	}
}
