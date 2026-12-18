package broker

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
)

// Older brokers reject new presence fields. Ask only upgraded members over
// the existing paired channel. These hints never authorize a CLI launch.
const WorkspaceCapabilities = "workspace-capabilities-"

type WorkspaceSupport struct {
	NativeTools bool              `json:"native_tools,omitempty"`
	Version     string            `json:"version"`
	Providers   []string          `json:"providers"`
	Harnesses   map[string]string `json:"harnesses,omitempty"`
}

// Carry only the two names rejected by the older broker. The IDs and
// harnesses are already part of this peer's personal network inventory.
func (p Presence) WorkspaceSupport() WorkspaceSupport {
	support := WorkspaceSupport{Version: p.Version, NativeTools: p.Ready != nil && p.Ready.NativeTools}
	for _, a := range p.Agents {
		if a.SplitWorkspace && a.Authenticated {
			support.Providers = append(support.Providers, a.Agent)
		}
	}
	for _, a := range p.LocalAgents {
		if extendedHarness(a.Harness) {
			if support.Harnesses == nil {
				support.Harnesses = make(map[string]string)
			}
			support.Harnesses[a.ID] = a.Harness
		}
	}
	return support
}

type workspaceHint struct {
	WorkspaceSupport
	network  Network
	computer string
	expires  time.Time
}

func (s *Service) LegacyWorkspaceRoster() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.legacyWorkspaceRosterLocked()
}

// Older brokers also drop local harness names when no cloud capability
// is advertised. Those metadata requests are independent of cloud grants.
func (s *Service) legacyWorkspaceRosterLocked() bool {
	now := time.Now()
	return s.member != nil && s.broker == nil && (now.Before(s.workspaceSkip) || now.Before(s.extendedHarnessSkip))
}

func workspaceCandidate(p Peer) bool {
	order, known := buildinfo.CompareVersions(p.Version, "1.0.43")
	return (buildinfo.LegacyBuild(p.Version) >= 307 || known && order >= 0) &&
		p.Age >= 0 && p.Age <= 45 && p.Ready != nil && p.Ready.Accept && !p.Ready.LauncherDisabled && !p.UpdatePending
}

func (s *Service) applyWorkspaceHint(p *Peer) {
	h, ok := s.workspaceHints[p.ID]
	if !ok || !s.legacyWorkspaceRosterLocked() || !time.Now().Before(h.expires) ||
		!workspaceCandidate(*p) || p.Version != h.Version || p.Computer != h.computer {
		return
	}
	if n, ok := s.networkLocked(); !ok || h.network != n {
		return
	}
	if len(h.Harnesses) > 0 {
		p.LocalAgents = slices.Clone(p.LocalAgents)
		for i, a := range p.LocalAgents {
			if runner := h.Harnesses[a.ID]; a.Harness == "" && extendedHarness(runner) {
				p.LocalAgents[i].Harness = runner
			}
		}
	}
	if p.Ready.WorkspaceTools || !time.Now().Before(s.workspaceSkip) {
		return
	}
	ready := *p.Ready
	ready.NativeTools = h.NativeTools
	ready.WorkspaceTools = true
	p.Ready = &ready
	p.Agents = slices.Clone(p.Agents)
	for i, a := range p.Agents {
		p.Agents[i].SplitWorkspace = a.Authenticated && slices.Contains(h.Providers, a.Agent)
	}
}

func (s *Service) RefreshWorkspaceHints(ctx context.Context, n Network) bool {
	if !s.LegacyWorkspaceRoster() {
		return false
	}
	peers := s.Status().Peers
	next := make(map[string]workspaceHint)
	for _, p := range peers {
		if !workspaceCandidate(p) || p.ID == n.Self {
			continue
		}
		support, ok := s.queryWorkspace(ctx, n, p.ID)
		if ok && support.Version == p.Version {
			next[p.ID] = workspaceHint{support, n, p.Computer, time.Now().Add(45 * time.Second)}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if current, ok := s.networkLocked(); !ok || current != n || ctx.Err() != nil {
		return false
	}
	changed := len(s.workspaceHints) != len(next)
	for id, h := range next {
		prev := s.workspaceHints[id]
		if prev.network != n || prev.computer != h.computer || prev.Version != h.Version || prev.NativeTools != h.NativeTools || !slices.Equal(prev.Providers, h.Providers) || !maps.Equal(prev.Harnesses, h.Harnesses) || !time.Now().Before(prev.expires) {
			changed = true
		}
	}
	s.workspaceHints = next
	return changed
}

func (s *Service) queryWorkspace(ctx context.Context, n Network, id string) (WorkspaceSupport, bool) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var support WorkspaceSupport
	r, err := s.DoModelProxy(ctx, n, id, WorkspaceCapabilities+n.BrokerID, http.MethodGet, "/capabilities", nil)
	if err != nil {
		return support, false
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return support, false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &support) != nil || support.Version == "" {
		return WorkspaceSupport{}, false
	}
	return support, true
}
