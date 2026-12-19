package supervisor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/journal"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const (
	localModelRequestKind = "local_model_request"
	localModelReplyKind   = "local_model_reply"
	localModelLoadWait    = 190 * time.Second
	localModelUnloadWait  = 45 * time.Second
	localModelDrainWindow = 20 * time.Second
)

// Only the managed llama.cpp launch path applies the placement selector.
// An external API can retain a hidden form default that says nothing about its host.
func modelPlacement(ep localagent.EndpointConfig) string {
	if ep.Mode != localagent.EndpointModeManaged || ep.Engine != localagent.EngineLlamaCpp {
		return ""
	}
	switch ep.MemoryMode {
	case "":
		return localagent.MemoryVRAM
	case localagent.MemoryVRAM, localagent.MemoryVRAMKVRAM, localagent.MemoryVRAMRAM, localagent.MemoryRAM:
		return ep.MemoryMode
	}
	return ""
}

// Use the launch default only for engines that receive the context argument.
// An API with no explicit budget leaves the server capacity unknown.
func modelContextWindow(ep localagent.EndpointConfig) int {
	if ep.Mode == localagent.EndpointModeManaged && ep.Engine != localagent.EngineOllama {
		return localagent.EffectiveContextWindow(ep.ContextWindow)
	}
	return max(0, ep.ContextWindow)
}

type NetworkLocalModelAgent struct {
	DefaultHarness bool   `json:"default_harness,omitempty"`
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	Harness        string `json:"harness,omitempty"`
	HarnessName    string `json:"harness_name,omitempty"`
}

// Bind only within one computer and retain ID order even for older peers.
func modelAgentDetails(ids []string, agents map[string]NetworkLocalModelAgent) []NetworkLocalModelAgent {
	var out []NetworkLocalModelAgent
	for _, id := range ids {
		a := agents[id]
		a.ID = id
		if a.Harness == "kotel" {
			a.HarnessName = "Kotel Harness"
		} else {
			a.HarnessName = localagent.HarnessPackages[a.Harness].Name
		}
		out = append(out, a)
	}
	return out
}

// NetworkLocalModel represents a local model on this computer or on a paired
// computer in My Network (T-455 Stage 4).
type NetworkLocalModel struct {
	ContextWindow   int                      `json:"context_window,omitempty"`
	MemoryMode      string                   `json:"memory_mode,omitempty"`
	ReasoningLevels string                   `json:"reasoning_levels,omitempty"`
	Computer        string                   `json:"computer"`
	ComputerName    string                   `json:"computer_name"`
	IsSelf          bool                     `json:"is_self"`
	Online          bool                     `json:"online"`
	ID              string                   `json:"id"`
	Name            string                   `json:"name"`
	Engine          string                   `json:"engine,omitempty"`
	Model           string                   `json:"model,omitempty"`
	Mode            string                   `json:"mode,omitempty"`
	State           string                   `json:"state"`
	AutoLoadBlocked bool                     `json:"auto_load_blocked,omitempty"`
	Shared          bool                     `json:"shared,omitempty"`
	ShareScope      string                   `json:"share_scope,omitempty"`
	ActiveTasks     int                      `json:"active_tasks,omitempty"`
	BusyQueue       int                      `json:"busy_queue,omitempty"`
	Agents          []NetworkLocalModelAgent `json:"agents,omitempty"`
	AgentIDs        []string                 `json:"agent_ids,omitempty"`
	AffectedTasks   []core.LocalModelTaskRef `json:"affected_tasks,omitempty"`
}

// LocalModelOpResult is returned by local and remote model and harness operations.
type LocalModelOpResult struct {
	ShareScope      string                   `json:"share_scope,omitempty"`
	Harness         string                   `json:"harness,omitempty"`
	Version         string                   `json:"version,omitempty"`
	OK              bool                     `json:"ok"`
	Computer        string                   `json:"computer,omitempty"`
	EndpointID      string                   `json:"endpoint_id,omitempty"`
	Loaded          bool                     `json:"loaded,omitempty"`
	Unloaded        bool                     `json:"unloaded,omitempty"`
	AutoLoadBlocked bool                     `json:"auto_load_blocked,omitempty"`
	AffectedTasks   []core.LocalModelTaskRef `json:"affected_tasks,omitempty"`
	Error           string                   `json:"error,omitempty"`
}

