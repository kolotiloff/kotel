package localui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/control"
)

const packRoute = "/api/benchmarks/datasets"

// Dataset files and credentials never pass through the coordinator or broker.
type packTransfer struct {
	mu       sync.Mutex
	key      string
	received int64
	cancel   context.CancelFunc
}

func (p *packTransfer) serve(w http.ResponseWriter, r *http.Request, root string, call caller) {
	query := r.URL.Query()
	key, op := query.Get("key"), query.Get("op")
	fail := func(e error) { writeJSON(w, map[string]any{"ok": false, "error": e.Error()}) }
	if root == "" {
		fail(errors.New("нет папки профиля"))
		return
	}
	p.mu.Lock()
	if r.Method == http.MethodGet {
		progress := map[string]any{"key": p.key, "bytes": p.received}
		p.mu.Unlock()
		if !query.Has("progress") {
			progress["packs"] = benchmarks.Packs(root)
			progress["included"] = benchmarks.Catalog()
		}
		writeJSON(w, progress)
		return
	}
	if op == "cancel" {
		if p.cancel != nil && p.key == key {
			p.cancel()
		}
		p.mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	if p.key != "" || key == "" {
		p.mu.Unlock()
		fail(errors.New("уже идёт загрузка набора"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 16*time.Minute)
	p.key = key
	p.cancel = cancel
	p.received = 0
	p.mu.Unlock()
	defer func() {
		cancel()
		p.mu.Lock()
		p.cancel = nil
		p.key = ""
		p.received = 0
		p.mu.Unlock()
	}()
	progress := func(n int64) { p.mu.Lock(); p.received = n; p.mu.Unlock() }
	deadlines := http.NewResponseController(w)
	_ = deadlines.SetWriteDeadline(time.Now().Add(17 * time.Minute))
	var err error
	switch op {
	case "remove":
		check, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		reply, e := call(check, control.Request{Cmd: "benchmarks-progress"})
		var state struct {
			Active *benchmarks.ActiveRunProgress `json:"active"`
		}
		if e != nil || !reply.OK || json.Unmarshal(reply.Overview, &state) != nil || state.Active != nil {
			fail(errors.New("удаление доступно после завершения бенчмарка"))
			return
		}
		err = benchmarks.RemovePack(root, key)
	case "import":
		_ = deadlines.SetReadDeadline(time.Now().Add(2 * time.Minute))
		err = benchmarks.InstallPack(ctx, root, key, r.Body, progress)
	case "download":
		var auth struct {
			Token string `json:"token"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&auth) != nil {
			fail(errors.New("проверьте токен Hugging Face"))
			return
		}
		err = benchmarks.DownloadPack(ctx, root, key, strings.TrimSpace(auth.Token), progress)
	default:
		http.Error(w, "invalid operation", 400)
		return
	}
	if err != nil {
		if ctx.Err() != nil {
			err = errors.New("Загрузка отменена")
		}
		fail(err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
