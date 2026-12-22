//go:build (windows || linux) && kotel_whisper

package localui

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/dictation"
	"github.com/kolotiloff/agent-messenger/internal/dictation/bundle"
	"github.com/kolotiloff/agent-messenger/internal/speech"
)

// Opt-in only. Produce a known Russian utterance locally, then use a file-backed
// capture device in the browser. Never open a physical input or a real chat.
func TestDesktopDictationAcceptance(t *testing.T) {
	parent := os.Getenv("KOTEL_DICTATION_TEST_ROOT")
	if parent == "" {
		t.Skip("set KOTEL_DICTATION_TEST_ROOT for a native acceptance run")
	}
	root, err := os.MkdirTemp(parent, "dictation-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	voice := speech.New(ctx, root, os.Getenv("KOTEL_SPEECH_BINARY"))
	if voice == nil {
		t.Fatal("voice runtime not available")
	}
	const id = "vits-piper-ru_RU-denis-medium-int8"
	voice.Action("download", id)
	manager := dictation.New(ctx, root, bundle.Prepare(root))
	defer manager.Close()
	if err := manager.Action("download", "whisper-small", ""); err != nil {
		t.Fatal(err)
	}
	for {
		v, m := voice.State(), manager.State()
		if v.Failed {
			t.Fatal("fixture voice download failed")
		}
		for _, model := range m.Models {
			if model.Error != "" {
				t.Fatal(model.ID, model.Error)
			}
		}
		if v.Selected == id && m.Ready {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(300 * time.Millisecond):
		}
	}
	audio, err := voice.Synthesize(ctx, "Добрый день. Это проверка распознавания речи на русском языке.", id)
	if err != nil {
		t.Fatal(err)
	}
	if err := audio.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen the installed model from disk. The recognizer doesn't need to
	// download anything during either recording.
	offline := dictation.New(ctx, root, bundle.Prepare(root))
	defer offline.Close()
	if state := offline.State(); !state.Ready || state.Selected != "whisper-small" {
		t.Fatal("model selection did not persist")
	}
	server := httptest.NewUnstartedServer(nil)
	server.Config.Handler = newDesktopHandler(server.Listener.Addr().String(), "dictation-fixture", nil, nil, nil, Desktop{Dictation: offline})
	server.Start()
	defer server.Close()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "scripts", "check-window-dictation-acceptance.cjs"), server.URL, audio.Name())
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "dictation", ".audio-*"))
	if err != nil || len(files) != 0 {
		t.Fatal("temporary recording left behind", err)
	}
}
