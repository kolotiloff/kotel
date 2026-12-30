package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
)

const (
	teamAIPath    = "/v1/team/inference"
	networkAIPath = "/v1/network/inference"
	TeamSourceTTL = 20 * time.Second
)

var teamSourceID = regexp.MustCompile("^ta-[a-f0-9]{32}$")
var endpointToken = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9._-]{0,63}$")

func IsTeamSource(id string) bool { return teamSourceID.MatchString(id) }

// Only the gateway knows the member key. Device identities are scoped to
// that membership and cannot be used as ordinary paired task destinations.
func sourceID(member, device string) string { return "ta-" + hash(member + "/" + device)[:32] }

// TeamProjectEndpoint accepts only project operations. It cannot carry a
// completion request, an agent invocation or credentials.
const TeamProjectEndpoint = "kotel-project-v1"
const TeamProjectPath = "/project/v1"

func ProjectTag(target, project string) string { return hash(target + "/" + project) }

type TeamSource struct {
	Projects []string             `json:"project_tags,omitempty"`
	ID       string               `json:"id"`
	Name     string               `json:"name"`
	Agents   []TeamAgent          `json:"agents,omitempty"`
	Models   []PresenceLocalModel `json:"local_models,omitempty"`
}
type TeamAgent struct {
	Agent  string   `json:"agent"`
	Models []string `json:"models"`
}
type teamEntry struct {
	source TeamSource
	member string
	seen   time.Time
}
type teamDirectory struct {
	sync.Mutex
	entries map[string]teamEntry
	hub     *modelProxyHub
}

func (s TeamSource) Valid() bool {
	if len(s.Projects) > 256 || slices.ContainsFunc(s.Projects, func(v string) bool { return !hexKey.MatchString(v) }) {
		return false
	}
	if !IsTeamSource(s.ID) || !validDeviceName(s.Name) || len(s.Agents) > 4 || len(s.Models) > 32 {
		return false
	}
	for _, a := range s.Agents {
		if !slices.Contains([]string{"codex", "antigravity", "cursor", "claude"}, a.Agent) || len(a.Models) == 0 || len(a.Models) > 128 {
			return false
		}
		for _, m := range a.Models {
			if m == "" || len(m) > 256 || strings.ContainsAny(m, "\r\n\x00") {
				return false
			}
		}
	}
	for _, m := range s.Models {
		if m.ID == TeamProjectEndpoint || !endpointToken.MatchString(m.ID) || strings.HasPrefix(m.ID, "workspace-") || len(m.AgentIDs) > 0 || m.ShareScope != "team" || len(m.Model) > 256 || len(m.Name) > 256 {
			return false
		}
	}
	return true
}

// Strip disabled offers from older peers without dropping their local models.
func AllowedTeamSources(sources []TeamSource) []TeamSource {
	out := sources[:0]
	for _, s := range sources {
		s.Agents = slices.DeleteFunc(s.Agents, func(a TeamAgent) bool { return !cloudaccess.Split(a.Agent, true) })
		if len(s.Models)+len(s.Agents)+len(s.Projects) > 0 {
			out = append(out, s)
		}
	}
	return out
}

func (s TeamSource) offers(endpoint string) bool {
	if endpoint == TeamProjectEndpoint {
		return len(s.Projects) > 0
	}
	for _, a := range s.Agents {
		if cloudaccess.Split(a.Agent, true) && endpoint == "workspace-"+a.Agent+"-"+s.ID {
			return true
		}
	}
	for _, m := range s.Models {
		if endpoint == m.ID {
			return true
		}
	}
	return false
}

func (b *Broker) activeMember(id string) bool {
	var ok bool
	return b.db.QueryRow("SELECT EXISTS(SELECT 1 FROM team_members WHERE id=? AND revoked=0)", id).Scan(&ok) == nil && ok
}

