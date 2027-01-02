package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
	"github.com/zalando/go-keyring"
)

const keyService = "Kotel.OpenAI"

type openAIService struct {
	copies    copyState
	mu        sync.Mutex
	transport http.RoundTripper
}
type openAIView struct {
	ModelCount int                 `json:"model_count,omitempty"`
	Harness    string              `json:"harness"`
	Available  map[string][]string `json:"available"`
	Configured bool                `json:"configured"`
	Enabled    bool                `json:"enabled"`
	Revision   string              `json:"revision"`
	Devices    []string            `json:"devices"`

	Warning string `json:"warning,omitempty"`
}

func (s *Supervisor) apiHarnesses() []string {
	ids := []string{"kotel"}
	for _, h := range s.harnesses(nil) {
		if h.State == "installed" {
			ids = append(ids, h.ID)
		}
	}
	return ids
}
func (s *Supervisor) openAIView() openAIView {
	v, err := s.store.OpenAISettings()
	if err != nil {
		return openAIView{Warning: "Не удалось прочитать настройки OpenAI"}
	}
	return openAIView{ModelCount: len(v.Models), Available: map[string][]string{"local": s.apiHarnesses()}, Harness: v.Harness, Configured: v.KeyRef != "", Enabled: v.Allows("local"), Revision: v.Revision, Devices: []string{"local"}}
}

func validOpenAIKey(key string) bool {
	if !strings.HasPrefix(key, "sk-") || len(key) <= 3 || len(key) > 512 {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func apiID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (s *Supervisor) ConfigureOpenAI(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		Action, Revision, Key, Harness string
		ID, Token                      string
		Approve                        bool
		Enabled                        bool
		Devices                        []string
	}
	if json.Unmarshal(raw, &in) != nil {
		return nil, core.ErrRejected
	}
	if in.Action == "copy-pending" || in.Action == "copy-decision" {
		return s.copyDialog(in.Action, in.ID, in.Token, in.Approve)
	}
	s.openAI.mu.Lock()
	defer s.openAI.mu.Unlock()
	old, err := s.store.OpenAISettings()
	if err != nil {
		return nil, err
	}
	if in.Action == "read" {
		return s.openAIView(), nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if old.Revision != in.Revision {
		return nil, errors.New("Настройки изменились. Откройте их заново.")
	}
	next := old
	switch in.Action {
	case "delete":
		next = core.OpenAISettings{}
	case "toggle":
		if old.KeyRef == "" {
			return nil, core.ErrRejected
		}
		next.Enabled = in.Enabled
	case "harness":
		if old.KeyRef == "" {
			return nil, core.ErrRejected
		}
		if !slices.Contains(s.apiHarnesses(), in.Harness) {
			return nil, errors.New("Выберите установленный Harness")
		}
		next.Harness = in.Harness
	case "save":
		if len(in.Devices) > 0 && !slices.Equal(in.Devices, []string{"local"}) {
			return nil, core.ErrRejected
		}
		if in.Harness == "" {
			in.Harness = "kotel"
		}
		if !slices.Contains(s.apiHarnesses(), in.Harness) {
			return nil, errors.New("Выберите установленный Harness")
		}
		next.Harness, next.Devices, next.Enabled = in.Harness, []string{"local"}, in.Enabled
		next.Broker, next.Owner = "", ""
		if key := strings.TrimSpace(in.Key); key != "" {
			if !validOpenAIKey(key) {
				return nil, errors.New("Проверьте формат ключа OpenAI")
			}
			models, e := s.openAI.models(ctx, key)
			if e != nil {
				return nil, e
			}
			next.Models = models
			next.KeyRef = apiID()
			next.Route = apiID()
			if e = keyring.Set(keyService, next.KeyRef, key); e != nil {
				return nil, errors.New("Ключ не сохранён. Проверьте доступ к системному хранилищу ключей.")
			}
			if stored, err := keyring.Get(keyService, next.KeyRef); err != nil || stored != key {
				_ = keyring.Delete(keyService, next.KeyRef)
				return nil, errors.New("Не удалось проверить сохранённый ключ OpenAI")
			}
		} else if next.KeyRef == "" {
			return nil, errors.New("Введите API-ключ OpenAI")
		}
	default:
		return nil, core.ErrRejected
	}
	next.Revision = apiID()
	if err = ctx.Err(); err == nil {
		err = s.store.SetOpenAISettings(old.Revision, next)
	}
	if err != nil {
		if next.KeyRef != "" && next.KeyRef != old.KeyRef {
			_ = keyring.Delete(keyService, next.KeyRef)
		}
		return nil, err
	}
	s.notifyLocalSettings()
	s.wakeModelProxy()
	if old.KeyRef != "" && old.KeyRef != next.KeyRef {
		if err = keyring.Delete(keyService, old.KeyRef); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, errors.New("Настройки применены. Не удалось удалить прежний ключ из системного хранилища")
		}
	}
	return s.openAIView(), nil
}

// Preserve the HTTP status without passing provider bodies or headers to peers.
type openAIError struct {
	status  int
	message string
}

func (e *openAIError) Error() string { return e.message }

func openAIStatus(err error) int {
	var upstream *openAIError
	if errors.As(err, &upstream) {
		return upstream.status
	}
	if errors.Is(err, errResponseFormat) {
		return http.StatusBadRequest
	}
	// Local route, assignment and tool policy checks deny by default.
	return http.StatusForbidden
}

func (a *openAIService) request(ctx context.Context, key, path string, body []byte) (*http.Response, error) {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.openai.com/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	c := http.Client{Transport: a.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return nil, &openAIError{http.StatusBadGateway, "Не удалось подключиться к OpenAI"}
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		code := resp.StatusCode
		message := "Сервис OpenAI недоступен"
		switch code {
		case 401, 403:
			message = "OpenAI отклонил ключ или доступ к модели"
		case 429:
			message = "Превышен лимит OpenAI API. Проверьте квоту и баланс"
		case 400:
			message = "OpenAI отклонил параметры запроса к модели"
		case 404:
			message = "OpenAI не нашёл модель или адрес запроса"
		}
		if code < 400 || code > 599 {
			code = http.StatusBadGateway
		}
		return nil, &openAIError{code, message}
	}
	return resp, nil
}
func (a *openAIService) models(ctx context.Context, key string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := a.request(ctx, key, "models", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var list struct{ Data []struct{ ID string } }
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list) != nil {
		return nil, errors.New("Не удалось прочитать список моделей OpenAI")
	}
	var models []string
	for _, m := range list.Data {
		if modelcatalog.OpenAITextModel(m.ID) && !slices.Contains(models, m.ID) {
			models = append(models, m.ID)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("Для ключа не найдены модели GPT")
	}
	slices.Sort(models)
	return models, nil
}

type apiProof struct{ Task, Route, Harness, Model string }

func (s *Supervisor) confirmPeerAPI(ctx context.Context, n broker.Network, v core.OpenAISettings, peer, id, model string) bool {
	if !v.RemoteEnabled(n) || s.server == nil || peer == n.Self || broker.IsTeamSource(peer) {
		return false
	}
	q, _ := json.Marshal(apiProof{id, v.Route, v.Harness, model})
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := s.server.DoModelProxy(ctx, n, peer, "verify-openai-"+n.BrokerID, http.MethodPost, "/verify", q)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 5))
	return err == nil && resp.StatusCode == 200 && string(data) == "true"
}

