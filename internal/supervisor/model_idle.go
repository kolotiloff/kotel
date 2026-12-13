package supervisor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Count users on the specific process. A late release must not reset the
// timer of a replacement process for the same endpoint.
func (s *Supervisor) pinLoadedModel(id string) (string, func()) {
	s.localRT.mu.Lock()
	defer s.localRT.mu.Unlock()
	proc := s.localRT.procs[id]
	if proc == nil || proc.state != "loaded" || proc.baseURL == "" {
		return "", nil
	}
	proc.users++
	return proc.baseURL, func() {
		s.localRT.mu.Lock()
		defer s.localRT.mu.Unlock()
		proc.users--
		if proc.users == 0 {
			proc.idleSince = time.Now()
		}
	}
}

// All harnesses use the same managed runtime. Keep it resident for the
// entire task, trial or proxy stream, including pauses between local steps.
func (s *Supervisor) acquireManagedModel(ctx context.Context, ep localagent.EndpointConfig, limit time.Duration) (string, func(), error) {
	if ep.AutoLoadBlocked {
		return "", nil, errors.New(unloadedManagedModelMsg)
	}
	if url, release := s.pinLoadedModel(ep.ID); release != nil {
		return url, release, nil
	}
	if !ep.CanAutoLoad() {
		return "", nil, errors.New(unloadedManagedModelMsg)
	}
	loadCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if _, err := s.loadLocalModel(loadCtx, ep.ID, true); err != nil {
		return "", nil, fmt.Errorf("%s (%w)", unloadedManagedModelMsg, err)
	}
	url, release := s.pinLoadedModel(ep.ID)
	if release == nil {
		return "", nil, errors.New(unloadedManagedModelMsg)
	}
	return url, release, nil
}

func (s *Supervisor) runIdleModels(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			s.unloadIdleModels(now)
		}
	}
}

func (proc *managedEngineProc) idleAt(now time.Time) bool {
	return proc.state == "loaded" && proc.users == 0 && proc.idleTimeout > 0 &&
		!proc.idleSince.IsZero() && now.Sub(proc.idleSince) >= proc.idleTimeout
}

func (s *Supervisor) unloadIdleModels(now time.Time) {
	s.localRT.mu.Lock()
	var due []*managedEngineProc
	for _, proc := range s.localRT.procs {
		if proc.idleAt(now) {
			due = append(due, proc)
		}
	}
	s.localRT.mu.Unlock()
	if len(due) == 0 {
		return
	}
	// Include queued tasks and recovered workers. Unreadable bindings
	// cannot prove that the model is idle.
	tasks, err := s.store.ActiveLocalTasksByEndpoint()
	if err != nil {
		return
	}
	for _, proc := range due {
		id := proc.endpointID
		s.localRT.mu.Lock()
		if s.localRT.procs[id] != proc || !proc.idleAt(now) {
			s.localRT.mu.Unlock()
			continue
		}
		if len(tasks[id]) != 0 {
			proc.idleSince = now
			s.localRT.mu.Unlock()
			continue
		}
		proc.state = "unloading"
		proc.idleStopped = make(chan struct{})
		s.localRT.mu.Unlock()
		// An idle stop never sets the persistent manual override.
		err := stopManagedProc(proc)
		s.localRT.mu.Lock()
		close(proc.idleStopped)
		if s.localRT.procs[id] == proc {
			if err == nil {
				delete(s.localRT.procs, id)
			} else {
				proc.state = "error"
				proc.errMsg = err.Error()
			}
		}
		s.localRT.mu.Unlock()
		s.notifyEndpointChange()
	}
}
