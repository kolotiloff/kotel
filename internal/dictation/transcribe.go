package dictation

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

const sampleRate = 16_000
const MaxPCMBytes = sampleRate * 2 * 60

// Transcribe accepts up to one minute of signed 16-bit little-endian mono PCM.
// The sole active recognition owns its weights until the process has exited.
func (m *Manager) Transcribe(ctx context.Context, pcm []byte, language string) (string, error) {
	if len(pcm) == 0 || len(pcm) > MaxPCMBytes || len(pcm)%2 != 0 {
		return "", errors.New("invalid dictation audio")
	}
	if language != "auto" && language != "ru" && language != "en" {
		return "", errors.New("invalid dictation language")
	}

	m.mu.Lock()
	v := m.lookup(m.prefs.Selected)
	if !m.supported() || !m.prefs.Enabled || !m.installed(v) || m.recognizing != nil {
		m.mu.Unlock()
		return "", ErrNotReady
	}
	run, cancel := context.WithTimeout(ctx, 180*time.Second)
	stop := context.AfterFunc(m.ctx, cancel)
	m.recognizing, m.stop = v, cancel
	m.workers.Add(1)
	m.mu.Unlock()
	defer m.workers.Done()
	defer func() {
		stop()
		cancel()
		m.mu.Lock()
		m.recognizing, m.stop = nil, nil
		v.removalError = ""
		m.mu.Unlock()
	}()

	if err := run.Err(); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(m.root, ".audio-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	if err = os.WriteFile(filepath.Join(dir, "input.wav"), wave(pcm), 0o600); err != nil {
		return "", err
	}
	// Pass only relative ASCII paths to the CLI, including on Windows where
	// a user profile may contain characters outside the active code page.
	cmd := exec.CommandContext(run, m.executable, "-m", filepath.Join("..", v.filename), "-f", "input.wav", "-l", language, "-ng", "-np", "-nt", "-sns", "-otxt", "-of", "transcript")
	cmd.Dir = dir
	platform.HideConsole(cmd)
	err = cmd.Run()
	if run.Err() != nil {
		return "", run.Err()
	}
	if err != nil {
		return "", errors.New("dictation recognition failed")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "transcript.txt"))
	if err != nil || !utf8.Valid(raw) {
		return "", errors.New("invalid dictation output")
	}
	if run.Err() != nil {
		return "", run.Err()
	}
	return strings.TrimSpace(string(raw)), nil
}

// The input format is fixed, so the RIFF header contains just fmt and data.
func wave(pcm []byte) []byte {
	data := make([]byte, 44+len(pcm))
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], sampleRate)
	binary.LittleEndian.PutUint32(data[28:], sampleRate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(pcm)))
	copy(data[44:], pcm)
	return data
}
