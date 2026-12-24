package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/journal"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

type modelProxyState struct {
	native    map[nativeID]*nativeSession
	mu        sync.Mutex
	srv       *http.Server
	baseURL   string
	verifiers atomic.Int64
	token     string
	wake      chan struct{}
}

func (s *Supervisor) wakeModelProxy() {
	s.modelProxy.mu.Lock()
	ch := s.modelProxy.wake
	s.modelProxy.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Supervisor) hasSharedLocalModels() bool {
	// Keep polling for existing sessions while a replaced CLI is rechecked.
	s.modelProxy.mu.Lock()
	active := len(s.modelProxy.native) > 0
	s.modelProxy.mu.Unlock()
	if active {
		return true
	}
	if v, e := s.store.OpenAISettings(); e == nil && v.Enabled {
		return true
	}
	for _, provider := range workspaceProviders {
		if a, err := s.store.WorkspacePresence(provider); err == nil && s.agentAuthentication.confirmed(a, time.Now()) {
			if _, ok := s.workspaceLauncher(a); ok {
				return true
			}
		}
	}
	eps, err := s.store.ListLocalEndpoints()
	if err != nil {
		return false
	}
	for _, ep := range eps {
		if ep.Mode == localagent.EndpointModeManaged || ep.Mode == localagent.EndpointModeRemote && localagent.AllowsMyNetwork(ep.ShareScope) {
			return true
		}
	}
	return false
}

// runModelProxyHost long-polls the paired broker for incoming inference
// requests targeting local models shared with My Network or Team, and streams
// responses back from the local engine.
func (s *Supervisor) runModelProxyHost(ctx context.Context) {
	s.modelProxy.mu.Lock()
	if s.modelProxy.wake == nil {
		s.modelProxy.wake = make(chan struct{}, 1)
	}
	wake := s.modelProxy.wake
	s.modelProxy.mu.Unlock()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if s.server == nil || !s.hasSharedLocalModels() && !s.server.LegacyWorkspaceRoster() && s.modelProxy.verifiers.Load() == 0 {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		net, ok := s.server.Network()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		job, found, err := s.server.PollModelProxyJob(ctx, net)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		if !found || job == nil {
			continue
		}
		s.bg.Add(1)
		go func(j broker.ModelProxyJob, n broker.Network) {
			defer s.bg.Done()
			s.handleModelProxyJob(ctx, n, j)
		}(*job, net)
	}
}

func (s *Supervisor) handleModelProxyJob(ctx context.Context, n broker.Network, job broker.ModelProxyJob) {
	s.serveInference(ctx, n, job, "")
}

