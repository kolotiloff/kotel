package supervisor

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/zalando/go-keyring"
)

// The personal broker authenticates peers. Seal to a one-use recipient key
// so even retained mailbox bodies cannot be used as API credentials.
const copyKind = "openai_key_copy_v1"

type copyFrame struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Step   string `json:"step"`
	Public []byte `json:"public,omitempty"`
	Sealed []byte `json:"sealed,omitempty"`
}

func (f copyFrame) op() string { return "oa-copy:" + f.Step + ":" + f.ID }

type copyRoute struct {
	Network      broker.Network
	From, To, ID string
}

func (r copyRoute) cipher(private *ecdh.PrivateKey, public []byte) (cipher.AEAD, error) {
	peer, err := ecdh.X25519().NewPublicKey(public)
	if err != nil {
		return nil, err
	}
	shared, err := private.ECDH(peer)
	if err != nil {
		return nil, err
	}
	defer clear(shared)
	// Self is different on the two hosts. Bind both ordered identities instead.
	info, _ := json.Marshal([]string{copyKind, r.Network.BrokerID, r.From, r.To, r.ID})
	key, err := hkdf.Key(sha256.New, shared, nil, string(info), 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

type copyChallenge struct {
	private  *ecdh.PrivateKey
	revision string
	expires  time.Time
}
type copyRequest struct {
	route         copyRoute
	name          string
	token         string // Desktop only. Never sent to MCP or the peer.
	decision      chan bool
	ready, result chan copyFrame
}
type copyState struct {
	sync.Mutex
	outgoing *copyRequest
	incoming map[copyRoute]copyChallenge
}

func (s *Supervisor) personalPeer(n broker.Network, peer string) bool {
	if s.server == nil || peer == "" || peer == n.Self || broker.IsTeamSource(peer) {
		return false
	}
	current, ok := s.server.Network()
	return ok && current == n && s.store.ReportMember(n.BrokerID, n.Self, peer)
}

func (s *Supervisor) copyTarget(n broker.Network, computer string) (broker.Peer, error) {
	id, self, err := s.resolvePeerTarget(computer)
	if err != nil || self || !s.personalPeer(n, id) {
		return broker.Peer{}, core.ErrRejected
	}
	var target broker.Peer
	for _, p := range s.server.Status().Peers {
		if strings.EqualFold(p.ID, computer) || strings.EqualFold(p.Name, computer) {
			if target.ID != "" {
				return broker.Peer{}, errors.New("Уточните идентификатор компьютера")
			}
			target = p
		}
	}
	if target.ID != id || target.Age < 0 || target.Age >= 60 {
		return broker.Peer{}, errors.New("Выберите компьютер в сети")
	}
	return target, nil
}
func (s *Supervisor) sendCopy(ctx context.Context, n broker.Network, to string, f copyFrame) error {
	if ctx.Err() != nil || !s.personalPeer(n, to) {
		return core.ErrRejected
	}
	f.Kind = copyKind
	raw, _ := json.Marshal(f)
	send, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.server.Send(send, n, to, f.op(), raw)
}

func (s *Supervisor) copyPending() string {
	state := &s.openAI.copies
	state.Lock()
	defer state.Unlock()
	if req := state.outgoing; req != nil && req.token != "" {
		return req.route.ID
	}
	return ""
}

// Only the authenticated desktop settings route can answer this prompt.
// There is intentionally no coordinator tool for the decision.
func (s *Supervisor) copyDialog(action, id, token string, approve bool) (any, error) {
	state := &s.openAI.copies
	state.Lock()
	defer state.Unlock()
	req := state.outgoing
	if req == nil || req.token == "" || id != req.route.ID {
		return nil, core.ErrRejected
	}
	if action == "copy-pending" {
		return map[string]string{"token": req.token, "name": req.name, "peer": req.route.To}, nil
	}
	if token != req.token {
		return nil, core.ErrRejected
	}
	req.token = ""
	req.decision <- approve
	return true, nil
}

func (s *Supervisor) RequestOpenAICopy(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct{ Computer string }
	if json.Unmarshal(raw, &in) != nil || s.server == nil {
		return nil, core.ErrRejected
	}
	n, ok := s.server.Network()
	if !ok {
		return nil, core.ErrRejected
	}
	computer := strings.TrimSpace(in.Computer)
	peer, err := s.copyTarget(n, computer)
	if err != nil {
		return nil, err
	}
	source, err := s.store.OpenAISettings()
	if err != nil || source.KeyRef == "" {
		return nil, errors.New("На этом компьютере нет сохранённого API-ключа OpenAI")
	}
	id := apiID()
	req := &copyRequest{route: copyRoute{n, n.Self, peer.ID, id}, name: peer.Name, decision: make(chan bool, 1), ready: make(chan copyFrame, 1), result: make(chan copyFrame, 1)}
	state := &s.openAI.copies
	state.Lock()
	if state.outgoing != nil {
		state.Unlock()
		return nil, errors.New("Уже запрошено копирование ключа")
	}
	state.outgoing = req
	state.Unlock()
	defer func() {
		state.Lock()
		state.outgoing = nil
		state.Unlock()
		s.notifyLocalSettings()
	}()
	if s.sendCopy(ctx, n, peer.ID, copyFrame{ID: id, Step: "prepare"}) != nil {
		return nil, errors.New("Не удалось запросить копирование")
	}
	var ready copyFrame
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(15 * time.Second):
		return nil, errors.New("Нет ответа. Проверьте подключение и версию Котла на получателе. Ключ не отправлен.")
	case ready = <-req.ready:
	}
	if ready.Step == "exists" {
		return nil, errors.New("На выбранном компьютере уже сохранён ключ OpenAI. Он остался без изменений.")
	}
	if ready.Step != "ready" || len(ready.Public) != 32 {
		return nil, core.ErrRejected
	}
	state.Lock()
	req.token = apiID()
	state.Unlock()
	s.notifyLocalSettings()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(90 * time.Second):
		return nil, errors.New("Время подтверждения в Котле истекло. Ключ не отправлен.")
	case approved := <-req.decision:
		if !approved {
			return nil, errors.New("Копирование отменено")
		}
	}
	current, err := s.copyTarget(n, computer)
	if err != nil || current.ID != peer.ID || current.Name != peer.Name || ctx.Err() != nil {
		return nil, core.ErrRejected
	}
	frame, err := s.sealCopy(req.route, source, ready.Public)
	if err != nil {
		return nil, err
	}
	unknown := errors.New("Сохранение ключа не подтверждено. Проверьте настройки получателя перед повтором.")
	if s.sendCopy(ctx, n, peer.ID, frame) != nil {
		return nil, unknown
	}
	select {
	case <-ctx.Done():
		return nil, unknown
	case <-time.After(40 * time.Second):
		return nil, unknown
	case reply := <-req.result:
		if reply.Step != "saved" {
			return nil, errors.New("Получатель не смог проверить и сохранить ключ OpenAI")
		}
		return map[string]any{"computer": peer.ID, "provider": "openai", "enabled": true, "copied": true}, nil
	}
}

