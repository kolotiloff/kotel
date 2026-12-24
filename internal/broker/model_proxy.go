package broker

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	modelProxyPrefix     = "/v1/models/proxy/"
	modelHostPollPath    = "/v1/models/host-poll"
	modelHostStreamPref  = "/v1/models/host-stream/"
	modelHostPollTimeout = 25 * time.Second
	// Leave room for the response before the host renews its idle poll.
	modelHostHTTPIdle = 6 * time.Second
	// The broker's general ten-second deadlines would expire before an idle
	// host poll can deliver a job or a model finishes its first generation.
	modelStreamTimeout = 10 * time.Minute
	modelProxyMaxBody  = 8 << 20 // 8 MiB max OpenAI chat request payload
	modelProxyMaxQueue = 32      // max outstanding callers per (peer, endpoint)
)

// ModelProxyJob is handed to a model host via /v1/models/host-poll.
type ModelProxyJob struct {
	ProjectNetwork string          `json:"project_network,omitempty"`
	ProjectDevice  string          `json:"project_device,omitempty"`
	RequestID      string          `json:"request_id"`
	FromPeer       string          `json:"from_peer"`
	EndpointID     string          `json:"endpoint_id"`
	Method         string          `json:"method"`
	Subpath        string          `json:"subpath"`
	Body           json.RawMessage `json:"body,omitempty"`
}

type modelProxyPending struct {
	queuedAt, dispatchedAt time.Time // protected by the hub lock
	host                   string
	job                    ModelProxyJob
	ctx                    context.Context
	streamReady            chan *modelStreamPipe
	cancelled              bool
}

type modelStreamPipe struct {
	release     func()
	status      int
	contentType string
	reader      *io.PipeReader
	done        chan struct{}
}

type modelStreamKey struct{ host, endpoint string }

type modelProxyHub struct {
	streaming map[modelStreamKey]int
	mu        sync.Mutex
	queues    map[string][]*modelProxyPending // keyed by hostPeer
	active    map[string]*modelProxyPending   // keyed by requestID
	waiters   map[string][]chan struct{}      // keyed by hostPeer (wakes host-poll)
}

func newModelProxyHub() *modelProxyHub {
	return &modelProxyHub{
		streaming: make(map[modelStreamKey]int),
		queues:    make(map[string][]*modelProxyPending),
		active:    make(map[string]*modelProxyPending),
		waiters:   make(map[string][]chan struct{}),
	}
}

func randomProxyID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// QueueDepth returns how many callers are currently waiting or streaming for
// (hostPeer, endpointID).
func (h *modelProxyHub) QueueDepth(hostPeer, endpointID string) int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.depthLocked(hostPeer, endpointID)
}

func (h *modelProxyHub) depthLocked(hostPeer, endpointID string) int {
	count := 0
	// Active includes both queued callers and dispatched jobs awaiting a reply.
	for _, p := range h.active {
		if p.host == hostPeer && (endpointID == "" || p.job.EndpointID == endpointID) {
			count++
		}
	}
	for key, n := range h.streaming {
		if key.host == hostPeer && (endpointID == "" || key.endpoint == endpointID) {
			count += n
		}
	}
	return count
}

func (h *modelProxyHub) enqueue(hostPeer string, job ModelProxyJob, ctx context.Context) (*modelProxyPending, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.depthLocked(hostPeer, job.EndpointID) >= modelProxyMaxQueue {
		return nil, false
	}
	p := &modelProxyPending{
		queuedAt:    time.Now(),
		host:        hostPeer,
		job:         job,
		ctx:         ctx,
		streamReady: make(chan *modelStreamPipe),
	}
	h.queues[hostPeer] = append(h.queues[hostPeer], p)
	h.active[job.RequestID] = p
	for _, ch := range h.waiters[hostPeer] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	delete(h.waiters, hostPeer)
	return p, true
}

