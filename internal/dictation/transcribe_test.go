package dictation

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Re-exec the test binary as a local CLI with no real speech or recognition.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-m" {
		os.Exit(fakeCLI())
	}
	os.Exit(m.Run())
}

func fakeCLI() int {
	mode := os.Getenv("KOTEL_TEST_DICTATION_CLI")
	args := []string{"-m", filepath.Join("..", "ggml-tiny.bin"), "-f", "input.wav", "-l", "ru", "-ng", "-np", "-nt", "-sns", "-otxt", "-of", "transcript"}
	if mode == "" || !slices.Equal(os.Args[1:], args) {
		return 1
	}
	if b, err := os.ReadFile(args[1]); err != nil || string(b) != weights {
		return 2
	}
	b, err := os.ReadFile("input.wav")
	if err != nil || hex.EncodeToString(b) != "524946462800000057415645666d74201000000001000100803e0000007d00000200100064617461040000003412feff" {
		return 3
	}
	text := " Привет! \n"
	switch mode {
	case "block":
		if os.WriteFile("started", nil, 0o600) != nil {
			return 4
		}
		time.Sleep(30 * time.Second)
	case "fail":
		return 5
	case "empty":
		text = " \n"
	case "missing":
		return 0
	case "ok":
	default:
		return 6
	}
	if os.WriteFile("transcript.txt", []byte(text), 0o600) != nil {
		return 7
	}
	return 0
}

func checkClean(t *testing.T, m *Manager) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(m.root, ".audio-*"))
	if err != nil || len(matches) != 0 {
		t.Fatal(matches, err)
	}
}

var samples = []byte{0x34, 0x12, 0xfe, 0xff}

func TestOfflineRecognition(t *testing.T) {
	m := manager(t)
	if _, err := m.Transcribe(t.Context(), samples, "ru"); !errors.Is(err, ErrNotReady) {
		t.Fatal(err)
	}
	install(t, m, "whisper-tiny")
	m.client = nil
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	for _, bad := range [][]byte{nil, {1}, make([]byte, MaxPCMBytes+2)} {
		if _, err := m.Transcribe(t.Context(), bad, "ru"); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
	if _, err := m.Transcribe(t.Context(), samples, "-h"); err == nil {
		t.Fatal("invalid language accepted")
	}
	for _, tc := range []struct {
		mode, text string
		failure    bool
	}{
		{"ok", "Привет!", false}, {"empty", "", false}, {"fail", "", true}, {"missing", "", true},
	} {
		t.Setenv("KOTEL_TEST_DICTATION_CLI", tc.mode)
		text, err := m.Transcribe(t.Context(), samples, "ru")
		if text != tc.text || (err != nil) != tc.failure {
			t.Fatal(tc.mode, text, err)
		}
		checkClean(t, m)
	}
}

func TestCancelRecognition(t *testing.T) {
	for _, mode := range []string{"cancel", "disable", "close"} {
		t.Run(mode, func(t *testing.T) {
			m := manager(t)
			install(t, m, "whisper-tiny")
			t.Setenv("KOTEL_TEST_DICTATION_CLI", "block")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := m.Transcribe(ctx, samples, "ru"); done <- err }()
			waitFor(t, func() bool {
				files, _ := filepath.Glob(filepath.Join(m.root, ".audio-*", "started"))
				return len(files) == 1
			})
			action(t, m, "remove-model", "whisper-tiny", "")
			if s := m.State(); !s.Ready || s.Models[0].RemovalError != "recording" {
				t.Fatal(s)
			}
			if _, err := m.Transcribe(ctx, samples, "ru"); !errors.Is(err, ErrNotReady) {
				t.Fatal(err)
			}
			switch mode {
			case "cancel":
				cancel()
			case "disable":
				action(t, m, "set-enabled", "", "false")
			case "close":
				m.Close()
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("recognizer still running")
			}
			checkClean(t, m)
			if mode != "close" {
				action(t, m, "remove-model", "whisper-tiny", "")
				if s := m.State(); s.Models[0].State != "available" {
					t.Fatal(s)
				}
			}
		})
	}
}
