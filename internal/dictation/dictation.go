// Package dictation manages local Whisper models and offline recognition for the
// desktop window. The window owns microphone permission and audio capture.
package dictation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

var ErrNotReady = errors.New("dictation is not ready")

type model struct {
	id, name, filename string
	size               int64
	sha256             string

	download              *download
	failure, removalError string
}

// Use the same multilingual weights and digests as desktop/macos/Dictation.swift.
func catalog() []model {
	return []model{
		{id: "whisper-tiny", name: "Whisper Tiny", filename: "ggml-tiny.bin", size: 77_691_713, sha256: "be07e048e1e599ad46341c8d2a135645097a538221678b7acdd1b1919c6e1b21"},
		{id: "whisper-base", name: "Whisper Base", filename: "ggml-base.bin", size: 147_951_465, sha256: "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe"},
		{id: "whisper-small", name: "Whisper Small", filename: "ggml-small.bin", size: 487_601_967, sha256: "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b"},
	}
}

type ModelState struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Size            int64  `json:"size"`
	State           string `json:"state"`
	BytesDownloaded int64  `json:"bytesDownloaded"`
	Error           string `json:"error,omitempty"`
	RemovalError    string `json:"removalError,omitempty"`
}

type preferences struct {
	Enabled  bool   `json:"enabled"`
	Selected string `json:"selected"`
}

type State struct {
	Enabled   bool         `json:"enabled"`
	Selected  string       `json:"selected"`
	Supported bool         `json:"supported"`
	Ready     bool         `json:"ready"`
	Models    []ModelState `json:"models"`
}

type Manager struct {
	ctx              context.Context
	cancel           context.CancelFunc
	root, executable string
	client           *http.Client

	mu          sync.Mutex
	workers     sync.WaitGroup
	prefs       preferences
	models      []model
	recognizing *model
	stop        context.CancelFunc
}

// executable is the absolute path of the bundled whisper-cli. Never look up
// programs or models using PATH or names supplied by a window.
func New(ctx context.Context, root, executable string) *Manager {
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{ctx: ctx, cancel: cancel, root: filepath.Join(root, "dictation"), executable: executable,
		client: http.DefaultClient, models: catalog(), prefs: preferences{Enabled: true}}
	if data, err := os.ReadFile(m.settingsPath()); err == nil {
		var p preferences
		if json.Unmarshal(data, &p) == nil {
			m.prefs = p
		}
	}
	return m
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.cancel()
	m.mu.Unlock()
	m.workers.Wait()
}

func (m *Manager) supported() bool {
	if m.ctx.Err() != nil || !filepath.IsAbs(m.executable) {
		return false
	}
	info, err := os.Lstat(m.executable)
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0)
}

func (m *Manager) settingsPath() string { return filepath.Join(m.root, "settings.json") }

func (m *Manager) save(p preferences) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(m.root, 0o700); err != nil {
		return err
	}
	if err = platform.WritePrivateFile(m.settingsPath(), data); err != nil {
		return err
	}
	m.prefs = p
	return nil
}

func (m *Manager) lookup(id string) *model {
	for i := range m.models {
		if m.models[i].id == id {
			return &m.models[i]
		}
	}
	return nil
}

func (m *Manager) installed(v *model) bool {
	if v == nil {
		return false
	}
	info, err := os.Lstat(filepath.Join(m.root, v.filename))
	return err == nil && info.Mode().IsRegular() && info.Size() == v.size
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := State{Enabled: m.prefs.Enabled, Supported: m.supported(), Models: []ModelState{}}
	if !s.Supported {
		return s
	}
	for i := range m.models {
		v := &m.models[i]
		row := ModelState{ID: v.id, Name: v.name, Size: v.size, State: "available"}
		switch {
		case v.download != nil:
			row.State = "downloading"
			row.BytesDownloaded = v.download.received.Load()
			if row.BytesDownloaded >= v.size {
				row.State = "installing"
			}
		case m.installed(v):
			row.State = "installed"
			row.RemovalError = v.removalError
			if m.prefs.Selected == v.id {
				s.Selected = v.id
				s.Ready = s.Enabled
			}
		case v.failure != "":
			row.State, row.Error = "error", v.failure
		}
		s.Models = append(s.Models, row)
	}
	return s
}

func (m *Manager) Action(action, id, enabled string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if action == "models" {
		return nil
	}
	if !m.supported() {
		return ErrNotReady
	}
	p := m.prefs
	if action == "set-enabled" {
		if enabled != "true" && enabled != "false" {
			return errors.New("invalid dictation setting")
		}
		p.Enabled = enabled == "true"
		if !p.Enabled && m.stop != nil {
			m.stop()
		}
		return m.save(p)
	}
	v := m.lookup(id)
	if v == nil {
		return errors.New("unknown dictation model")
	}
	switch action {
	case "download":
		if v.download == nil && !m.installed(v) {
			m.start(v)
		}
	case "cancel-download":
		if v.download != nil {
			v.download.cancel()
			v.download = nil
		}
	case "select":
		if !m.installed(v) {
			return ErrNotReady
		}
		p.Selected = id
		return m.save(p)
	case "remove-model":
		if m.recognizing == v {
			v.removalError = "recording"
			return nil
		}
		if m.installed(v) {
			if err := os.Remove(filepath.Join(m.root, v.filename)); err != nil {
				v.removalError = "storage"
				return nil
			}
			v.removalError = ""
			if p.Selected == id {
				p.Selected = ""
				return m.save(p)
			}
		}
	default:
		return errors.New("unknown dictation action")
	}
	return nil
}