func (s *Supervisor) sealCopy(r copyRoute, source core.OpenAISettings, public []byte) (copyFrame, error) {
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return copyFrame{}, err
	}
	box, err := r.cipher(private, public)
	if err != nil {
		return copyFrame{}, core.ErrRejected
	}
	s.openAI.mu.Lock()
	defer s.openAI.mu.Unlock()
	now, err := s.store.OpenAISettings()
	if err != nil || now.Revision != source.Revision || now.KeyRef != source.KeyRef {
		return copyFrame{}, core.ErrRejected
	}
	secret, err := keyring.Get(keyService, source.KeyRef)
	if err != nil || !validOpenAIKey(secret) {
		return copyFrame{}, errors.New("Не удалось прочитать ключ OpenAI")
	}
	return copyFrame{ID: r.ID, Step: "install", Public: private.PublicKey().Bytes(), Sealed: box.Seal(nil, nil, []byte(secret), nil)}, nil
}

func (s *Supervisor) handleKeyCopy(n broker.Network, m broker.Message) (bool, error) {
	if len(m.Body) > 2048 {
		return false, nil
	}
	var f copyFrame
	if json.Unmarshal(m.Body, &f) != nil || f.Kind != copyKind {
		return false, nil
	}
	fresh, err := s.store.ConsumeSharedChatDelivery(n.BrokerID, m.Seq)
	if err != nil || !fresh {
		return true, err
	}
	if _, err := hex.DecodeString(f.ID); err != nil || len(f.ID) != 32 || m.OpID != f.op() || !s.personalPeer(n, m.From) {
		return true, nil
	}
	state := &s.openAI.copies
	switch f.Step {
	case "prepare", "install":
		r := copyRoute{n, m.From, n.Self, f.ID}
		s.bg.Add(1)
		go func() {
			defer s.bg.Done()
			reply := s.receiveCopy(r, f)
			_ = s.sendCopy(s.ctx, n, m.From, reply)
		}()
	case "ready", "exists", "refused", "saved", "failed":
		state.Lock()
		defer state.Unlock()
		if req := state.outgoing; req != nil && req.route == (copyRoute{n, n.Self, m.From, f.ID}) {
			ch := req.ready
			if f.Step == "saved" || f.Step == "failed" {
				ch = req.result
			}
			select {
			case ch <- f:
			default:
			}
		}
	}
	return true, nil
}