// Take one membership snapshot per catalog exchange, independent of the
// number of computers. No database I/O while holding the directory lock.
func (b *Broker) teamMembers() (map[string]bool, error) {
	rows, err := b.db.Query("SELECT id FROM team_members WHERE revoked=0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	active := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		active[id] = true
	}
	return active, rows.Err()
}

func (d *teamDirectory) exchange(member string, offer TeamSource, active map[string]bool, now time.Time) ([]TeamSource, bool) {
	d.Lock()
	defer d.Unlock()
	var peers []TeamSource
	for k, e := range d.entries {
		if now.Sub(e.seen) > TeamSourceTTL || !active[e.member] {
			delete(d.entries, k)
			continue
		}
		if e.member != member {
			peers = append(peers, e.source)
		}
	}
	offer.Agents = slices.DeleteFunc(offer.Agents, func(a TeamAgent) bool { return !cloudaccess.Split(a.Agent, true) })
	if len(offer.Agents)+len(offer.Models)+len(offer.Projects) == 0 {
		delete(d.entries, offer.ID)
	} else if len(d.entries) < 256 || d.entries[offer.ID].member == member {
		d.entries[offer.ID] = teamEntry{offer, member, now}
	} else {
		return nil, false
	}
	// Requests without a reply must not sit in the queue until the stream
	// timeout after a host leaves, goes offline, or withdraws an endpoint.
	d.hub.mu.Lock()
	defer d.hub.mu.Unlock()
	for id, p := range d.hub.active {
		if !active[p.job.FromPeer] || !d.entries[p.host].source.offers(p.job.EndpointID) {
			delete(d.hub.active, id)
			p.cancelled = true
			close(p.streamReady)
		}
	}
	return peers, true
}

func (b *Broker) handleTeamAI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var member string
	device := r.Header.Get("X-Device")
	if !ok || !hexKey.MatchString(device) || b.db.QueryRow("SELECT id FROM team_members WHERE key_hash=? AND revoked=0", hash(key)).Scan(&member) != nil {
		w.WriteHeader(403)
		return
	}
	id := sourceID(member, device)
	if r.Header.Get("X-Source") != id {
		w.WriteHeader(409)
		return
	}
	d := &b.teamAI
	switch r.Header.Get("X-Action") {
	case "sync":
		var offer TeamSource
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&offer) != nil || offer.ID != id || !offer.Valid() {
			w.WriteHeader(400)
			return
		}
		active, err := b.teamMembers()
		if err != nil || !active[member] {
			w.WriteHeader(403)
			return
		}
		peers, ok := d.exchange(member, offer, active, time.Now())
		if !ok {
			w.WriteHeader(429)
			return
		}
		slices.SortFunc(peers, func(a, b TeamSource) int { return strings.Compare(a.ID, b.ID) })
		writeJSON(w, 200, peers)
	case "poll", "poll-now":
		var p *modelProxyPending
		if r.Header.Get("X-Action") == "poll-now" {
			// The forwarding host has no waiting slot. Still serve queued work.
			var ready bool
			if p, ready = d.hub.dequeue(r.Context(), id); !ready {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		} else {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(modelHostPollTimeout))
			p = b.pollJob(w, r, d.hub, id)
			if p == nil {
				return
			}
		}
		if !b.activeMember(member) || !b.activeMember(p.job.FromPeer) {
			w.WriteHeader(403)
			return
		}
		writeJSON(w, 200, p.job)
	case "reply":
		ticket := r.Header.Get("X-Request")
		d.hub.mu.Lock()
		p := d.hub.active[ticket]
		d.hub.mu.Unlock()
		if p == nil || p.host != id || !b.activeMember(p.job.FromPeer) {
			w.WriteHeader(http.StatusGone)
			return
		}
		d.hub.serveReply(w, r, id, ticket)
	case "request":
		var j ModelProxyJob
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, modelProxyMaxBody+4096)).Decode(&j) != nil || !j.ValidTeamRequest() {
			w.WriteHeader(400)
			return
		}
		target := r.Header.Get("X-Target")
		d.Lock()
		e := d.entries[target]
		d.Unlock()
		if e.member == member || time.Since(e.seen) > TeamSourceTTL || !e.source.offers(j.EndpointID) || !b.activeMember(e.member) {
			w.WriteHeader(403)
			return
		}
		// Bind project requests to the authenticated device, never a caller's label.
		j.FromPeer = member
		j.ProjectDevice, j.ProjectNetwork = "", ""
		if j.EndpointID == TeamProjectEndpoint {
			var raw string
			var sender TeamOffer
			if b.db.QueryRow("SELECT COALESCE(offer,'') FROM team_members WHERE id=? AND revoked=0", member).Scan(&raw) == nil && json.Unmarshal([]byte(raw), &sender) == nil && validDeviceName(sender.Network) {
				j.ProjectNetwork = sender.Network
			}
			j.ProjectDevice = id
		}
		j.RequestID = randomProxyID()
		d.hub.serveRequest(w, r, target, j)
	default:
		w.WriteHeader(400)
	}
}

