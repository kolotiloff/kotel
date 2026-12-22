package broker

import (
	"crypto/sha256"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/journal"
)

// Never log the request ID itself: it is also part of the reply URL.
// The one-request tag joins durations without comparing clocks on two hosts.
func (j ModelProxyJob) logTiming(start, first, second time.Time, interrupted bool, stages string) {
	end := time.Now()
	if !inferenceRequest(j.Method, j.Subpath) || (!interrupted && end.Sub(start) < 10*time.Second) {
		return
	}
	tag := sha256.Sum256([]byte(j.RequestID))
	journal.Printf("inference %x "+stages+" total_ms=%d interrupted=%t", tag[:6],
		modelMillis(start, first), modelMillis(first, second), modelMillis(second, end), end.Sub(start).Milliseconds(), interrupted)
}

// A missing boundary must not look like a fast response.
func modelMillis(start, end time.Time) int64 {
	if start.IsZero() || end.IsZero() {
		return -1
	}
	return end.Sub(start).Milliseconds()
}

func (j ModelProxyJob) logBrokerTiming(start, dispatch, attached time.Time, interrupted bool) {
	j.logTiming(start, dispatch, attached, interrupted, "broker queue_ms=%d attach_ms=%d stream_ms=%d")
}

// LogModelHostTiming measures a local engine call through response headers,
// then the relay including any time spent reading the engine's output.
func (j ModelProxyJob) LogModelHostTiming(start, sent, headers time.Time, interrupted bool) {
	j.logTiming(start, sent, headers, interrupted, "host prepare_ms=%d headers_ms=%d relay_ms=%d")
}