func (s *Supervisor) receiveCopy(r copyRoute, f copyFrame) copyFrame {
	state := &s.openAI.copies
	if f.Step == "prepare" {
		reply := copyFrame{ID: r.ID, Step: "refused"}
		old, err := s.store.OpenAISettings()
		if err != nil {
			return reply
		}
		if old.KeyRef != "" {
			reply.Step = "exists"
			return reply
		}
		state.Lock()
		defer state.Unlock()
		if state.incoming == nil {
			state.incoming = make(map[copyRoute]copyChallenge)
		}
		for k, v := range state.incoming {
			if time.Now().After(v.expires) {
				delete(state.incoming, k)
			}
		}
		if _, ok := state.incoming[r]; ok || len(state.incoming) >= 16 {
			return reply
		}
		key, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			return reply
		}
		const lifetime = 2 * time.Minute
		expires := time.Now().Add(lifetime)
		state.incoming[r] = copyChallenge{key, old.Revision, expires}
		time.AfterFunc(lifetime, func() {
			state.Lock()
			defer state.Unlock()
			if state.incoming[r].expires == expires {
				delete(state.incoming, r)
			}
		})
		reply.Public, reply.Step = key.PublicKey().Bytes(), "ready"
		return reply
	}
	reply := copyFrame{ID: r.ID, Step: "failed"}
	state.Lock()
	challenge, ok := state.incoming[r]
	delete(state.incoming, r)
	state.Unlock()
	if !ok || time.Now().After(challenge.expires) || !s.personalPeer(r.Network, r.From) {
		return reply
	}
	box, err := r.cipher(challenge.private, f.Public)
	if err != nil {
		return reply
	}
	key, err := box.Open(nil, nil, f.Sealed, nil)
	if err != nil {
		return reply
	}
	defer clear(key)
	if !validOpenAIKey(string(key)) {
		return reply
	}
	// The local save path checks the original empty-slot revision under its
	// mutex, validates against OpenAI, and verifies the OS keyring readback.
	payload, _ := json.Marshal(map[string]any{"action": "save", "key": string(key), "revision": challenge.revision, "enabled": true, "harness": "kotel"})
	defer clear(payload)
	ctx, cancel := context.WithTimeout(s.ctx, 25*time.Second)
	defer cancel()
	if _, err := s.ConfigureOpenAI(ctx, payload); err == nil {
		reply.Step = "saved"
	}
	return reply
}
