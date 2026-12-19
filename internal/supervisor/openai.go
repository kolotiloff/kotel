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
	mu        sync.Mutex
	transport http.RoundTripper
}
type openAIView struct {
	ModelCount    int                 `json:"model_count,omitempty"`
	SourceHarness string              `json:"source_harness,omitempty"`
	Harness       string              `json:"harness"`
	Available     map[string][]string `json:"available"`
	Configured    bool                `json:"configured"`
	Enabled       bool                `json:"enabled"`
	Revision      string              `json:"revision"`
	Devices       []string            `json:"devices"`
	Source        string              `json:"source,omitempty"`
	Warning       string              `json:"warning,omitempty"`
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
func (s *Supervisor) availableAPIHarnesses() map[string][]string {
	hosts := map[string][]string{"local": s.apiHarnesses()}
	peers, _ := s.store.NetPeers()
	for _, p := range peers {
		if p.Ready != nil {
			hosts[p.ID] = p.Ready.APIHarnesses
		}
	}
	return hosts
}
func (s *Supervisor) openAIView() openAIView {
	v, err := s.store.OpenAISettings()
	if err != nil {
		return openAIView{Warning: "Не удалось прочитать настройки OpenAI"}
	}
	out := openAIView{ModelCount: len(v.Models), Available: s.availableAPIHarnesses(), Harness: v.Harness, Configured: v.KeyRef != "", Enabled: v.Enabled, Revision: v.Revision, Devices: v.Devices}
	if r, e := s.store.OpenAIRoute(""); e != nil {
		out.Warning = "Проверьте настройки OpenAI в моей сети"
	} else if r.Host != "" && r.Host != localagent.OpenAISelf {
		out.Source = r.Name
		out.SourceHarness = r.Harness
		if r.Unavailable {
			out.Warning = "Компьютер с ключом недоступен"
		}
	}
	return out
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
		Enabled                        bool
		Devices                        []string
	}
	if json.Unmarshal(raw, &in) != nil {
		return nil, core.ErrRejected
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
	case "save":
		if len(in.Devices) == 0 || len(in.Devices) > 64 {
			return nil, errors.New("Выберите компьютеры")
		}
		if in.Harness == "" {
			in.Harness = "kotel"
		}
		options := s.availableAPIHarnesses()
		for _, device := range in.Devices {
			if !slices.Contains(options[device], in.Harness) {
				return nil, errors.New("Проверьте версию Котла и наличие Harness на выбранных компьютерах")
			}
		}
		next.Harness = in.Harness
		next.Devices = in.Devices
		next.Enabled = in.Enabled
		if s.server != nil {
			if n, ok := s.server.Network(); ok {
				next.Broker = n.BrokerID
				next.Owner = n.Self
			}
		}
		for _, id := range in.Devices {
			if id != "local" && next.Broker == "" {
				return nil, errors.New("Подключитесь к моей сети")
			}
		}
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
		return nil, errors.New("Не удалось подключиться к OpenAI")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		switch resp.StatusCode {
		case 401, 403:
			return nil, errors.New("OpenAI отклонил ключ или доступ к модели")
		case 429:
			return nil, errors.New("Превышен лимит OpenAI API. Проверьте квоту и баланс")
		case 400, 404:
			return nil, errors.New("OpenAI отклонил модель или параметры запроса")
		}
		return nil, errors.New("Сервис OpenAI недоступен")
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

// The caller supplies no URL, authentication headers, billing project or tools
// hosted by the provider. The owner authorizes every turn against live settings.
func (s *Supervisor) openAIChat(ctx context.Context, n broker.Network, peer, endpoint, path string, body []byte) (*http.Response, error) {
	denied := errors.New("Доступ к API OpenAI отключён для этого компьютера")
	v, e := s.store.OpenAISettings()
	if e != nil || !v.Allows(peer) || endpoint != localagent.OpenAIEndpoint+v.Route {
		return nil, denied
	}
	if peer != "local" && (peer == "" || peer == n.Self || broker.IsTeamSource(peer) || v.Grant(n) == nil) {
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
		return nil, errors.New("Ключ OpenAI недоступен в системном хранилище")
	}
	if path == "/chat/completions" && model == "gpt-6-luna" && len(tools) > 0 && len(args["reasoning_effort"]) > 0 {
		return s.openAI.lunaChat(ctx, key, args)
	}
	return s.openAI.request(ctx, key, path[1:], payload)
}
