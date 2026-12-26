package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

const codexContextPath = "/v1/network/codex-context"
const contextKey = "codex_context_v1"

var errContextChanged = errors.New("Настройки контекста изменились. Откройте их заново.")
var errContextInvalid = errors.New("Проверьте модель и размер контекста.")

type CodexContextRequest struct {
	Revision string                      `json:"revision,omitempty"`
	Choices  modelcatalog.ContextChoices `json:"choices,omitempty"`
}

type CodexContextSettings struct {
	Broker   string                      `json:"broker,omitempty"`
	Revision string                      `json:"revision"`
	Choices  modelcatalog.ContextChoices `json:"choices"`
}

func loadCodexContexts(tx *sql.Tx) (modelcatalog.ContextChoices, error) {
	var raw string
	c := modelcatalog.ContextChoices{}
	err := tx.QueryRow("SELECT value FROM meta WHERE key=?", contextKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal([]byte(raw), &c) != nil || c == nil || !c.Valid() {
		return nil, errContextInvalid
	}
	return c, nil
}

func saveCodexContexts(tx *sql.Tx, c modelcatalog.ContextChoices) error {
	if !c.Valid() {
		return errContextInvalid
	}
	if len(c) == 0 {
		_, err := tx.Exec("DELETE FROM meta WHERE key=?", contextKey)
		return err
	}
	return saveTeamValue(tx, contextKey, c)
}

func contextSettings(id string, c modelcatalog.ContextChoices) CodexContextSettings {
	raw, _ := json.Marshal(c)
	return CodexContextSettings{Broker: id, Revision: hash(id + "/" + string(raw)), Choices: c}
}

// A revision binds edits to the exact network and settings shown in the drawer.
// Change only the selected models, retaining unrelated choices.
func editCodexContext(db *sql.DB, id, peer string, q CodexContextRequest) (CodexContextSettings, error) {
	var result CodexContextSettings
	if !q.Choices.Valid() || (len(q.Choices) == 0) != (q.Revision == "") {
		return result, errContextInvalid
	}
	tx, err := db.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if peer != "" {
		var active bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM devices WHERE id=? AND revoked_at IS NULL)", peer).Scan(&active); e != nil || !active {
			return result, ErrRevoked
		}
	}
	c, err := loadCodexContexts(tx)
	if err != nil {
		return result, err
	}
	result = contextSettings(id, c)
	if q.Revision != "" {
		if q.Revision != result.Revision {
			return CodexContextSettings{}, errContextChanged
		}
		maps.Copy(c, q.Choices)
		if err := saveCodexContexts(tx, c); err != nil {
			return CodexContextSettings{}, err
		}
		result = contextSettings(id, c)
	}
	return result, tx.Commit()
}

// A transfer must not acknowledge an edit after it has taken its snapshot.
// The transfer completion callback may hold transferMu while acquiring s.mu.
func (b *Broker) codexContext(peer string, q CodexContextRequest) (CodexContextSettings, error) {
	if q.Revision != "" {
		if !b.transferMu.TryLock() {
			return CodexContextSettings{}, errContextChanged
		}
		defer b.transferMu.Unlock()
		tr, err := b.ServerTransferStatus()
		if err != nil {
			return CodexContextSettings{}, err
		}
		if tr != nil {
			switch tr.State {
			case transferStateCopying, transferStateRedirecting, transferStateUncertain:
				return CodexContextSettings{}, errContextChanged
			}
		}
	}
	return editCodexContext(b.db, b.ID(), peer, q)
}

func (b *Broker) handleCodexContext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	d, ok := b.authorized(w, r)
	if !ok {
		return
	}
	var q CodexContextRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	result, err := b.codexContext(d.ID, q)
	switch err {
	case nil:
		writeJSON(w, 200, result)
	case errContextInvalid:
		w.WriteHeader(400)
	case errContextChanged:
		w.WriteHeader(409)
	case ErrRevoked:
		w.WriteHeader(403)
	default:
		w.WriteHeader(503)
	}
}

// Standalone settings become the host settings if this computer starts its
// own network. Do not initialize a server identity or certificate just to edit.
func (s *Service) localCodexContextLocked(q CodexContextRequest) (CodexContextSettings, error) {
	if b := s.broker; b != nil {
		return b.codexContext("", q)
	}
	dir := filepath.Join(s.root, "broker")
	if q.Revision == "" {
		if _, err := os.Stat(filepath.Join(dir, "broker.sqlite")); errors.Is(err, os.ErrNotExist) {
			return contextSettings("", modelcatalog.ContextChoices{}), nil
		}
	}
	db, err := openBrokerDB(dir)
	if err != nil {
		return CodexContextSettings{}, err
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT NOT NULL)"); err != nil {
		return CodexContextSettings{}, err
	}
	return editCodexContext(db, "", "", q)
}

// A former host keeps its listener alive to redirect late peers, but it
// already uses its member connection to the successor for settings.
func (s *Service) contextOnMemberLocked() bool {
	return s.member != nil && (s.broker == nil || !s.settings.Enabled)
}

func (s *Service) CodexContext(ctx context.Context, q CodexContextRequest) (CodexContextSettings, error) {
	s.mu.Lock()
	if !s.contextOnMemberLocked() {
		defer s.mu.Unlock()
		return s.localCodexContextLocked(q)
	}
	c := *s.member
	s.mu.Unlock()
	var result CodexContextSettings
	status, err := call(ctx, pinnedClient(c.Fingerprint), http.MethodPost, c.Address, codexContextPath, c.DeviceKey, q, &result)
	if err != nil {
		return CodexContextSettings{}, err
	}
	switch status {
	case 200:
	case 400:
		return CodexContextSettings{}, errContextInvalid
	case 409:
		return CodexContextSettings{}, errContextChanged
	case 401, 403:
		return CodexContextSettings{}, ErrRevoked
	case 404:
		return CodexContextSettings{}, errors.New("Обновите сервер сети, чтобы настроить контекст Codex.")
	default:
		return CodexContextSettings{}, ErrNetworkChanged
	}
	if result.Broker != c.BrokerID || result.Choices == nil || !result.Choices.Valid() || result.Revision != contextSettings(c.BrokerID, result.Choices).Revision {
		return CodexContextSettings{}, ErrIdentity
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.contextOnMemberLocked() || *s.member != c {
		return CodexContextSettings{}, ErrNetworkChanged
	}
	s.contextCache = result
	s.contextCache.Choices = maps.Clone(result.Choices)
	return result, nil
}

// Resolve at the CLI host. A temporary outage must not prevent local work or
// borrow a different network's preferences. Never retry a settings mutation.
func (s *Service) CodexWindow(ctx context.Context, selector string) int {
	model, _, err := modelcatalog.Resolve("codex", selector)
	if err != nil || modelcatalog.CodexContextLimit(model) == 0 {
		return 0
	}
	var choices modelcatalog.ContextChoices
	if s != nil {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if result, e := s.CodexContext(ctx, CodexContextRequest{}); e == nil {
			choices = result.Choices
		} else {
			s.mu.Lock()
			if s.contextOnMemberLocked() && s.contextCache.Broker == s.member.BrokerID && !errors.Is(e, ErrRevoked) {
				choices = s.contextCache.Choices
			}
			s.mu.Unlock()
		}
	}
	return choices.Tokens(model)
}