// The caller supplies no URL, authentication headers, billing project or tools
// hosted by the provider. The owner authorizes every turn against live settings.
func (s *Supervisor) openAIChat(ctx context.Context, n broker.Network, peer, endpoint, path string, body []byte) (*http.Response, error) {
	denied := errors.New("Доступ к API OpenAI отключён для этого компьютера")
	v, e := s.store.OpenAISettings()
	token, harness, ok := localagent.ParseAPIEndpoint(endpoint)
	if !ok {
		return nil, denied
	}
	if harness != "" {
		// The task, not the current preference, determines the wire format.
		// Remote callers must prove this exact harness in the checks below.
		v.Harness = harness
	}
	endpoint = localagent.OpenAIEndpoint + token
	base := localagent.OpenAIEndpoint + v.Route
	if e != nil || !v.Allows(peer) || peer == "local" && endpoint != base {
		return nil, denied
	}
	if path != "/chat/completions" && path != "/responses" {
		return nil, denied
	}
	if (path == "/responses") != (v.Harness == "codex-cli") {
		return nil, denied
	}
	var args map[string]json.RawMessage
	var model string
	if json.Unmarshal(body, &args) != nil || json.Unmarshal(args["model"], &model) != nil || !slices.Contains(v.Models, model) {
		return nil, errors.New("Модель недоступна для ключа OpenAI")
	}
	if peer != "local" {
		id, ok := strings.CutPrefix(endpoint, base+"-")
		if task, proof := strings.CutPrefix(id, "proof-"); ok && proof {
			if !s.confirmPeerAPI(ctx, n, v, peer, task, model) {
				return nil, denied
			}
		} else if !ok || !s.store.OpenAIAssignment(v, n, peer, id, model) {
			return nil, denied
		}
	}
	for field := range args {
		switch field {
		case "model", "messages", "tools", "tool_choice", "stream", "stream_options", "reasoning_effort", "input", "instructions", "reasoning", "parallel_tool_calls", "include", "text":
		default:
			delete(args, field)
		}
	}
	var tools []struct{ Type string }
	if raw, ok := args["tools"]; ok {
		if json.Unmarshal(raw, &tools) != nil {
			return nil, denied
		}
		for _, tool := range tools {
			if tool.Type != "function" && tool.Type != "custom" {
				return nil, denied
			}
		}
	}
	args["store"] = json.RawMessage("false")
	payload, e := json.Marshal(args)
	if e != nil {
		return nil, denied
	}
	key, e := keyring.Get(keyService, v.KeyRef)
	if e != nil || key == "" {
		return nil, &openAIError{http.StatusServiceUnavailable, "Ключ OpenAI недоступен в системном хранилище"}
	}
	if path == "/chat/completions" && len(tools) > 0 && len(args["reasoning_effort"]) > 0 {
		if model == "gpt-6" || strings.HasPrefix(model, "gpt-6-") || strings.HasPrefix(model, "gpt-6.") {
			return s.openAI.responsesChat(ctx, key, model, args)
		}
	}
	return s.openAI.request(ctx, key, path[1:], payload)
}