type remoteLocalModelMsg struct {
	ShareScope string              `json:"share_scope,omitempty"`
	Harness    string              `json:"harness,omitempty"`
	Kind       string              `json:"kind"`
	ID         string              `json:"id"`
	Action     string              `json:"action,omitempty"`
	EndpointID string              `json:"endpoint_id,omitempty"`
	Force      bool                `json:"force,omitempty"`
	Result     *LocalModelOpResult `json:"result,omitempty"`
}

type remoteLocalModelWaiter struct {
	broker string
	peer   string
	reply  chan remoteLocalModelMsg
}

type remoteLocalModelState struct {
	mu      sync.Mutex
	pending map[string]remoteLocalModelWaiter
}

func randomOpToken() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *Supervisor) buildPresenceLocalModels() []broker.PresenceLocalModel {
	return s.modelsForMembership(s.store.TeamCatalog().Channel.Self)
}
func (s *Supervisor) modelsForMembership(self string) []broker.PresenceLocalModel {
	sharing := s.store.ModelSharing(self)
	eps, err := s.store.ListLocalEndpoints()
	if err != nil || len(eps) == 0 {
		return nil
	}
	tasks, err := s.store.ActiveLocalTasksByEndpoint()
	if err != nil {
		return nil
	}
	agents, _ := s.store.ListLocalAgents()
	agentsByEP := map[string][]string{}
	for _, a := range agents {
		if a.Disabled {
			continue
		}
		agentsByEP[a.EndpointID] = append(agentsByEP[a.EndpointID], a.ID)
	}
	out := make([]broker.PresenceLocalModel, 0, len(eps))
	resolve := s.engineResolver(nil)
	for _, ep := range eps {
		if len(out) >= 32 {
			break
		}
		if ep.Mode == localagent.EndpointModeNetworkProxy || (ep.Mode == localagent.EndpointModeManaged && resolve(ep) == "") {
			continue
		}
		rt := s.LocalModelRuntime(ep)
		state := rt.State
		if ep.Mode != localagent.EndpointModeManaged && ep.BaseURL != "" {
			state = "remote"
		}
		active := tasks[ep.ID]
		scope := sharing.Scope(ep.Mode, localagent.NormalizeShareScope(ep.ShareScope, ep.SharedWithNetwork))
		out = append(out, broker.PresenceLocalModel{
			ID:              ep.ID,
			Name:            ep.Name,
			ReasoningLevels: ep.ReasoningLevels,
			MemoryMode:      modelPlacement(ep),
			ContextWindow:   modelContextWindow(ep),
			Engine:          ep.Engine,
			Model:           ep.Model,
			Mode:            ep.Mode,
			State:           state,
			AutoLoadBlocked: !ep.CanAutoLoad(),
			Shared:          scope != localagent.ShareScopeLocal,
			ShareScope:      scope,
			ActiveTasks:     len(active),
			AgentIDs:        agentsByEP[ep.ID],
		})
	}
	return out
}

// ListNetworkLocalModels returns local models on this computer and on all
// paired computers in My Network, optionally filtered to one computer ID or name.
func (s *Supervisor) ListNetworkLocalModels(computerFilter string) ([]NetworkLocalModel, error) {
	return s.networkLocalModels(computerFilter, true)
}

