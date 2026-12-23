package localui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/dictation"
)

const dictationRoute = "/api/dictation"
const transcribeRoute = "/api/dictation/transcribe"

type desktopDictation interface {
	State() dictation.State
	Action(action, model, enabled string) error
	Transcribe(ctx context.Context, pcm []byte, language string) (string, error)
}

// Audio never enters the task queue, peer network or general application RPC.
func serveDictation(w http.ResponseWriter, r *http.Request, m desktopDictation, origin string) {
	if m == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, m.State())
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || r.Header.Get("Origin") != origin {
		http.Error(w, "invalid origin or media type", http.StatusForbidden)
		return
	}
	if r.URL.Path == dictationRoute {
		var body struct {
			Action  string `json:"action"`
			Model   string `json:"model"`
			Enabled string `json:"enabled"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		dec.DisallowUnknownFields()
		if media != "application/json" || dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF || m.Action(body.Action, body.Model, body.Enabled) != nil {
			http.Error(w, "invalid dictation action", http.StatusBadRequest)
			return
		}
		writeJSON(w, m.State())
		return
	}
	lang := r.URL.Query().Get("language")
	if media != "application/octet-stream" || (lang != "auto" && lang != "ru" && lang != "en") {
		http.Error(w, "invalid audio request", http.StatusBadRequest)
		return
	}
	pcm, err := io.ReadAll(http.MaxBytesReader(w, r.Body, dictation.MaxPCMBytes))
	if err != nil || len(pcm) == 0 || len(pcm)%2 != 0 {
		http.Error(w, "invalid recording", http.StatusBadRequest)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(190 * time.Second))
	text, err := m.Transcribe(r.Context(), pcm, lang)
	if errors.Is(err, dictation.ErrNotReady) {
		http.Error(w, "dictation unavailable", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "recognition failed", http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, map[string]string{"text": text})
}