func (h *modelProxyHub) cancelPending(hostPeer, requestID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, ok := h.active[requestID]; ok {
		p.cancelled = true
		delete(h.active, requestID)
	}
	q := h.queues[hostPeer]
	out := q[:0]
	for _, item := range q {
		if item.job.RequestID != requestID && !item.cancelled {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		delete(h.queues, hostPeer)
	} else {
		h.queues[hostPeer] = out
	}
}

func (h *modelProxyHub) dequeue(ctx context.Context, hostPeer string) (*modelProxyPending, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	// The host can abandon its poll just as a job arrives. Check the poll
	// under the queue lock before taking ownership, even on the fast path.
	// Once dispatched, a job with uncertain delivery must not be replayed.
	if ctx.Err() != nil {
		return nil, false
	}
	q := h.queues[hostPeer]
	for len(q) > 0 {
		p := q[0]
		q = q[1:]
		if p.cancelled || p.ctx.Err() != nil {
			delete(h.active, p.job.RequestID)
			continue
		}
		if len(q) == 0 {
			delete(h.queues, hostPeer)
		} else {
			h.queues[hostPeer] = q
		}
		p.dispatchedAt = time.Now()
		return p, true
	}
	delete(h.queues, hostPeer)
	return nil, false
}

func (h *modelProxyHub) waitForJob(ctx context.Context, hostPeer string) (*modelProxyPending, bool) {
	if p, ok := h.dequeue(ctx, hostPeer); ok {
		return p, true
	}
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	// Re-check under lock before registering waiter.
	if q := h.queues[hostPeer]; len(q) > 0 {
		h.mu.Unlock()
		return h.dequeue(ctx, hostPeer)
	}
	h.waiters[hostPeer] = append(h.waiters[hostPeer], ch)
	h.mu.Unlock()

	select {
	case <-ch:
		return h.dequeue(ctx, hostPeer)
	case <-ctx.Done():
		h.mu.Lock()
		if i := slices.Index(h.waiters[hostPeer], ch); i >= 0 {
			waiters := slices.Delete(h.waiters[hostPeer], i, i+1)
			if len(waiters) == 0 {
				delete(h.waiters, hostPeer)
			} else {
				h.waiters[hostPeer] = waiters
			}
		}
		h.mu.Unlock()
		return nil, false
	}
}

func (h *modelProxyHub) attachStream(host, requestID string, pipe *modelStreamPipe) bool {
	h.mu.Lock()
	p, ok := h.active[requestID]
	if ok && p.host != host {
		h.mu.Unlock()
		return false
	}
	if !ok || p.cancelled || p.ctx.Err() != nil {
		h.mu.Unlock()
		return false
	}
	delete(h.active, requestID)
	key := modelStreamKey{host, p.job.EndpointID}
	h.streaming[key]++
	// Do not retain request bodies while a long response is in flight.
	timing := ModelProxyJob{Method: p.job.Method, Subpath: p.job.Subpath, RequestID: requestID}
	queued, dispatched, attached := p.queuedAt, p.dispatchedAt, time.Now()
	h.mu.Unlock()
	release := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.streaming[key]--
		if h.streaming[key] == 0 {
			delete(h.streaming, key)
		}
	}
	// The host releases the slot after forwarding, for both local and
	// remote callers. The caller handles cancellation before attachment.
	pipe.release = func() {
		release()
		timing.logBrokerTiming(queued, dispatched, attached, false)
	}
	select {
	case p.streamReady <- pipe:
		return true
	case <-p.ctx.Done():
		release()
		return false
	}
}

// handleModelProxy accepts an OpenAI-compatible request from any paired device
// and streams it through the target peer's shared local model host.
// Route: /v1/models/proxy/{peer}/{endpoint_id}/{subpath...}

func (b *Broker) handleModelProxy(w http.ResponseWriter, r *http.Request) {
	d, ok := b.authorized(w, r)
	if !ok {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, modelProxyPrefix)
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 3 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid proxy path"})
		return
	}
	targetPeer := parts[0]
	endpointID := parts[1]
	subpath := "/" + parts[2]
	if r.URL.RawQuery != "" {
		subpath += "?" + r.URL.RawQuery
	}

	var body json.RawMessage
	if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, modelProxyMaxBody+1))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "read body failed"})
			return
		}
		if len(raw) > modelProxyMaxBody {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request too large"})
			return
		}
		if len(raw) > 0 {
			body = json.RawMessage(raw)
		}
	}

	job := ModelProxyJob{
		RequestID:  randomProxyID(),
		FromPeer:   d.ID,
		EndpointID: endpointID,
		Method:     r.Method,
		Subpath:    subpath,
		Body:       body,
	}
	b.modelProxy.serveRequest(w, r, targetPeer, job)
}