func (s *Supervisor) networkLocalModels(computerFilter string, includeSelf bool) ([]NetworkLocalModel, error) {
	filter := strings.TrimSpace(computerFilter)
	selfID := ""
	selfName := "Этот компьютер"
	if s.server != nil {
		if net, ok := s.server.Network(); ok && net.Self != "" {
			selfID = net.Self
		}
	}
	if selfID == "" {
		if cid, err := s.store.ComputerID(); err == nil && cid != "" {
			selfID = cid
		} else {
			selfID = "self"
		}
	}
	if name, err := s.store.ComputerName(); err == nil && name != "" {
		selfName = name
	}

	matchesFilter := func(id, name string) bool {
		if filter == "" {
			return true
		}
		return strings.EqualFold(id, filter) || strings.EqualFold(name, filter)
	}

	var out []NetworkLocalModel
	if includeSelf && (matchesFilter(selfID, selfName) || strings.EqualFold(filter, "self") || strings.EqualFold(filter, "local")) {
		eps, err := s.store.ListLocalEndpoints()
		if err != nil {
			return nil, err
		}
		var tasks map[string][]core.LocalModelTaskRef
		if len(eps) > 0 {
			tasks, err = s.store.ActiveLocalTasksByEndpoint()
			if err != nil {
				return nil, err
			}
		}
		agents, err := s.store.ListLocalAgents()
		if err != nil {
			return nil, err
		}
		details := map[string]NetworkLocalModelAgent{}
		agentsByEP := map[string][]string{}
		for _, a := range agents {
			if a.Disabled {
				continue
			}
			h := a.Harness
			if h == "" {
				h = "kotel"
			}
			details[a.ID] = NetworkLocalModelAgent{Name: a.Name, Harness: h, DefaultHarness: a.DefaultHarness}
			agentsByEP[a.EndpointID] = append(agentsByEP[a.EndpointID], a.ID)
		}
		resolve := s.engineResolver(nil)
		sharing := s.store.ModelSharing(s.store.TeamCatalog().Channel.Self)
		for _, ep := range eps {
			if ep.Mode == localagent.EndpointModeNetworkProxy || (ep.Mode == localagent.EndpointModeManaged && resolve(ep) == "") {
				continue
			}
			rt := s.LocalModelRuntime(ep)
			state := rt.State
			if ep.Mode != localagent.EndpointModeManaged && ep.BaseURL != "" {
				state = "remote"
			}
			active := tasks[ep.ID]
			scope := sharing.Scope(ep.Mode, ep.ShareScope)
			out = append(out, NetworkLocalModel{
				Computer:        selfID,
				ComputerName:    selfName,
				IsSelf:          true,
				Online:          true,
				ID:              ep.ID,
				Name:            ep.Name,
				ReasoningLevels: ep.ReasoningLevels,
				MemoryMode:      modelPlacement(ep),
				ContextWindow:   modelContextWindow(ep),
				Engine:          ep.Engine,
				Model:           ep.Model,
				Mode:            ep.Mode,
				State:           state,
				AutoLoadBlocked: !ep.CanAutoLoad(),
				Shared:          scope != localagent.ShareScopeLocal,
				ShareScope:      scope,
				ActiveTasks:     len(active),
				AgentIDs:        agentsByEP[ep.ID],
				Agents:          modelAgentDetails(agentsByEP[ep.ID], details),
				AffectedTasks:   active,
			})
		}
	}

	if s.server != nil {
		ranks, err := s.store.PeerModelRanks()
		if err != nil {
			return nil, err
		}
		status := s.server.Status()
		for _, src := range s.store.TeamCatalog().Sources {
			status.Peers = append(status.Peers, broker.Peer{ID: src.ID, Name: src.Name, LocalModels: src.Models})
		}
		for _, p := range status.Peers {
			if p.ID == selfID {
				continue
			}
			if !matchesFilter(p.ID, p.Name) {
				continue
			}
			online := p.Age >= 0 && p.Age < 60
			start := len(out)
			details := map[string]NetworkLocalModelAgent{}
			for _, a := range p.LocalAgents {
				if a.NetworkEndpoint == "" {
					details[a.ID] = NetworkLocalModelAgent{Name: a.Name, Harness: a.Harness, DefaultHarness: a.DefaultHarness}
				}
			}
			for _, lm := range p.LocalModels {
				out = append(out, NetworkLocalModel{
					Computer:        p.ID,
					ComputerName:    p.Name,
					IsSelf:          false,
					Online:          online,
					ID:              lm.ID,
					Name:            lm.Name,
					ReasoningLevels: lm.ReasoningLevels,
					MemoryMode:      lm.MemoryMode,
					ContextWindow:   lm.ContextWindow,
					Engine:          lm.Engine,
					Model:           lm.Model,
					Mode:            lm.Mode,
					State:           lm.State,
					AutoLoadBlocked: lm.AutoLoadBlocked,
					Shared:          broker.IsTeamSource(p.ID) || localagent.AllowsMyNetwork(localagent.NormalizeShareScope(lm.ShareScope, lm.Shared)),
					ShareScope:      localagent.NormalizeShareScope(lm.ShareScope, lm.Shared),
					ActiveTasks:     lm.ActiveTasks,
					BusyQueue:       lm.BusyQueue,
					AgentIDs:        lm.AgentIDs,
					Agents:          modelAgentDetails(lm.AgentIDs, details),
				})
			}
			orderNetworkModels(out[start:], ranks[p.ID])
		}
	}
	return out, nil
}

