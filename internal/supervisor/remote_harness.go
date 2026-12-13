package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const installHarnessAction = "install_harness"

func validHarnessRequest(m broker.Message, req remoteLocalModelMsg) bool {
	_, allowed := localagent.HarnessPackages[req.Harness]
	// Expire delivery independently of the (much longer) installation budget.
	return allowed && req.ShareScope == "" && req.EndpointID == "" && !req.Force && req.Result == nil && validSharedChatRequest(m, "lmodel-req:", req.ID, 15*time.Second)
}

func (s *Supervisor) installRequestedHarness(ctx context.Context, id string) LocalModelOpResult {
	result := LocalModelOpResult{Harness: id}
	if _, err := s.installHarness(ctx, id); err != nil {
		result.Error = err.Error()
		return result
	}
	result.Version, _ = localagent.ResolveHarness(filepath.Join(s.root, "harnesses"), id, "")
	result.OK = result.Version != ""
	if !result.OK {
		result.Error = "Не удалось подтвердить установленную версию"
	}
	return result
}

// Only the local coordinator control socket can originate a request. The
// destination picks the package, version, runtime, and installation directory.
func (s *Supervisor) RemoteHarnessInstallControl(ctx context.Context, payload json.RawMessage) (any, error) {
	var in struct {
		Computer string `json:"computer"`
		Harness  string `json:"harness"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	computer := strings.TrimSpace(in.Computer)
	if _, ok := localagent.HarnessPackages[in.Harness]; !ok || computer == "" {
		return nil, errors.New("укажите компьютер и поддерживаемый Harness")
	}
	peer, self, err := s.resolveOnlineTarget(computer)
	if err != nil {
		return nil, err
	}
	if self {
		result := s.installRequestedHarness(ctx, in.Harness)
		result.Computer = "self"
		if !result.OK {
			return nil, errors.New(result.Error)
		}
		return result, nil
	}
	return s.exchangeRemoteLocalModel(ctx, peer, remoteLocalModelMsg{
		Kind: localModelRequestKind, Action: installHarnessAction, Harness: in.Harness,
	}, 5*time.Minute+45*time.Second)
}