func (h *modelProxyHub) serveRequest(w http.ResponseWriter, r *http.Request, targetPeer string, job ModelProxyJob) {
	ctx, cancel := context.WithTimeout(r.Context(), modelStreamTimeout)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(modelStreamTimeout + time.Second))
	pending, accepted := h.enqueue(targetPeer, job, ctx)
	if !accepted {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "очередь модели переполнена"})
		return
	}
	select {
	case pipe, ok := <-pending.streamReady:
		defer h.cancelPending(targetPeer, job.RequestID)
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Доступ команды прекращён"})
			return
		}
		defer close(pipe.done)
		defer pipe.reader.Close()
		stop := context.AfterFunc(ctx, func() { _ = pipe.reader.CloseWithError(ctx.Err()) })
		defer stop()
		if pipe.contentType != "" {
			w.Header().Set("Content-Type", pipe.contentType)
		}
		status := pipe.status
		if status < 100 || status > 599 {
			status = http.StatusOK
		}
		if status == http.StatusOK {
			allowModelReuse(w, r, job)
		}
		w.WriteHeader(status)
		ForwardModelBody(w, pipe.reader)
	case <-ctx.Done():
		h.cancelPending(targetPeer, job.RequestID)
		job.logBrokerTiming(pending.queuedAt, pending.dispatchedAt, time.Time{}, true)
		return
	}
}

// ForwardModelBody relays a model response after its status is committed.
// Returning normally on a read failure would turn a broken upstream stream
// into a successful HTTP EOF on the next hop. Abort without exposing details.
func ForwardModelBody(w http.ResponseWriter, src io.Reader) {
	rc := http.NewResponseController(w)
	// A streaming host may send its status long before the first token.
	// Let callers distinguish this wait from a request still in the queue.
	media, _, _ := strings.Cut(w.Header().Get("Content-Type"), ";")
	if strings.EqualFold(strings.TrimSpace(media), "text/event-stream") {
		if err := rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return
		}
	}
	buf := make([]byte, 16*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil && !errors.Is(flushErr, http.ErrNotSupported) {
				return
			}
		}
		if err == io.EOF {
			return
		}
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}
}

// handleModelHostPoll is long-polled by a paired computer hosting shared local
// models to receive the next queued inference request.
func (b *Broker) handleModelHostPoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	d, ok := b.authorized(w, r)
	if !ok {
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(modelHostPollTimeout + time.Second))
	if pending := b.pollJob(w, r, b.modelProxy, d.ID); pending != nil {
		writeJSON(w, http.StatusOK, pending.job)
	}
}

// Both the personal and team routes check their own credentials before polling.
func (b *Broker) pollJob(w http.ResponseWriter, r *http.Request, hub *modelProxyHub, host string) *modelProxyPending {
	release := b.polls.reserve(r)
	if release == nil {
		if pending, ok := hub.dequeue(r.Context(), host); ok {
			return pending
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		return nil
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), modelHostHTTPIdle)
	defer cancel()
	pending, found := hub.waitForJob(ctx, host)
	if !found {
		w.WriteHeader(http.StatusNoContent)
	}
	return pending
}

// handleModelHostStream receives the streaming HTTP response from a model host
// and pipes it directly to the waiting client's response writer.
func (b *Broker) handleModelHostStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	d, ok := b.authorized(w, r)
	if !ok {
		return
	}
	reqID := strings.TrimPrefix(r.URL.Path, modelHostStreamPref)
	if reqID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	b.modelProxy.serveReply(w, r, d.ID, reqID)
}

func (h *modelProxyHub) serveReply(w http.ResponseWriter, r *http.Request, host, reqID string) {
	status := http.StatusOK
	if raw := r.Header.Get("X-Model-Status"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 100 && n <= 599 {
			status = n
		}
	}
	pr, pw := io.Pipe()
	pipe := &modelStreamPipe{
		status:      status,
		contentType: r.Header.Get("Content-Type"),
		reader:      pr,
		done:        make(chan struct{}),
	}
	if !h.attachStream(host, reqID, pipe) {
		_ = pr.Close()
		_ = pw.Close()
		w.WriteHeader(http.StatusGone)
		return
	}
	defer pipe.release()
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(modelStreamTimeout)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline.Add(time.Second))
	// Closing the pipe reader unblocks writes, but the host may be idle
	// between chunks. Interrupt that read when its only consumer leaves.
	readDone := make(chan struct{})
	callerGone := make(chan bool)
	go func() {
		select {
		case <-pipe.done:
			_ = rc.SetReadDeadline(time.Now())
			callerGone <- true
		case <-readDone:
			callerGone <- false
		}
	}()
	_, copyErr := io.Copy(pw, r.Body)
	close(readDone)
	gone := <-callerGone
	_ = pw.CloseWithError(copyErr)
	<-pipe.done
	switch {
	case gone || errors.Is(copyErr, io.ErrClosedPipe):
		w.WriteHeader(http.StatusGone)
	case copyErr != nil:
		w.WriteHeader(http.StatusBadRequest)
	default:
		w.WriteHeader(http.StatusOK)
	}
}