func orderNetworkModels(models []NetworkLocalModel, ranks map[string]int) {
	if len(ranks) == 0 {
		return
	}
	rank := func(i int) int {
		if n, ok := ranks[models[i].ID]; ok {
			return n
		}
		return len(ranks)
	}
	sort.SliceStable(models, func(i, j int) bool { return rank(i) < rank(j) })
}

// resolvePeerTarget resolves a computer name or ID to a paired peer ID.
// Returns ("", true, nil) when targeting this computer.
func (s *Supervisor) resolvePeerTarget(computer string) (peerID string, isSelf bool, err error) {
	target := strings.TrimSpace(computer)
	if broker.IsTeamSource(target) {
		return "", false, fmt.Errorf("управлять компьютером команды нельзя")
	}
	if target == "" || strings.EqualFold(target, "self") || strings.EqualFold(target, "local") {
		return "", true, nil
	}
	selfName, _ := s.store.ComputerName()
	selfCID, _ := s.store.ComputerID()
	if strings.EqualFold(target, selfName) || (selfCID != "" && strings.EqualFold(target, selfCID)) {
		return "", true, nil
	}
	if s.server == nil {
		return "", false, fmt.Errorf("компьютер %q недоступен: сеть Котла не подключена", target)
	}
	net, ok := s.server.Network()
	if !ok {
		return "", false, fmt.Errorf("компьютер %q недоступен: сеть Котла не подключена", target)
	}
	if strings.EqualFold(target, net.Self) {
		return "", true, nil
	}
	for _, p := range s.server.Status().Peers {
		if strings.EqualFold(p.ID, target) || strings.EqualFold(p.Name, target) {
			if p.ID == net.Self {
				return "", true, nil
			}
			return p.ID, false, nil
		}
	}
	return "", false, fmt.Errorf("компьютер %q не найден в моей сети", target)
}

// UnloadLocalModelWithDrain unloads a local managed model on this computer and
// sets AutoLoadBlocked=true so new tasks do not automatically reload it while
// another GPU workload is active. By default (force=false) it waits for active
// tasks using this model to finish (drain); if they are still running after the
// drain window, it returns them without killing them so the caller can decide
// whether to explicitly cancel (force=true).
func (s *Supervisor) wakeNetwork() {
	select {
	case s.networkWake <- struct{}{}:
	default:
	}
}

func (s *Supervisor) findLocalEndpoint(endpointID string) (localagent.EndpointConfig, error) {
	ep, ok, err := s.store.LocalEndpoint(endpointID)
	if err == nil && !ok {
		err = fmt.Errorf("локальная модель %q не найдена", endpointID)
	}
	return ep, err
}

