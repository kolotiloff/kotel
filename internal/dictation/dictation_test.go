package dictation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

const weights = "fake weights"

func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader(body))}
}

func manager(t *testing.T) *Manager {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := New(t.Context(), filepath.Join(t.TempDir(), "диктовка 中文"), executable)
	t.Cleanup(m.Close)
	digest := sha256.Sum256([]byte(weights))
	for i := range m.models {
		m.models[i].size = int64(len(weights))
		m.models[i].sha256 = hex.EncodeToString(digest[:])
	}
	m.client = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || !strings.HasPrefix(req.URL.String(), weightsURL+"ggml-") || req.Body != nil {
			t.Errorf("unexpected request %v", req.URL)
		}
		return response(weights), nil
	})}
	return m
}

func action(t *testing.T, m *Manager, act, id, enabled string) {
	t.Helper()
	if err := m.Action(act, id, enabled); err != nil {
		t.Fatal(err)
	}
}

func install(t *testing.T, m *Manager, id string) {
	t.Helper()
	action(t, m, "download", id, "")
	m.workers.Wait()
	if !m.installed(m.lookup(id)) {
		t.Fatalf("download failed: %+v", m.State())
	}
}

func TestModelSettings(t *testing.T) {
	m := manager(t)
	if s := m.State(); !s.Enabled || s.Ready || !s.Supported || s.Selected != "" || len(s.Models) != 3 || s.Models[0].State != "available" {
		t.Fatal(s)
	}
	for _, test := range [][3]string{{"download", "../bad", ""}, {"select", "whisper-tiny", ""}, {"download", "ggml-base.bin", ""}, {"set-enabled", "", "yes"}, {"erase", "whisper-tiny", ""}} {
		if m.Action(test[0], test[1], test[2]) == nil {
			t.Fatal(test)
		}
	}
	install(t, m, "whisper-tiny")
	install(t, m, "whisper-small")
	if s := m.State(); !s.Ready || s.Selected != "whisper-tiny" || s.Models[0].State != "installed" {
		t.Fatal(s)
	}
	action(t, m, "select", "whisper-small", "")
	action(t, m, "set-enabled", "", "false")
	if s := m.State(); s.Enabled || s.Ready || s.Selected != "whisper-small" {
		t.Fatal(s)
	}
	if _, err := m.Transcribe(t.Context(), []byte{0, 1}, "ru"); !errors.Is(err, ErrNotReady) {
		t.Fatal(err)
	}
	m.Close()
	next := New(t.Context(), filepath.Dir(m.root), m.executable)
	defer next.Close()
	next.models = m.models // Restore the test-sized catalog after restarting.
	if s := next.State(); s.Enabled || s.Ready || s.Selected != "whisper-small" {
		t.Fatal(s)
	}
	action(t, next, "set-enabled", "", "true")
	if s := next.State(); !s.Ready {
		t.Fatal(s)
	}
	action(t, next, "remove-model", "whisper-small", "")
	if s := next.State(); s.Ready || s.Selected != "" || s.Models[2].State != "available" {
		t.Fatal(s)
	}
	if _, err := os.Stat(filepath.Join(m.root, "ggml-small.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestMissingEngine(t *testing.T) {
	for _, path := range []string{"", "whisper-cli", t.TempDir(), filepath.Join(t.TempDir(), "absent")} {
		m := New(t.Context(), t.TempDir(), path)
		b, _ := json.Marshal(m.State())
		if m.State().Supported || m.State().Ready || !strings.Contains(string(b), `"models":[]`) || !strings.Contains(string(b), `"enabled":true`) {
			t.Fatal(string(b))
		}
		if !errors.Is(m.Action("download", "whisper-tiny", ""), ErrNotReady) {
			t.Error("allowed unavailable download")
		}
		m.Close()
	}
}

func TestVerifyDownload(t *testing.T) {
	for _, body := range []string{weights + "!", weights[:2], strings.Repeat("x", len(weights))} {
		m := manager(t)
		m.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) { return response(body), nil })
		action(t, m, "download", "whisper-tiny", "")
		m.workers.Wait()
		if s := m.State(); s.Ready || s.Models[0].State != "error" || s.Models[0].Error != "checksum-failed" {
			t.Fatal(s)
		}
		if files, err := os.ReadDir(m.root); err != nil || len(files) != 0 {
			t.Fatal(files, err)
		}
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCancelWhileDownloading(t *testing.T) {
	m := manager(t)
	reader, writer := io.Pipe()
	defer writer.Close()
	original := m.client.Transport
	first := true
	m.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		if first {
			first = false
			return &http.Response{StatusCode: 200, ContentLength: int64(len(weights)), Body: reader}, nil
		}
		return original.RoundTrip(req)
	})
	action(t, m, "download", "whisper-tiny", "")
	if _, err := io.WriteString(writer, weights[:2]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return m.State().Models[0].BytesDownloaded == 2 })
	if s := m.State(); s.Ready || s.Models[0].State != "downloading" {
		t.Fatal(s)
	}
	action(t, m, "cancel-download", "whisper-tiny", "")
	if s := m.State(); s.Ready || s.Models[0].State != "available" {
		t.Fatal(s)
	}
	action(t, m, "download", "whisper-tiny", "")
	waitFor(t, func() bool { return m.State().Ready })
	action(t, m, "remove-model", "whisper-tiny", "")
	// The cancelled transport completes late with otherwise valid weights.
	if _, err := io.WriteString(writer, weights[2:]); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	m.workers.Wait()
	if s := m.State(); s.Ready || s.Models[0].State != "available" {
		t.Fatal(s)
	}
}

func TestCloseStopsDownload(t *testing.T) {
	m := manager(t)
	started := make(chan struct{})
	m.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		close(started)
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(5 * time.Second):
			t.Error("download did not stop on close")
			return response(weights), nil
		}
	})
	action(t, m, "download", "whisper-tiny", "")
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no download request")
	}
	m.Close()
	if m.State().Ready || m.installed(m.lookup("whisper-tiny")) || !errors.Is(m.Action("download", "whisper-tiny", ""), ErrNotReady) {
		t.Fatal("closed manager accepted weights")
	}
}

func TestModelDisappeared(t *testing.T) {
	m := manager(t)
	install(t, m, "whisper-tiny")
	p := filepath.Join(m.root, "ggml-tiny.bin")
	if err := os.Truncate(p, 1); err != nil {
		t.Fatal(err)
	}
	if s := m.State(); s.Selected != "" || s.Ready || s.Models[0].State != "available" {
		t.Fatal(s)
	}
	if _, err := m.Transcribe(t.Context(), samples, "auto"); !errors.Is(err, ErrNotReady) {
		t.Fatal(err)
	}
	install(t, m, "whisper-tiny")
	if !m.State().Ready {
		t.Fatal("reinstall failed")
	}
}