func (s *Supervisor) serveInference(ctx context.Context, n broker.Network, job broker.ModelProxyJob, team string) {
	route := n.BrokerID
	if team != "" {
		route = team
	}
	sendErr := func(status int, msg string) {
		raw, _ := json.Marshal(map[string]any{"error": map[string]string{"message": msg}})
		repCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_ = s.replyInference(repCtx, n, team, job.RequestID, status, "application/json", bytes.NewReader(raw))
	}

	if team == "" && job.EndpointID == broker.WorkspaceCapabilities+n.BrokerID {
		if job.Method != http.MethodGet || job.Subpath != "/capabilities" || job.FromPeer == "" || job.FromPeer == n.Self || len(job.Body) != 0 {
			sendErr(400, "Запрос возможностей отклонён")
			return
		}
		p, err := s.presence()
		if err != nil || p.Ready == nil || !p.Ready.Accept || p.Ready.LauncherDisabled || p.UpdatePending {
			sendErr(403, "Компьютер не принимает задачи")
			return
		}
		raw, _ := json.Marshal(p.WorkspaceSupport())
		reply, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		_ = s.server.StreamModelProxyReply(reply, n, job.RequestID, 200, "application/json", bytes.NewReader(raw))
		return
	}
	if strings.HasPrefix(job.EndpointID, "native-agent-") {
		if team != "" || job.Method != http.MethodPost || job.Subpath != localagent.NativeTurnPath {
			sendErr(403, "Только для своих компьютеров")
			return
		}
		s.nativeExchange(ctx, n, job, sendErr)
		return
	}
	if workspaceProvider(job.EndpointID, route) != "" {
		s.handleWorkspaceStep(ctx, n, job, sendErr, team, route)
		return
	}
	if job.EndpointID == "verify-openai-"+n.BrokerID && team == "" {
		var q apiProof
		if job.Method != http.MethodPost || job.Subpath != "/verify" || job.FromPeer == n.Self || json.Unmarshal(job.Body, &q) != nil || !s.store.ConfirmOpenAI(job.FromPeer, q.Task, q.Route, q.Harness, q.Model) {
			sendErr(403, "OpenAI API")
			return
		}
		_ = s.replyInference(ctx, n, "", job.RequestID, 200, "application/json", bytes.NewReader([]byte("true")))
		return
	}
	if strings.HasPrefix(job.EndpointID, localagent.OpenAIEndpoint) {
		if team != "" || job.FromPeer == "local" || job.Method != http.MethodPost {
			sendErr(403, "Запрос OpenAI API отклонён")
			return
		}
		resp, e := s.openAIChat(ctx, n, job.FromPeer, job.EndpointID, job.Subpath, job.Body)
		if e != nil {
			sendErr(openAIStatus(e), e.Error())
			return
		}
		defer resp.Body.Close()
		_ = s.replyInference(ctx, n, "", job.RequestID, 200, resp.Header.Get("Content-Type"), resp.Body)
		return
	}
	started := time.Now()
	var sent, headers time.Time
	interrupted := true
	defer func() { job.LogModelHostTiming(started, sent, headers, interrupted) }()
	ep, ok, err := s.store.LocalEndpoint(job.EndpointID)
	if err != nil || !ok {
		sendErr(http.StatusNotFound, "локальная модель не найдена на этом компьютере")
		return
	}
	ep.ShareScope = s.store.ModelSharing(team).Scope(ep.Mode, ep.ShareScope)
	if team != "" {
		if !teamModelRequest(ep, &job) {
			sendErr(403, "Модель недоступна команде")
			return
		}
		if job.Method == http.MethodGet {
			_ = s.replyInference(ctx, n, team, job.RequestID, 200, "application/json", modelList(ep.Model))
			return
		}
	} else if !localagent.AllowsMyNetwork(ep.ShareScope) {
		sendErr(http.StatusForbidden, "доступ к этой модели по сети отключён владельцем")
		return
	}

	baseURL := strings.TrimRight(strings.TrimSpace(ep.BaseURL), "/")
	if ep.Mode == localagent.EndpointModeManaged {
		url, release, err := s.acquireManagedModel(ctx, ep, localModelLoadWait)
		if err != nil {
			if team != "" {
				sendErr(503, "Не удалось загрузить модель")
				return
			}
			sendErr(http.StatusServiceUnavailable, err.Error())
			return
		}
		defer release()
		if team != "" {
			current, ok, err := s.store.LocalEndpoint(ep.ID)
			if err != nil || !ok || !localagent.AllowsTeam(s.store.ModelSharing(team).Scope(current.Mode, current.ShareScope)) || current.Model != ep.Model || current.ModelPath != ep.ModelPath {
				sendErr(403, "Модель недоступна команде")
				return
			}
		}
		baseURL = strings.TrimRight(url, "/")
	}
	if baseURL == "" {
		sendErr(http.StatusServiceUnavailable, "сервер модели не запущен")
		return
	}

	subpath := job.Subpath
	if !strings.HasPrefix(subpath, "/") {
		subpath = "/" + subpath
	}
	// Avoid duplicating /v1 if BaseURL already ends with /v1 and subpath starts with /v1/.
	if strings.HasSuffix(baseURL, "/v1") && strings.HasPrefix(subpath, "/v1/") {
		subpath = strings.TrimPrefix(subpath, "/v1")
	}
	targetURL := baseURL + subpath

	method := job.Method
	if method == "" {
		method = http.MethodPost
	}
	var bodyReader io.Reader
	if len(job.Body) > 0 {
		bodyReader = bytes.NewReader(job.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		sendErr(http.StatusBadRequest, "Некорректный запрос к модели")
		return
	}
	if len(job.Body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(ep.APIKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(ep.APIKey))
	}

	client := &http.Client{Timeout: 10 * time.Minute}
	if team != "" {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	sent = time.Now()
	resp, err := client.Do(req)
	if err != nil {
		if team != "" {
			sendErr(502, "Сервер модели недоступен")
			return
		}
		sendErr(http.StatusBadGateway, "Не удалось подключиться к локальному движку")
		return
	}
	headers = time.Now()
	defer resp.Body.Close()

	if team != "" && resp.StatusCode != 200 {
		sendErr(502, "Сервер модели отклонил запрос")
		return
	}
	ct := resp.Header.Get("Content-Type")
	interrupted = s.replyInference(ctx, n, team, job.RequestID, resp.StatusCode, ct, resp.Body) != nil
}

// EnsureModelProxyLoopback starts (once) a local loopback HTTP proxy so
// local-worker processes can reach shared models on paired peers over Kotel's
// authenticated broker channel without knowing broker TLS/keys.
func (s *Supervisor) EnsureModelProxyLoopback() (baseURL, token string, err error) {
	s.modelProxy.mu.Lock()
	defer s.modelProxy.mu.Unlock()
	if s.modelProxy.srv != nil && s.modelProxy.baseURL != "" {
		return s.modelProxy.baseURL, s.modelProxy.token, nil
	}
	var keyBytes [24]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		return "", "", err
	}
	tok := hex.EncodeToString(keyBytes[:])
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	srv := &http.Server{
		Handler:           http.HandlerFunc(s.handleLoopbackModelProxy),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.modelProxy.srv = srv
	s.modelProxy.baseURL = "http://" + ln.Addr().String()
	s.modelProxy.token = tok
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			journal.Printf("loopback model proxy stopped: %v", err)
		}
	}()
	return s.modelProxy.baseURL, s.modelProxy.token, nil
}