func (s *Supervisor) UnloadLocalModelWithDrain(ctx context.Context, endpointID string, force bool) (LocalModelOpResult, error) {
	ep, err := s.findLocalEndpoint(endpointID)
	if err != nil {
		return LocalModelOpResult{OK: false, EndpointID: endpointID, Error: err.Error()}, err
	}
	affected, err := s.store.ActiveTasksForLocalEndpoint(ep.ID)
	if err != nil {
		return LocalModelOpResult{OK: false, EndpointID: ep.ID, Error: err.Error()}, err
	}

	// Block automatic reloads immediately so new queued tasks do not start using
	// the model while we are draining.
	if err := s.store.SetLocalEndpointAutoLoadBlocked(ep.ID, true); err != nil {
		return LocalModelOpResult{OK: false, EndpointID: ep.ID, Error: err.Error()}, err
	}

	if len(affected) > 0 {
		if force {
			for _, ref := range affected {
				_, _ = s.store.CancelTask(ref.TaskID)
			}
			s.wakeTaskDispatch()
			// Give workers a brief window to observe cancellation and exit cleanly.
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				rem, err := s.store.ActiveTasksForLocalEndpoint(ep.ID)
				if err != nil {
					return LocalModelOpResult{OK: false, EndpointID: ep.ID, AutoLoadBlocked: true, AffectedTasks: affected, Error: err.Error()}, err
				}
				if len(rem) == 0 {
					break
				}
				select {
				case <-ctx.Done():
					return LocalModelOpResult{OK: false, EndpointID: ep.ID, AffectedTasks: rem, Error: ctx.Err().Error()}, ctx.Err()
				case <-time.After(250 * time.Millisecond):
				}
			}
		} else {
			drainDeadline := time.Now().Add(localModelDrainWindow)
			if dl, ok := ctx.Deadline(); ok && dl.Before(drainDeadline) {
				drainDeadline = dl
			}
			for time.Now().Before(drainDeadline) {
				rem, err := s.store.ActiveTasksForLocalEndpoint(ep.ID)
				if err != nil {
					return LocalModelOpResult{OK: false, EndpointID: ep.ID, AutoLoadBlocked: true, AffectedTasks: affected, Error: err.Error()}, err
				}
				if len(rem) == 0 {
					affected = nil
					break
				}
				affected = rem
				select {
				case <-ctx.Done():
					return LocalModelOpResult{
						OK:              false,
						EndpointID:      ep.ID,
						AutoLoadBlocked: true,
						AffectedTasks:   affected,
						Error:           "ожидание завершения активных задач отменено",
					}, ctx.Err()
				case <-time.After(500 * time.Millisecond):
				}
			}
			if len(affected) > 0 {
				msg := fmt.Sprintf("модель используется активными задачами (%d); дождитесь их завершения или повторите с явной отменой (force=true)", len(affected))
				return LocalModelOpResult{
					OK:              false,
					EndpointID:      ep.ID,
					AutoLoadBlocked: true,
					AffectedTasks:   affected,
					Error:           msg,
				}, errors.New(msg)
			}
		}
	}

	if _, err := s.UnloadLocalModel(ctx, ep.ID, force); err != nil {
		return LocalModelOpResult{OK: false, EndpointID: ep.ID, AutoLoadBlocked: true, Error: err.Error()}, err
	}
	s.wakeNetwork()
	return LocalModelOpResult{
		OK:              true,
		EndpointID:      ep.ID,
		Unloaded:        true,
		AutoLoadBlocked: true,
		AffectedTasks:   affected,
	}, nil
}

// LoadLocalModelOp clears AutoLoadBlocked and loads a managed local model on
// this computer, waiting until its health endpoint responds.
func (s *Supervisor) LoadLocalModelOp(ctx context.Context, endpointID string) (LocalModelOpResult, error) {
	if _, err := s.LoadLocalModel(ctx, endpointID); err != nil {
		return LocalModelOpResult{OK: false, EndpointID: endpointID, Error: err.Error()}, err
	}
	s.wakeNetwork()
	return LocalModelOpResult{
		OK:              true,
		EndpointID:      endpointID,
		Loaded:          true,
		AutoLoadBlocked: false,
	}, nil
}

// RemoteUnloadLocalModel unloads a local model on this computer or on any
// paired computer in My Network.
func (s *Supervisor) RemoteUnloadLocalModel(ctx context.Context, computer, endpointID string, force bool) (LocalModelOpResult, error) {
	peerID, isSelf, err := s.resolvePeerTarget(computer)
	if err != nil {
		return LocalModelOpResult{OK: false, Computer: computer, EndpointID: endpointID, Error: err.Error()}, err
	}
	if isSelf {
		res, err := s.UnloadLocalModelWithDrain(ctx, endpointID, force)
		res.Computer = "self"
		return res, err
	}
	return s.exchangeRemoteLocalModel(ctx, peerID, remoteLocalModelMsg{
		Kind:       localModelRequestKind,
		Action:     "unload",
		EndpointID: strings.TrimSpace(endpointID),
		Force:      force,
	}, localModelUnloadWait)
}

// RemoteLoadLocalModel loads a local model on this computer or on any paired
// computer in My Network.
func (s *Supervisor) RemoteLoadLocalModel(ctx context.Context, computer, endpointID string) (LocalModelOpResult, error) {
	peerID, isSelf, err := s.resolvePeerTarget(computer)
	if err != nil {
		return LocalModelOpResult{OK: false, Computer: computer, EndpointID: endpointID, Error: err.Error()}, err
	}
	if isSelf {
		res, err := s.LoadLocalModelOp(ctx, endpointID)
		res.Computer = "self"
		return res, err
	}
	return s.exchangeRemoteLocalModel(ctx, peerID, remoteLocalModelMsg{
		Kind:       localModelRequestKind,
		Action:     "load",
		EndpointID: strings.TrimSpace(endpointID),
	}, localModelLoadWait)
}

