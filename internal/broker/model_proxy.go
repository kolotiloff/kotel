package broker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	modelProxyPrefix     = "/v1/models/proxy/"
	modelHostPollPath    = "/v1/models/host-poll"
	modelHostStreamPref  = "/v1/models/host-stream/"
	modelHostPollTimeout = 25 * time.Second
	modelProxyMaxBody    = 8 << 20 // 8 MiB max OpenAI chat request payload
	modelProxyMaxQueue   = 32      // max queued callers per (peer, endpoint)
)

// ModelProxyJob is handed to a model host via /v1/models/host-poll.
type ModelProxyJob struct {
	RequestID  string          `json:"request_id"`
	FromPeer   string          `json:"from_peer"`
	EndpointID string          `json:"endpoint_id"`
	Method     string          `json:"method"`
	Subpath    string          `json:"subpath"`
	Body       json.RawMessage `json:"body,omitempty"`
}

type modelProxyPending struct {
	job         ModelProxyJob
	ctx         context.Context
	streamReady chan *modelStreamPipe
	cancelled   bool
}

type modelStreamPipe struct {
	status      int
	contentType string
	reader      *io.PipeReader
	done        chan struct{}
}

type modelProxyHub struct {
	mu      sync.Mutex
	queues  map[string][]*modelProxyPending // keyed by hostPeer
	active  map[string]*modelProxyPending   // keyed by requestID
	waiters map[string][]chan struct{}      // keyed by hostPeer (wakes host-poll)
}

func newModelProxyHub() *modelProxyHub {
	return &modelProxyHub{
		queues:  make(map[string][]*modelProxyPending),
		active:  make(map[string]*modelProxyPending),
		waiters: make(map[string][]chan struct{}),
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
	count := 0
	for _, p := range h.queues[hostPeer] {
		if !p.cancelled && (endpointID == "" || p.job.EndpointID == endpointID) {
			count++
		}
	}
	return count
}

func (h *modelProxyHub) enqueue(hostPeer string, job ModelProxyJob, ctx context.Context) (*modelProxyPending, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	// Count active/queued jobs for this endpoint to enforce queue bound.
	epCount := 0
	for _, existing := range h.queues[hostPeer] {
		if !existing.cancelled && existing.job.EndpointID == job.EndpointID {
			epCount++
		}
	}
	if epCount >= modelProxyMaxQueue {
		return nil, false
	}
	p := &modelProxyPending{
		job:         job,
		ctx:         ctx,
		streamReady: make(chan *modelStreamPipe, 1),
	}
	h.queues[hostPeer] = append(h.queues[hostPeer], p)
	h.active[job.RequestID] = p
	for _, ch := range h.waiters[hostPeer] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	h.waiters[hostPeer] = nil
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

func (h *modelProxyHub) dequeue(hostPeer string) (*modelProxyPending, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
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
		return p, true
	}
	delete(h.queues, hostPeer)
	return nil, false
}

func (h *modelProxyHub) waitForJob(ctx context.Context, hostPeer string) (*modelProxyPending, bool) {
	if p, ok := h.dequeue(hostPeer); ok {
		return p, true
	}
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	// Re-check under lock before registering waiter.
	if q := h.queues[hostPeer]; len(q) > 0 {
		h.mu.Unlock()
		return h.dequeue(hostPeer)
	}
	h.waiters[hostPeer] = append(h.waiters[hostPeer], ch)
	h.mu.Unlock()

	select {
	case <-ch:
		return h.dequeue(hostPeer)
	case <-ctx.Done():
		return nil, false
	}
}

func (h *modelProxyHub) attachStream(requestID string, pipe *modelStreamPipe) bool {
	h.mu.Lock()
	p, ok := h.active[requestID]
	if ok {
		delete(h.active, requestID)
	}
	h.mu.Unlock()
	if !ok || p.cancelled || p.ctx.Err() != nil {
		return false
	}
	select {
	case p.streamReady <- pipe:
		return true
	case <-p.ctx.Done():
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
	pending, accepted := b.modelProxy.enqueue(targetPeer, job, r.Context())
	if !accepted {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "очередь модели переполнена"})
		return
	}
	defer b.modelProxy.cancelPending(targetPeer, job.RequestID)

	select {
	case pipe := <-pending.streamReady:
		defer close(pipe.done)
		defer pipe.reader.Close()
		if pipe.contentType != "" {
			w.Header().Set("Content-Type", pipe.contentType)
		}
		status := pipe.status
		if status < 100 || status > 599 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		flusher, canFlush := w.(http.Flusher)
		buf := make([]byte, 16*1024)
		for {
			n, err := pipe.reader.Read(buf)
			if n > 0 {
				if _, wErr := w.Write(buf[:n]); wErr != nil {
					return
				}
				if canFlush {
					flusher.Flush()
				}
			}
			if err != nil {
				return
			}
		}
	case <-r.Context().Done():
		return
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
	pollCtx, cancel := context.WithTimeout(r.Context(), modelHostPollTimeout)
	defer cancel()
	pending, found := b.modelProxy.waitForJob(pollCtx, d.ID)
	if !found {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, pending.job)
}

// handleModelHostStream receives the streaming HTTP response from a model host
// and pipes it directly to the waiting client's response writer.
func (b *Broker) handleModelHostStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if _, ok := b.authorized(w, r); !ok {
		return
	}
	reqID := strings.TrimPrefix(r.URL.Path, modelHostStreamPref)
	if reqID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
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
	if !b.modelProxy.attachStream(reqID, pipe) {
		_ = pr.Close()
		_ = pw.Close()
		w.WriteHeader(http.StatusGone)
		return
	}
	_, copyErr := io.Copy(pw, r.Body)
	_ = pw.CloseWithError(copyErr)
	<-pipe.done
	w.WriteHeader(http.StatusOK)
}