func (j ModelProxyJob) ValidTeamRequest() bool {
	if j.EndpointID == TeamProjectEndpoint {
		return j.Method == http.MethodPost && j.Subpath == TeamProjectPath && len(j.Body) > 0 && len(j.Body) <= 2<<20
	}
	// Reserve only the split route, not ordinary local IDs such as workspace-1.
	if suffix, found := strings.CutPrefix(j.EndpointID, "workspace-"); found {
		if provider, source, ok := strings.Cut(suffix, "-"); ok && IsTeamSource(source) && !cloudaccess.Split(provider, true) {
			return false
		}
	}
	if !endpointToken.MatchString(j.EndpointID) {
		return false
	}
	switch j.Subpath {
	case "/chat/completions", "/v1/chat/completions":
		return j.Method == http.MethodPost && len(j.Body) > 0 && len(j.Body) <= modelProxyMaxBody
	case "/models", "/v1/models":
		return j.Method == http.MethodGet && len(j.Body) == 0
	}
	return false
}

// The same narrow request travels through the local broker on a paired PC.
// Never forward caller cookies, authorization, a URL or an arbitrary path.
func aiCall(ctx context.Context, address, fp, key, path string, h http.Header, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", "https://"+address+path, body)
	if err != nil {
		return nil, err
	}
	for _, k := range []string{"X-Device", "X-Action", "X-Source", "X-Target", "X-Request", "X-Model-Status", "Content-Type"} {
		req.Header.Set(k, h.Get(k))
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client := pinnedStreamClient(fp)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client.Do(req)
}

func (b *Broker) forwardAI(ctx context.Context, device string, h http.Header, body io.Reader) (*http.Response, error) {
	c, err := b.teamConnection()
	if err != nil || c.Key == "" || c.Leaving {
		return nil, ErrNetworkChanged
	}
	h.Set("X-Device", hash(device))
	if h.Get("X-Source") != sourceID(c.ID(), hash(device)) {
		return nil, ErrNetworkChanged
	}
	return aiCall(ctx, c.Address, c.Fingerprint, c.Key, teamAIPath, h, body)
}

func (b *Broker) handleNetworkAI(w http.ResponseWriter, r *http.Request) {
	d, ok := b.authorized(w, r)
	if !ok {
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	// Forwarded waits occupy a connection here as well as at the gateway.
	if r.Header.Get("X-Action") == "poll" {
		release := b.polls.reserve(r)
		if release == nil {
			r.Header.Set("X-Action", "poll-now")
		} else {
			defer release()
		}
	}
	if r.Header.Get("X-Action") == "identity" {
		c, err := b.teamConnection()
		if err != nil || c.Key == "" || c.Leaving {
			w.WriteHeader(404)
			return
		}
		writeJSON(w, 200, sourceID(c.ID(), hash(d.ID)))
		return
	}
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(modelStreamTimeout)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	resp, err := b.forwardAI(ctx, d.ID, r.Header, r.Body)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(resp.StatusCode)
	ForwardModelBody(w, resp.Body)
}

type TeamChannel struct {
	Network Network
	Self    string
}

func (s *Service) TeamChannel(ctx context.Context, n Network) (TeamChannel, error) {
	ch := TeamChannel{Network: n}
	c, err := s.TeamConnection()
	if err != nil {
		return ch, err
	}
	if c.Key != "" && !c.Leaving {
		ch.Self = sourceID(c.ID(), hash(n.Self))
	} else if n.Self != HostPeer {
		resp, err := s.teamCall(ctx, ch, "identity", http.Header{}, nil)
		if err != nil {
			return ch, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			_ = json.NewDecoder(io.LimitReader(resp.Body, 256)).Decode(&ch.Self)
		}
	}
	if !IsTeamSource(ch.Self) {
		return ch, ErrNetworkChanged
	}
	return ch, nil
}

func (s *Service) teamCall(ctx context.Context, ch TeamChannel, action string, h http.Header, body io.Reader) (*http.Response, error) {
	h.Set("X-Action", action)
	h.Set("X-Source", ch.Self)
	s.mu.Lock()
	n, ok := s.networkLocked()
	if !ok || n != ch.Network {
		s.mu.Unlock()
		return nil, ErrNetworkChanged
	}
	if b := s.broker; b != nil {
		s.mu.Unlock()
		return b.forwardAI(ctx, n.Self, h, body)
	}
	c := *s.member
	s.mu.Unlock()
	return aiCall(ctx, c.Address, c.Fingerprint, c.DeviceKey, networkAIPath, h, body)
}

func (s *Service) SyncSources(ctx context.Context, ch TeamChannel, offer TeamSource) ([]TeamSource, error) {
	raw, err := json.Marshal(offer)
	if err != nil {
		return nil, err
	}
	resp, err := s.teamCall(ctx, ch, "sync", http.Header{}, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var peers []TeamSource
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&peers) != nil || len(peers) > 256 {
		return nil, errTeam
	}
	for _, p := range peers {
		if !p.Valid() || p.ID == ch.Self {
			return nil, errTeam
		}
	}
	return AllowedTeamSources(peers), nil
}

func (s *Service) PollTeamJob(ctx context.Context, ch TeamChannel) (*ModelProxyJob, error) {
	ctx, cancel := context.WithTimeout(ctx, modelHostPollTimeout)
	defer cancel()
	resp, err := s.teamCall(ctx, ch, "poll", http.Header{}, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 204 {
		return nil, nil
	}
	var j ModelProxyJob
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, modelProxyMaxBody+4096)).Decode(&j) != nil || !j.ValidTeamRequest() || !teamMemberID.MatchString(j.FromPeer) || (j.EndpointID == TeamProjectEndpoint && !IsTeamSource(j.ProjectDevice)) || len(j.RequestID) != 24 {
		return nil, errTeam
	}
	return &j, nil
}

func (s *Service) ReplyTeam(ctx context.Context, ch TeamChannel, id string, status int, ct string, body io.Reader) error {
	h := http.Header{}
	h.Set("X-Request", id)
	h.Set("Content-Type", ct)
	h.Set("X-Model-Status", strconv.Itoa(status))
	resp, err := s.teamCall(ctx, ch, "reply", h, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("команда не приняла ответ")
	}
	return nil
}

func (s *Service) RequestTeam(ctx context.Context, ch TeamChannel, target string, j ModelProxyJob) (*http.Response, error) {
	if !IsTeamSource(target) || !j.ValidTeamRequest() {
		return nil, errTeam
	}
	h := http.Header{}
	h.Set("X-Target", target)
	raw, err := json.Marshal(j)
	if err != nil {
		return nil, err
	}
	return s.teamCall(ctx, ch, "request", h, bytes.NewReader(raw))
}
