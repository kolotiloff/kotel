package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const modelAccessAction = "set_local_model_access"

// Require a specific live target for administrative commands. Explicit IDs
// take precedence over names, and ambiguous names cannot pick a machine.
func (s *Supervisor) resolveOnlineTarget(computer string) (string, bool, error) {
	if computer == "" {
		return "", false, errors.New("укажите компьютер")
	}
	if strings.EqualFold(computer, "self") {
		return "", true, nil
	}
	name, _ := s.store.ComputerName()
	id, _ := s.store.ComputerID()
	if id != "" && strings.EqualFold(computer, id) {
		return "", true, nil
	}
	self := strings.EqualFold(computer, name)
	var peer string
	online := false
	if s.server != nil {
		if network, ok := s.server.Network(); ok {
			if strings.EqualFold(computer, network.Self) {
				return "", true, nil
			}
			peers := s.server.Status().Peers
			for _, p := range peers {
				if strings.EqualFold(computer, p.ID) {
					if p.Age < 0 || p.Age >= 60 {
						return "", false, errors.New("выбранный компьютер не в сети")
					}
					return p.ID, false, nil
				}
			}
			for _, p := range peers {
				if p.ID == network.Self || !strings.EqualFold(computer, p.Name) {
					continue
				}
				if self || peer != "" {
					return "", false, errors.New("имя компьютера неоднозначно. Укажите его идентификатор")
				}
				peer, online = p.ID, p.Age >= 0 && p.Age < 60
			}
		}
	}
	if !self && !online {
		return "", false, errors.New("выбранный компьютер не в сети")
	}
	return peer, self, nil
}

func validModelAccessRequest(m broker.Message, req remoteLocalModelMsg) bool {
	return strings.TrimSpace(req.EndpointID) != "" && localagent.ValidShareScope(req.ShareScope) &&
		req.Harness == "" && !req.Force && req.Result == nil && validSharedChatRequest(m, "lmodel-req:", req.ID, 15*time.Second)
}

func (s *Supervisor) setModelAccess(id, scope string) LocalModelOpResult {
	result := LocalModelOpResult{EndpointID: id}
	if ep, ok, err := s.store.LocalEndpoint(id); err == nil && ok && ep.Mode == localagent.EndpointModeManaged && scope != localagent.ShareScopeMyNetwork {
		result.Error = "Локальные модели доступны в своей сети. Доступ команды задаётся в разрешениях."
		return result
	}
	if err := s.store.SetLocalEndpointShareScope(id, scope); err != nil {
		result.Error = err.Error()
		return result
	}
	s.notifyEndpointChange()
	result.OK, result.ShareScope = true, scope
	return result
}

func (s *Supervisor) RemoteModelAccessControl(ctx context.Context, payload json.RawMessage) (any, error) {
	var in struct {
		Computer   string `json:"computer"`
		ModelID    string `json:"model_id"`
		ShareScope string `json:"share_scope"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(in.ModelID)
	if id == "" || !localagent.ValidShareScope(in.ShareScope) {
		return nil, errors.New("укажите модель и допустимый режим доступа")
	}
	peer, self, err := s.resolveOnlineTarget(strings.TrimSpace(in.Computer))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if self {
		result := s.setModelAccess(id, in.ShareScope)
		result.Computer = "self"
		if !result.OK {
			return nil, errors.New(result.Error)
		}
		return result, nil
	}
	return s.exchangeRemoteLocalModel(ctx, peer, remoteLocalModelMsg{
		Kind: localModelRequestKind, Action: modelAccessAction, EndpointID: id, ShareScope: in.ShareScope,
	}, 30*time.Second)
}