func (s *Supervisor) exchangeRemoteLocalModel(ctx context.Context, peer string, req remoteLocalModelMsg, wait time.Duration) (LocalModelOpResult, error) {
	if s.server == nil {
		err := errors.New("сеть Котла не подключена")
		return LocalModelOpResult{OK: false, Computer: peer, EndpointID: req.EndpointID, Error: err.Error()}, err
	}
	network, ok := s.server.Network()
	if !ok {
		err := errors.New("сеть Котла не подключена")
		return LocalModelOpResult{OK: false, Computer: peer, EndpointID: req.EndpointID, Error: err.Error()}, err
	}
	if req.Action == installHarnessAction || req.Action == modelAccessAction {
		if !s.store.ReportMember(network.BrokerID, network.Self, peer) {
			return LocalModelOpResult{}, errors.New("компьютер недоступен в моей сети")
		}
		id, err := core.NewSessionUUID()
		if err != nil {
			return LocalModelOpResult{}, err
		}
		req.ID = id
	} else {
		req.ID = randomOpToken()
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return LocalModelOpResult{OK: false, Computer: peer, EndpointID: req.EndpointID, Error: err.Error()}, err
	}

	waiter := remoteLocalModelWaiter{
		broker: network.BrokerID,
		peer:   peer,
		reply:  make(chan remoteLocalModelMsg, 1),
	}
	s.remoteModels.mu.Lock()
	if s.remoteModels.pending == nil {
		s.remoteModels.pending = make(map[string]remoteLocalModelWaiter)
	}
	s.remoteModels.pending[req.ID] = waiter
	s.remoteModels.mu.Unlock()
	defer func() {
		s.remoteModels.mu.Lock()
		delete(s.remoteModels.pending, req.ID)
		s.remoteModels.mu.Unlock()
	}()

	callCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if err := s.server.Send(callCtx, network, peer, "lmodel-req:"+req.ID, raw); err != nil {
		return LocalModelOpResult{OK: false, Computer: peer, EndpointID: req.EndpointID, Error: err.Error()}, err
	}
	s.wakeNetwork()

	select {
	case msg := <-waiter.reply:
		if msg.Result == nil {
			err := errors.New("удалённый компьютер вернул пустой ответ")
			return LocalModelOpResult{OK: false, Computer: peer, EndpointID: req.EndpointID, Error: err.Error()}, err
		}
		res := *msg.Result
		res.Computer = peer
		if req.Action == installHarnessAction && res.OK && (res.Harness != req.Harness || res.Version == "") {
			return LocalModelOpResult{}, errors.New("установка не подтверждена. Проверьте версию на выбранном компьютере")
		}
		if req.Action == modelAccessAction && res.OK && (res.EndpointID != req.EndpointID || res.ShareScope != req.ShareScope) {
			return LocalModelOpResult{}, errors.New("компьютер не подтвердил изменение доступа к выбранной модели")
		}
		if !res.OK {
			if (req.Action == modelAccessAction || req.Action == installHarnessAction) && strings.HasPrefix(res.Error, "неизвестное действие") {
				return res, errors.New("обновите Котёл на выбранном компьютере для этой операции")
			}
			return res, errors.New(res.Error)
		}
		return res, nil
	case <-callCtx.Done():
		err := fmt.Errorf("удалённый компьютер %s не ответил вовремя (%v)", peer, callCtx.Err())
		return LocalModelOpResult{OK: false, Computer: peer, EndpointID: req.EndpointID, Error: err.Error()}, err
	}
}