func pinnedStreamClient(fingerprint string) *http.Client {
	c := pinnedClient(fingerprint)
	if tr, ok := c.Transport.(*http.Transport); ok {
		tr.ResponseHeaderTimeout = 0
	}
	c.Timeout = 0
	return c
}

// PollModelProxyJob long-polls the broker for the next queued inference request
// targeting this computer. Returns (nil, false, nil) on timeout / no pending work.
func (s *Service) PollModelProxyJob(ctx context.Context, n Network) (*ModelProxyJob, bool, error) {
	s.mu.Lock()
	current, ok := s.networkLocked()
	if !ok || current != n {
		s.mu.Unlock()
		return nil, false, ErrNetworkChanged
	}
	if s.broker != nil {
		b := s.broker
		selfID := b.HostPeerID()
		s.mu.Unlock()
		pollCtx, cancel := context.WithTimeout(ctx, modelHostPollTimeout)
		defer cancel()
		pending, found := b.modelProxy.waitForJob(pollCtx, selfID)
		if !found {
			return nil, false, nil
		}
		job := pending.job
		return &job, true, nil
	}
	c := *s.member
	s.mu.Unlock()

	pollCtx, cancel := context.WithTimeout(ctx, modelHostPollTimeout+5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(pollCtx, http.MethodPost, "https://"+c.Address+modelHostPollPath, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceKey)
	// An older broker may dequeue a job on a poll whose ten-second
	// write deadline already expired. Renew the idle poll before that.
	// Keep the longer budget for reading a large job once headers arrive.
	client := pinnedClient(c.Fingerprint)
	client.Timeout = 0
	// Go 1.22 reports a response header timeout through net.Error only.
	// Renew only after sending the poll. Dial and TLS timeouts need backoff.
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		sent.Store(info.Err == nil)
	}}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	resp, err := client.Do(req)
	if err != nil {
		var timeout net.Error
		if sent.Load() && pollCtx.Err() == nil && errors.As(err, &timeout) && timeout.Timeout() {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("model host poll status %d", resp.StatusCode)
	}
	var job ModelProxyJob
	if err := json.NewDecoder(io.LimitReader(resp.Body, modelProxyMaxBody+64<<10)).Decode(&job); err != nil {
		return nil, false, err
	}
	return &job, true, nil
}

