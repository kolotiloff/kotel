package supervisor

import (
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
)

const signInKind = "cli_sign_in_v1"

// Only the status crosses the coordinator boundary. Browser challenges live
// in memory on the two personal computers, never in the installation table.
type signInStatus struct {
	ID       string `json:"request_id"`
	Agent    string `json:"agent"`
	Computer string `json:"computer"`
	State    string `json:"state"`
	Version  string `json:"version,omitempty"`
}
type signInFrame struct {
	Kind           string
	ID             string
	Agent          string
	Step           string
	Public, Sealed []byte
}

func (f signInFrame) op() string { return "login:" + f.ID + ":" + f.Step }

type signInFlow struct {
	route copyRoute
	agent string
	inbox chan signInFrame
}
type signInPrompt struct {
	URL, DeviceCode string
}
type signInRequest struct {
	signInFlow
	status      signInStatus
	name, token string
	prompt      signInPrompt
	answer      chan string
	cancel      context.CancelFunc
}
type signInService struct {
	sync.Mutex
	outgoing *signInRequest
	incoming map[string]*signInFlow
	recent   []signInStatus
}

func (s *Supervisor) InstallAndSignIn(raw json.RawMessage) (any, error) {
	var in struct{ Computer, Agent, RequestID string }
	if json.Unmarshal(raw, &in) != nil {
		return nil, core.ErrRejected
	}
	service := &s.signIns
	service.Lock()
	defer service.Unlock()
	if in.RequestID != "" {
		if r := service.outgoing; r != nil && r.status.ID == in.RequestID {
			return r.status, nil
		}
		for _, status := range service.recent {
			if status.ID == in.RequestID {
				return status, nil
			}
		}
		return nil, errors.New("Запрос входа недоступен. Проверьте состояние агента на выбранном компьютере.")
	}
	if !core.IsAgentCLI(in.Agent) || in.Computer == "" || s.server == nil {
		return nil, core.ErrRejected
	}
	n, ok := s.server.Network()
	if !ok {
		return nil, core.ErrRejected
	}
	peer, err := s.copyTarget(n, in.Computer)
	if err != nil {
		return nil, err
	}
	if prev := service.outgoing; prev != nil {
		if prev.route.Network == n && prev.route.To == peer.ID && prev.agent == in.Agent {
			return prev.status, nil
		}
		return nil, errors.New("Сначала завершите текущий вход в агент")
	}
	id, err := s.store.RequestAgentInstall(peer.ID, in.Agent)
	if err != nil {
		return nil, err
	}
	s.WakeCLIQueues()
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Minute)
	r := &signInRequest{
		signInFlow: signInFlow{route: copyRoute{n, n.Self, peer.ID, id}, agent: in.Agent, inbox: make(chan signInFrame, 3)},
		status:     signInStatus{ID: "signin-" + id, Computer: peer.ID, Agent: in.Agent, State: "installing"},
		name:       peer.Name, answer: make(chan string, 1), cancel: cancel,
	}
	service.outgoing = r
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		defer cancel()
		outcome := s.awaitSignIn(ctx, r)
		service.Lock()
		if ctx.Err() == context.Canceled {
			outcome = "cancelled"
		}
		r.status.State = outcome
		service.recent = append(service.recent, r.status)
		if len(service.recent) > 32 {
			service.recent = service.recent[1:]
		}
		service.outgoing = nil
		service.Unlock()
		s.notifyLocalSettings()
	}()
	return r.status, nil
}

func (s *Supervisor) signInPending() string {
	s.signIns.Lock()
	defer s.signIns.Unlock()
	if r := s.signIns.outgoing; r != nil && r.token != "" {
		return r.status.ID
	}
	return ""
}

func (s *Supervisor) SignInDialog(raw json.RawMessage) (any, error) {
	var in struct{ Action, ID, Token, Code string }
	if json.Unmarshal(raw, &in) != nil {
		return nil, core.ErrRejected
	}
	s.signIns.Lock()
	defer s.signIns.Unlock()
	r := s.signIns.outgoing
	if r == nil || r.token == "" || r.status.ID != in.ID || !s.personalPeer(r.route.Network, r.route.To) {
		return nil, core.ErrRejected
	}
	if in.Action == "view" {
		return map[string]any{"token": r.token, "computer": r.name, "peer": r.route.To, "provider": adapters.ProviderTitle(r.agent), "device": r.prompt.DeviceCode, "paste": needsLoginCode(r.agent)}, nil
	}
	if in.Token != r.token {
		return nil, core.ErrRejected
	}
	switch in.Action {
	case "open":
		return r.prompt.URL, nil
	case "cancel":
		r.cancel()
	case "submit":
		if !needsLoginCode(r.agent) || !validLoginCode(in.Code) {
			return nil, core.ErrRejected
		}
		r.answer <- in.Code
		r.status.State = "verifying"
	default:
		return nil, core.ErrRejected
	}
	r.token = ""
	return true, nil
}