// handleRemoteLocalModel processes incoming mailbox messages for remote local
// model load/unload operations. Returns handled=true if the message belonged to
// this protocol (and advances the durable inbox cursor).
func (s *Supervisor) handleRemoteLocalModel(ctx context.Context, n broker.Network, m broker.Message) (bool, error) {
	var msg remoteLocalModelMsg
	if json.Unmarshal(m.Body, &msg) != nil {
		return false, nil
	}
	if msg.Kind != localModelRequestKind && msg.Kind != localModelReplyKind {
		return false, nil
	}
	fresh, err := s.store.ConsumeSharedChatDelivery(n.BrokerID, m.Seq)
	if err != nil || !fresh {
		return true, err
	}
	if msg.Kind == localModelReplyKind {
		s.remoteModels.mu.Lock()
		w, ok := s.remoteModels.pending[msg.ID]
		s.remoteModels.mu.Unlock()
		if ok && w.broker == n.BrokerID && w.peer == m.From {
			select {
			case w.reply <- msg:
			default:
			}
		}
		return true, nil
	}

	// Handle incoming request asynchronously so the network loop stays responsive.
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		var res LocalModelOpResult
		switch msg.Action {
		case modelAccessAction:
			if !validModelAccessRequest(m, msg) || !s.store.ReportMember(n.BrokerID, n.Self, m.From) {
				return
			}
			res = s.setModelAccess(msg.EndpointID, msg.ShareScope)
		case installHarnessAction:
			if !validHarnessRequest(m, msg) || !s.store.ReportMember(n.BrokerID, n.Self, m.From) {
				return
			}
			res = s.installRequestedHarness(s.ctx, msg.Harness)
		case "unload":
			opCtx, cancel := context.WithTimeout(s.ctx, localModelUnloadWait)
			defer cancel()
			r, err := s.UnloadLocalModelWithDrain(opCtx, msg.EndpointID, msg.Force)
			if err != nil && r.Error == "" {
				r.Error = err.Error()
			}
			res = r
		case "load":
			opCtx, cancel := context.WithTimeout(s.ctx, localModelLoadWait)
			defer cancel()
			r, err := s.LoadLocalModelOp(opCtx, msg.EndpointID)
			if err != nil && r.Error == "" {
				r.Error = err.Error()
			}
			res = r
		default:
			res = LocalModelOpResult{OK: false, EndpointID: msg.EndpointID, Error: "неизвестное действие: " + msg.Action}
		}
		reply := remoteLocalModelMsg{
			Kind:       localModelReplyKind,
			ID:         msg.ID,
			EndpointID: msg.EndpointID,
			Result:     &res,
		}
		raw, err := json.Marshal(reply)
		if err != nil {
			return
		}
		sendCtx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
		defer cancel()
		if err := s.server.Send(sendCtx, n, m.From, "lmodel-rep:"+msg.ID, raw); err != nil {
			journal.Printf("remote local model reply to %s failed: %v", m.From, err)
		}
	}()
	return true, nil
}

// ListNetworkLocalModelsControl wraps ListNetworkLocalModels for the control protocol.
func (s *Supervisor) ListNetworkLocalModelsControl(computer string) (any, error) {
	return s.ListNetworkLocalModels(computer)
}

// RemoteLoadLocalModelControl handles control requests to load a local model on
// this computer or any paired computer in My Network.
func (s *Supervisor) RemoteLoadLocalModelControl(ctx context.Context, payload json.RawMessage) (any, error) {
	var in struct {
		Computer string `json:"computer"`
		ModelID  string `json:"model_id"`
		ID       string `json:"id"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	epID := strings.TrimSpace(in.ModelID)
	if epID == "" {
		epID = strings.TrimSpace(in.ID)
	}
	if epID == "" {
		return nil, errors.New("model_id is required")
	}
	return s.RemoteLoadLocalModel(ctx, in.Computer, epID)
}

// RemoteUnloadLocalModelControl handles control requests to unload a local model
// (draining active tasks by default, or cancelling if force=true) on this
// computer or any paired computer in My Network.
func (s *Supervisor) RemoteUnloadLocalModelControl(ctx context.Context, payload json.RawMessage) (any, error) {
	var in struct {
		Computer string `json:"computer"`
		ModelID  string `json:"model_id"`
		ID       string `json:"id"`
		Force    bool   `json:"force"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	epID := strings.TrimSpace(in.ModelID)
	if epID == "" {
		epID = strings.TrimSpace(in.ID)
	}
	if epID == "" {
		return nil, errors.New("model_id is required")
	}
	return s.RemoteUnloadLocalModel(ctx, in.Computer, epID, in.Force)
}
