package supervisor

import (
	"context"
	"errors"
)

// One snapshot per active installation. The generation protects a replacement
// download from an old window's delayed cancel click.
type downloadProgress struct {
	DownloadID      string `json:"download_id,omitempty"`
	DownloadedBytes int64  `json:"downloaded_bytes,omitempty"`
	TotalBytes      int64  `json:"total_bytes,omitempty"`
	DownloadPhase   string `json:"download_phase,omitempty"`
}

type componentDownload struct {
	downloadProgress
	cancel context.CancelFunc
}

var errDownloadCancelled = errors.New("Загрузка отменена")

// LocalDownloadProgress is a copy of active transfers only. It intentionally
// does not reopen the model roster, probe engines or read the network.
func (s *Supervisor) LocalDownloadProgress() any {
	m := &s.localRT
	m.mu.Lock()
	defer m.mu.Unlock()
	snapshot := make(map[string]downloadProgress, len(m.downloads))
	for id, d := range m.downloads {
		snapshot[id] = d.downloadProgress
	}
	return map[string]any{"downloads": snapshot}
}

// Caller holds m.mu through validation and reservation.
func (m *localEngineManager) startDownloadLocked(parent context.Context, id string) (context.Context, error) {
	if m.downloads[id] != nil {
		return nil, errors.New("загрузка уже идёт")
	}
	token, err := newRunID()
	if err != nil {
		return nil, err
	}
	if m.downloads == nil {
		m.downloads = make(map[string]*componentDownload)
	}
	ctx, cancel := context.WithCancel(parent)
	m.downloads[id] = &componentDownload{downloadProgress: downloadProgress{DownloadID: token, DownloadPhase: "preparing"}, cancel: cancel}
	return ctx, nil
}

func (m *localEngineManager) reportDownload(id string, n, total int64, phase string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d := m.downloads[id]; d != nil && d.DownloadPhase != "cancelling" {
		d.DownloadedBytes, d.TotalBytes, d.DownloadPhase = n, total, phase
	}
}

func (m *localEngineManager) cancelDownload(id, token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.downloads[id]
	if d == nil || token == "" || d.DownloadID != token || d.DownloadPhase == "publishing" {
		return false
	}
	d.DownloadPhase = "cancelling"
	d.cancel()
	return true
}

func (m *localEngineManager) finishDownloadLocked(id string, err error) error {
	d := m.downloads[id]
	delete(m.downloads, id)
	d.cancel()
	if d.DownloadPhase == "cancelling" {
		return errDownloadCancelled
	}
	return err
}