func (s *Supervisor) awaitSignIn(ctx context.Context, r *signInRequest) string {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "expired"
		case <-ticker.C:
		}
		st, err := s.store.AgentInstallStatus(r.route.ID)
		if err != nil {
			return "unknown"
		}
		if st.State == "running" || st.State == "waiting" {
			continue
		}
		if !st.CLIRegistered {
			return st.State
		}
		s.signIns.Lock()
		r.status.Version = st.Version
		r.status.State = "checking_login"
		s.signIns.Unlock()
		break
	}
	peer, err := s.copyTarget(r.route.Network, r.route.To)
	if err != nil || peer.Name != r.name {
		return "unknown"
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "failed"
	}
	if !s.sendSignIn(ctx, &r.signInFlow, r.route.To, "start", key.PublicKey().Bytes(), nil) {
		return "unknown"
	}
	wait := time.NewTimer(60 * time.Second)
	defer wait.Stop()
	var box cipher.AEAD
	for {
		select {
		case <-ctx.Done():
			s.sendSignIn(s.ctx, &r.signInFlow, r.route.To, "cancel", nil, nil)
			return "expired"
		case <-wait.C:
			s.sendSignIn(s.ctx, &r.signInFlow, r.route.To, "cancel", nil, nil)
			return "unconfirmed"
		case code := <-r.answer:
			if box == nil || !s.sendSignIn(ctx, &r.signInFlow, r.route.To, "code", nil, box.Seal(nil, nil, []byte(code), []byte("code"))) {
				return "unknown"
			}
		case f := <-r.inbox:
			switch f.Step {
			case "prompt":
				if box != nil {
					continue
				}
				box, err = r.cipher(key, f.Public)
				if err != nil {
					return "failed"
				}
				raw, err := box.Open(nil, nil, f.Sealed, []byte("prompt"))
				var prompt signInPrompt
				if err != nil || json.Unmarshal(raw, &prompt) != nil || !validLoginPrompt(r.agent, prompt) {
					return "failed"
				}
				s.signIns.Lock()
				r.token, r.prompt, r.status.State = apiID(), prompt, "waiting_for_owner"
				s.signIns.Unlock()
				wait.Reset(8 * time.Minute)
				s.notifyLocalSettings()
			case "ready", "failed", "expired", "busy", "unsupported", "unknown":
				return f.Step
			}
		}
	}
}

func (f *signInFlow) cipher(private *ecdh.PrivateKey, public []byte) (cipher.AEAD, error) {
	route := f.route
	route.ID = signInKind + ":" + f.agent + ":" + route.ID
	return route.cipher(private, public)
}

func (s *Supervisor) sendSignIn(ctx context.Context, r *signInFlow, to, step string, public, sealed []byte) bool {
	if ctx.Err() != nil || !s.personalPeer(r.route.Network, to) {
		return false
	}
	frame := signInFrame{Kind: signInKind, ID: r.route.ID, Agent: r.agent, Step: step, Public: public, Sealed: sealed}
	data, _ := json.Marshal(frame)
	send, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return s.server.Send(send, r.route.Network, to, frame.op(), data) == nil
}

func (s *Supervisor) handleSignIn(n broker.Network, m broker.Message) (bool, error) {
	if !strings.HasPrefix(m.OpID, "login:") || len(m.Body) > 32768 {
		return false, nil
	}
	var f signInFrame
	if json.Unmarshal(m.Body, &f) != nil || f.Kind != signInKind {
		return false, nil
	}
	fresh, err := s.store.ConsumeSharedChatDelivery(n.BrokerID, m.Seq)
	if err != nil || !fresh {
		return true, err
	}
	id, ok := strings.CutPrefix(f.ID, "install-")
	if _, err := hex.DecodeString(id); !ok || err != nil || len(id) != 32 || f.op() != m.OpID || !core.IsAgentCLI(f.Agent) || !s.personalPeer(n, m.From) {
		return true, nil
	}
	service := &s.signIns
	service.Lock()
	defer service.Unlock()
	route := copyRoute{n, m.From, n.Self, f.ID}
	var dest *signInFlow
	switch f.Step {
	case "start":
		if len(f.Public) != 32 || !s.store.ClaimInstallLogin(n.BrokerID, m.From, f.ID, f.Agent) {
			return true, nil
		}
		flow := &signInFlow{route: route, agent: f.Agent, inbox: make(chan signInFrame, 2)}
		if service.incoming == nil {
			service.incoming = make(map[string]*signInFlow)
		}
		busy := service.incoming[f.Agent] != nil
		if !busy {
			service.incoming[f.Agent] = flow
		}
		s.bg.Add(1)
		go func() {
			defer s.bg.Done()
			outcome := "busy"
			if !busy {
				outcome = s.runSignIn(flow, f.Public)
				service.Lock()
				delete(service.incoming, f.Agent)
				service.Unlock()
			}
			s.sendSignIn(s.ctx, flow, m.From, outcome, nil, nil)
		}()
		return true, nil
	case "code", "cancel":
		dest = service.incoming[f.Agent]
	default:
		route.From, route.To = n.Self, m.From
		if service.outgoing != nil {
			dest = &service.outgoing.signInFlow
		}
	}
	if dest != nil && dest.route == route && dest.agent == f.Agent {
		select {
		case dest.inbox <- f:
		default:
		}
	}
	return true, nil
}
