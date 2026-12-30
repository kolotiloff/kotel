package broker

import (
	"errors"
	"net/http"
	"sync"
)

var errPollCapacity = errors.New("watch capacity")

// Six members behind one NAT can each send an ordinary request at the
// same time. Leave those slots free even when both chat and inbox are idle.
const publicPollLimit = maxConnectionsPerPublicSource / 4

// Inbox, update, chat and model polls share the listener. Several devices behind
// one public address can otherwise consume every connection just waiting for
// work. Use at most half of each listener budget. This is separate
// from the listener's hard caps, which still apply before authentication.
type longPollSlots struct {
	mu        sync.Mutex
	total     int
	public    int
	perSource map[string]int
}

// A nil release means that the handler may return ready data but must not
// block for new data. Clients back off on 503, unlike an empty 200 or 204.
func (s *longPollSlots) reserve(r *http.Request) func() {
	source := requestSource(r)
	public := !localRequest(r)
	limit := maxConnectionsPerSource / 2
	if public {
		limit = publicPollLimit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= maxConnections/2 || public && s.public >= maxPublicConnections/2 || s.perSource[source] >= limit {
		return nil
	}
	if s.perSource == nil {
		s.perSource = make(map[string]int)
	}
	s.total++
	if public {
		s.public++
	}
	s.perSource[source]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.total--
		if public {
			s.public--
		}
		s.perSource[source]--
		if s.perSource[source] == 0 {
			delete(s.perSource, source)
		}
	}
}