// StreamModelProxyReply pipes the local inference server's HTTP response back
// through the broker to the waiting remote peer.
func (s *Service) StreamModelProxyReply(ctx context.Context, n Network, requestID string, status int, contentType string, body io.Reader) error {
	s.mu.Lock()
	current, ok := s.networkLocked()
	if !ok || current != n {
		s.mu.Unlock()
		return ErrNetworkChanged
	}
	if s.broker != nil {
		b := s.broker
		s.mu.Unlock()
		pr, pw := io.Pipe()
		pipe := &modelStreamPipe{
			status:      status,
			contentType: contentType,
			reader:      pr,
			done:        make(chan struct{}),
		}
		if !b.modelProxy.attachStream(b.HostPeerID(), requestID, pipe) {
			_ = pr.Close()
			_ = pw.Close()
			return errors.New("proxy caller disconnected")
		}
		defer pipe.release()
		var copyErr error
		if body != nil {
			_, copyErr = io.Copy(pw, body)
		}
		_ = pw.CloseWithError(copyErr)
		select {
		case <-pipe.done:
			return copyErr
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c := *s.member
	s.mu.Unlock()

	if body == nil {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+c.Address+modelHostStreamPref+requestID, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceKey)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if status > 0 {
		req.Header.Set("X-Model-Status", strconv.Itoa(status))
	}
	// The caller is already waiting for this request ID. A buffered agent
	// reply can reconnect before delivery. Never rewind a live model stream.
	resp, err := s.sendModelRequest(pinnedStreamClient(c.Fingerprint), c, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusGone {
		return fmt.Errorf("model host stream status %d", resp.StatusCode)
	}
	return nil
}

// DoModelProxy forwards an OpenAI-compatible HTTP request to a paired peer's
// shared local model through the broker, returning a streaming *http.Response.
func (s *Service) DoModelProxy(ctx context.Context, n Network, peer, endpointID, method, subpath string, body []byte) (*http.Response, error) {
	s.mu.Lock()
	current, ok := s.networkLocked()
	if !ok || current != n {
		s.mu.Unlock()
		return nil, ErrNetworkChanged
	}
	if s.broker != nil {
		b := s.broker
		fromPeer := b.HostPeerID()
		s.mu.Unlock()
		job := ModelProxyJob{
			RequestID:  randomProxyID(),
			FromPeer:   fromPeer,
			EndpointID: endpointID,
			Method:     method,
			Subpath:    subpath,
		}
		if len(body) > 0 {
			job.Body = json.RawMessage(body)
		}
		pending, accepted := b.modelProxy.enqueue(peer, job, ctx)
		if !accepted {
			return nil, errors.New("очередь модели переполнена")
		}
		select {
		case pipe := <-pending.streamReady:
			status := pipe.status
			if status < 100 || status > 599 {
				status = http.StatusOK
			}
			hdr := make(http.Header)
			if pipe.contentType != "" {
				hdr.Set("Content-Type", pipe.contentType)
			}
			body := &pipeDoneReadCloser{ReadCloser: pipe.reader, done: pipe.done}
			body.stop = context.AfterFunc(ctx, func() { _ = pipe.reader.CloseWithError(ctx.Err()); body.once.Do(func() { close(pipe.done) }) })
			return &http.Response{
				StatusCode: status,
				Header:     hdr,
				Body:       body,
			}, nil
		case <-ctx.Done():
			b.modelProxy.cancelPending(peer, job.RequestID)
			job.logBrokerTiming(pending.queuedAt, pending.dispatchedAt, time.Time{}, true)
			return nil, ctx.Err()
		}
	}
	c := *s.member
	inference := inferenceRequest(method, subpath)
	var client *http.Client
	if inference {
		client = s.modelClientLocked()
	}
	s.mu.Unlock()

	sub := strings.TrimPrefix(subpath, "/")
	url := "https://" + c.Address + modelProxyPrefix + peer + "/" + endpointID + "/" + sub
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceKey)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if inference {
		req.Header.Set(modelReuseHeader, "1")
	} else {
		client = pinnedStreamClient(c.Fingerprint)
	}
	route := strings.TrimPrefix(sub, "v1/")
	discovery := method == http.MethodGet && route == "models"
	if !inference && !discovery {
		return client.Do(req)
	}
	return s.sendModelRequest(client, c, req)
}

func modelHandshakeClosed(err error) bool {
	return lostPresenceReply(err)
}

// Only reconnect after EOF or a reset during the initial TLS handshake.
// A dropped reply could mean the model already ran. Never replay it.
func (s *Service) sendModelRequest(client *http.Client, member Connection, req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	// Retry only before any HTTP connection was acquired. Each attempt
	// needs its own trace and body. Never treat a server 502 as non-delivery.
	for attempt := 0; ; attempt++ {
		var handshakeClosed, acquired atomic.Bool
		trace := &httptrace.ClientTrace{
			TLSHandshakeDone: func(_ tls.ConnectionState, err error) { handshakeClosed.Store(modelHandshakeClosed(err)) },
			GotConn:          func(httptrace.GotConnInfo) { acquired.Store(true) },
		}
		resp, err := client.Do(req.WithContext(httptrace.WithClientTrace(ctx, trace)))
		if attempt >= 3 || resp != nil || !modelHandshakeClosed(err) || !handshakeClosed.Load() || acquired.Load() || (req.Body != nil && req.GetBody == nil) {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After((200 * time.Millisecond) << attempt):
		}
		s.mu.Lock()
		same := s.broker == nil && s.member != nil && *s.member == member
		s.mu.Unlock()
		if !same {
			return nil, ErrNetworkChanged
		}
		if req.Body != nil {
			next := req.Clone(ctx)
			next.Body, err = req.GetBody()
			if err != nil {
				return nil, err
			}
			req = next
		}
	}
}

type pipeDoneReadCloser struct {
	io.ReadCloser
	done chan struct{}
	once sync.Once
	stop func() bool
}

func (p *pipeDoneReadCloser) Close() error {
	if p.stop != nil {
		p.stop()
	}
	err := p.ReadCloser.Close()
	p.once.Do(func() { close(p.done) })
	return err
}
