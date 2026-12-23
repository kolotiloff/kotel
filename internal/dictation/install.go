package dictation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

const weightsURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/"

type download struct {
	cancel   context.CancelFunc
	received atomic.Int64
}

func (d *download) Write(p []byte) (int, error) { d.received.Add(int64(len(p))); return len(p), nil }

func (m *Manager) start(v *model) {
	ctx, cancel := context.WithTimeout(m.ctx, 20*time.Minute)
	job := &download{cancel: cancel}
	v.download, v.failure = job, ""
	m.workers.Add(1)
	go func() {
		defer m.workers.Done()
		defer cancel()
		failure := m.install(ctx, v, job)
		m.mu.Lock()
		defer m.mu.Unlock()
		if v.download == job {
			v.download, v.failure = nil, failure
		}
	}()
}

// Cancellation may overlap a replacement download. Only the current job can
// publish a verified file, and each download cleans up its own staging file.
func (m *Manager) install(ctx context.Context, v *model, job *download) string {
	if err := os.MkdirAll(m.root, 0o700); err != nil {
		return "storage-error"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, weightsURL+v.filename, nil)
	if err != nil {
		return "download-failed"
	}
	res, err := m.client.Do(req)
	if err != nil {
		return "download-failed"
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength >= 0 && res.ContentLength != v.size {
		return "download-failed"
	}
	f, err := os.CreateTemp(m.root, ".download-*")
	if err != nil {
		return "storage-error"
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, job), io.LimitReader(res.Body, v.size+1))
	closeErr := f.Close()
	if err != nil {
		return "download-failed"
	}
	if closeErr != nil {
		return "storage-error"
	}
	if n != v.size || hex.EncodeToString(h.Sum(nil)) != v.sha256 {
		return "checksum-failed"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || v.download != job {
		return "download-failed"
	}
	if err = platform.ReplaceFile(f.Name(), filepath.Join(m.root, v.filename)); err != nil {
		return "storage-error"
	}
	if !m.installed(m.lookup(m.prefs.Selected)) {
		p := m.prefs
		p.Selected = v.id
		if err = m.save(p); err != nil {
			return "storage-error"
		}
	}
	return ""
}