func (s *Supervisor) closeModelProxy() {
	s.modelProxy.mu.Lock()
	srv := s.modelProxy.srv
	s.modelProxy.srv = nil
	s.modelProxy.baseURL = ""
	s.modelProxy.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
}

func (s *Supervisor) handleLoopbackModelProxy(w http.ResponseWriter, r *http.Request) {
	s.modelProxy.mu.Lock()
	tok := s.modelProxy.token
	s.modelProxy.mu.Unlock()
	if tok == "" || r.Header.Get("Authorization") != "Bearer "+tok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/proxy/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 3 || parts[0] == "" || parts[1] == "" {
		http.Error(w, "invalid proxy path", http.StatusBadRequest)
		return
	}
	peer, endpointID, subpath := parts[0], parts[1], "/"+parts[2]
	if peer == localagent.OpenAISelf {
		if !strings.HasPrefix(endpointID, localagent.OpenAIEndpoint) || r.Method != http.MethodPost || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
		if e != nil {
			http.Error(w, "Запрос слишком большой", 413)
			return
		}
		resp, e := s.openAIChat(r.Context(), broker.Network{}, "local", endpointID, subpath, body)
		if e != nil {
			http.Error(w, e.Error(), openAIStatus(e))
			return
		}
		writeModelProxyResponse(w, resp, nil)
		return
	}
	if r.URL.RawQuery != "" {
		subpath += "?" + r.URL.RawQuery
	}
	if s.server == nil {
		http.Error(w, `{"error":{"message":"сеть Котла не подключена"}}`, http.StatusServiceUnavailable)
		return
	}
	net, ok := s.server.Network()
	if !ok {
		http.Error(w, `{"error":{"message":"сеть Котла не подключена"}}`, http.StatusServiceUnavailable)
		return
	}
	var body []byte
	if r.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, 8<<20+1))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(body) > 8<<20 {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
	}
	var resp *http.Response
	var err error
	team := broker.IsTeamSource(peer)
	route := net.BrokerID
	if team {
		route = peer
	}
	if provider := workspaceProvider(endpointID, route); provider != "" && !cloudaccess.Split(provider, team) {
		http.Error(w, "Сетевой агент недоступен", 403)
		return
	}
	if team {
		cat := s.store.TeamCatalog()
		_, found := cat.Source(peer)
		if endpointID == broker.TeamProjectEndpoint {
			found = cat.Channel.Self != "" && r.Header.Get("X-Kotel-Membership") == cat.Channel.Self && slices.ContainsFunc(cat.Workspaces, func(w broker.TeamSource) bool { return w.ID == peer })
		}
		if cat.Channel.Network != net || !found {
			http.Error(w, "Командный источник недоступен", 403)
			return
		}
		resp, err = s.server.RequestTeam(r.Context(), cat.Channel, peer, broker.ModelProxyJob{EndpointID: endpointID, Method: r.Method, Subpath: subpath, Body: body})
	} else {
		resp, err = s.server.DoModelProxy(r.Context(), net, peer, endpointID, r.Method, subpath, body)
	}
	writeModelProxyResponse(w, resp, err)
}

// Only the loopback client needs the distinction. Never copy an origin's
// diagnostic header or expose transport errors in the response.
func writeModelProxyResponse(w http.ResponseWriter, resp *http.Response, err error) {
	if err != nil {
		reason, message := modelProxyFailure(err)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(localagent.ModelGatewayHeader, "transport")
		if reason != "" {
			w.Header().Set(localagent.ModelGatewayReasonHeader, reason)
		}
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": message}})
		return
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if resp.StatusCode == http.StatusBadGateway {
		w.Header().Set(localagent.ModelGatewayHeader, "upstream")
	}
	w.WriteHeader(resp.StatusCode)
	broker.ForwardModelBody(w, resp.Body)
}

// Errors from the HTTP client can include the broker URL, device and model IDs.
// Return a reason that is safe to retain in a benchmark or task history.
func modelProxyFailure(err error) (reason, message string) {
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled", "context canceled"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout():
		return "timeout", "context deadline exceeded"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "interrupted", "Соединение с удалённой моделью прервано"
	case errors.Is(err, broker.ErrNetworkChanged):
		return "network-changed", "Сеть Котла изменилась"
	case errors.Is(err, broker.ErrUntrusted):
		return "untrusted", "Не удалось подтвердить подлинность сервера"
	default:
		return "", "Модель недоступна по сети"
	}
}
