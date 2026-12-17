package broker

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Both sides must opt in. Older brokers close every response and older
// callers never send this header.
const modelReuseHeader = "X-Kotel-Model-Reuse"

func inferenceRequest(method, subpath string) bool {
	route := strings.TrimPrefix(strings.TrimPrefix(subpath, "/"), "v1/")
	return method == http.MethodPost && (route == "chat/completions" || route == "responses")
}

// The caller holds s.mu. Only inference shares a transport, scoped to the
// current membership. Pin verification and redirect handling are unchanged.
func (s *Service) modelClientLocked() *http.Client {
	if s.modelClient == nil {
		client := pinnedStreamClient(s.member.Fingerprint)
		tr := client.Transport.(*http.Transport)
		tr.DisableKeepAlives = false
		tr.MaxIdleConns = 1
		tr.MaxIdleConnsPerHost = 1
		tr.IdleConnTimeout = time.Second
		s.modelClient = client
	}
	return s.modelClient
}

func (s *Service) closeModelClientLocked() {
	if s.modelClient != nil {
		s.modelClient.CloseIdleConnections()
		s.modelClient = nil
	}
}

func (s *Service) setMemberLocked(next *Connection) {
	s.closeModelClientLocked()
	s.member = next
}

type modelConnKey struct{}

// Count a slot from response headers until socket close, including the
// stream itself. Reserve capacity for other computers sharing an address.
const maxRetainedModelConnections = 4

type modelConnections struct {
	mu   sync.Mutex
	held map[string]net.Conn
}

func (m *modelConnections) retain(c net.Conn, source string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if owner := m.held[source]; owner != nil {
		return owner == c
	}
	if len(m.held) >= maxRetainedModelConnections {
		return false
	}
	m.held[source] = c
	return true
}

func (m *modelConnections) release(c net.Conn, state http.ConnState) {
	if state != http.StateClosed && state != http.StateHijacked {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for source, owner := range m.held {
		if owner == c {
			delete(m.held, source)
			break
		}
	}
}

func configureModelConnections(server *http.Server) {
	slots := &modelConnections{held: make(map[string]net.Conn)}
	server.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		if _, ok := c.(*tls.Conn); !ok {
			return ctx
		}
		return context.WithValue(ctx, modelConnKey{}, func(source string) bool { return slots.retain(c, source) })
	}
	server.ConnState = slots.release
	next := server.Handler
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		next.ServeHTTP(w, r)
	})
}

// The stream handler is also used by teams. Only successful authenticated
// inference through the paired model route can opt into reuse.
func allowModelReuse(w http.ResponseWriter, r *http.Request, job ModelProxyJob) {
	if r.Close || r.Header.Get(modelReuseHeader) != "1" || !strings.HasPrefix(r.URL.Path, modelProxyPrefix) || !inferenceRequest(job.Method, job.Subpath) {
		return
	}
	if retain, ok := r.Context().Value(modelConnKey{}).(func(string) bool); ok && retain(requestSource(r)) {
		w.Header().Del("Connection")
	}
}
