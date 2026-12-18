package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Share only scoped project tags, never folder paths or subscription details.
func (s *Supervisor) teamOffer(ch broker.TeamChannel) broker.TeamSource {
	name, _ := s.store.ComputerName()
	if !broker.ValidTeamName(name) {
		name = "Kotel"
	}
	offer := broker.TeamSource{ID: ch.Self, Name: name}
	if s.store.TeamProjectPolicy(ch.Self) != "deny" {
		if projects, err := s.store.Projects(); err == nil {
			for _, p := range projects {
				if p.Folder != "" && len(offer.Projects) < 256 {
					offer.Projects = append(offer.Projects, broker.ProjectTag(ch.Self, p.Name))
				}
			}
		}
	}
	for _, m := range s.modelsForMembership(ch.Self) {
		if !localagent.AllowsTeam(m.ShareScope) || m.Model == "" || strings.HasPrefix(m.Model, "/") || strings.Contains(m.Model, "\\") {
			continue
		}
		m.Shared = true
		m.ShareScope = "team"
		m.AgentIDs = nil
		m.ActiveTasks = 0
		m.BusyQueue = 0
		offer.Models = append(offer.Models, m)
	}
	if s.store.ShareTeamCloud(ch.Self) {
		agents, _, _ := s.store.Presence()
		for _, a := range agents {
			if _, ok := s.scopedLauncher(a, ch.Self); ok {
				offer.Agents = append(offer.Agents, broker.TeamAgent{Agent: a.Agent, Models: a.Models})
			}
		}
	}
	if len(offer.Models)+len(offer.Agents)+len(offer.Projects) == 0 {
		offer.Name = "Kotel"
	}
	return offer
}

func (s *Supervisor) syncTeamSources(ctx context.Context) (broker.TeamChannel, bool) {
	n, ok := s.server.Network()
	if !ok {
		return broker.TeamChannel{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ch, err := s.server.TeamChannel(ctx, n)
	if err != nil {
		return broker.TeamChannel{}, false
	}
	offer := s.teamOffer(ch)
	old := s.store.TeamCatalog()
	peers, err := s.server.SyncSources(ctx, ch, offer)
	changed := old.Channel != ch || !reflect.DeepEqual(old.Inventory, peers)
	if err != nil || ((changed || time.Since(old.Seen) >= broker.TeamSourceTTL/2) && s.store.SaveTeamCatalog(ch, peers) != nil) {
		return broker.TeamChannel{}, false
	}
	if changed {
		s.notifyLocalSettings()
	}
	return ch, len(offer.Models)+len(offer.Agents)+len(offer.Projects) > 0
}

func (s *Supervisor) runTeamSources(ctx context.Context) {
	catalogVisible := s.store.TeamCatalog().Channel.Self != ""
	var active broker.TeamChannel
	var stop context.CancelFunc
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	for ctx.Err() == nil {
		ch, serve := s.syncTeamSources(ctx)
		if ch.Self != "" {
			catalogVisible = true
		} else if catalogVisible && s.store.TeamCatalog().Channel.Self == "" {
			// Expiration has no incoming message to refresh the model picker.
			catalogVisible = false
			s.notifyLocalSettings()
		}
		if stop != nil && (!serve || active != ch) {
			stop()
			stop = nil
		}
		if serve && stop == nil {
			active = ch
			stop = s.startTeamPoll(ctx, ch)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *Supervisor) startTeamPoll(ctx context.Context, ch broker.TeamChannel) context.CancelFunc {
	poll, stop := context.WithCancel(ctx)
	s.bg.Add(1)
	go func() { defer s.bg.Done(); s.pollTeamSources(poll, ch) }()
	return stop
}

func (s *Supervisor) pollTeamSources(ctx context.Context, ch broker.TeamChannel) {
	// Bound parallel work even if other member networks send a burst of jobs.
	slots := make(chan struct{}, 4)
	for ctx.Err() == nil {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		j, err := s.server.PollTeamJob(ctx, ch)
		if j == nil {
			<-slots
			if err != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(2 * time.Second):
				}
			}
			continue
		}
		s.bg.Add(1)
		go func() {
			defer s.bg.Done()
			defer func() { <-slots }()
			job, cancel := context.WithTimeout(ctx, 10*time.Minute)
			defer cancel()
			if j.EndpointID == broker.TeamProjectEndpoint {
				s.serveTeamProject(job, ch, *j)
				return
			}
			s.serveInference(job, ch.Network, *j, ch.Self)
		}()
	}
}

func (s *Supervisor) replyInference(ctx context.Context, n broker.Network, team, id string, status int, ct string, body io.Reader) error {
	if team != "" {
		return s.server.ReplyTeam(ctx, broker.TeamChannel{Network: n, Self: team}, id, status, ct, body)
	}
	return s.server.StreamModelProxyReply(ctx, n, id, status, ct, body)
}

// Team inference is bound to the selected model. Do not pass through engine
// management, file URLs, backend options, or an inventory of private models.
func teamModelRequest(ep localagent.EndpointConfig, job *broker.ModelProxyJob) bool {
	if !job.ValidTeamRequest() || ep.Mode == localagent.EndpointModeNetworkProxy || !localagent.AllowsTeam(ep.ShareScope) || ep.Model == "" {
		return false
	}
	if job.Method == http.MethodGet {
		return true
	}
	var req localagent.ChatRequest
	if json.Unmarshal(job.Body, &req) != nil || req.Model != ep.Model || len(req.Messages) == 0 {
		return false
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return false
	}
	job.Body = raw
	return true
}

func modelList(model string) io.Reader {
	raw, _ := json.Marshal(map[string]any{"data": []any{map[string]string{"id": model}}})
	return bytes.NewReader(raw)
}
