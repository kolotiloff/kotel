package broker

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

// The installed reply waits for a separate, authenticated round trip to
// the successor. Leave time for that check and for sending the result.
const (
	transferVerifyTimeout = 15 * time.Second
	transferWriteTimeout  = 30 * time.Second
	transferHeaderTimeout = 35 * time.Second
	transferCallTimeout   = 60 * time.Second
)

func transferClient(fingerprint string) *http.Client {
	client := pinnedClient(fingerprint)
	transport := client.Transport.(*http.Transport)
	transport.DialContext = (&net.Dialer{Timeout: 12 * time.Second}).DialContext
	transport.TLSHandshakeTimeout = 12 * time.Second
	transport.ResponseHeaderTimeout = transferHeaderTimeout
	client.Timeout = transferCallTimeout
	return client
}

func checkTransfer(ctx context.Context, id, step string, c Connection) error {
	ctx, cancel := context.WithTimeout(ctx, transferVerifyTimeout)
	defer cancel()
	ctx, finish := traceTransfer(ctx, id, step)
	_, err := checkWithClient(ctx, c, transferClient(c.Fingerprint))
	return finish(err)
}

// Only record protocol stages and timing. Requests and replies can contain
// device credentials, mailbox contents and server addresses.
func logTransfer(id, step string, start time.Time, err error) {
	log.Printf("server_transfer id=%q step=%s elapsed_ms=%d ok=%t", id, step, time.Since(start).Milliseconds(), err == nil)
}

type transferPhaseKey struct{}

// The first byte can belong to a provisional response. Only a final HTTP
// response confirms that the transfer has progressed beyond waiting.
func receivedTransferResponse(ctx context.Context) {
	if phase, ok := ctx.Value(transferPhaseKey{}).(*atomic.Value); ok {
		phase.Store("получение ответа")
	}
}

// Trace callbacks can finish on a transport goroutine after cancellation.
func traceTransfer(ctx context.Context, id, step string) (context.Context, func(error) error) {
	start := time.Now()
	var phase atomic.Value
	phase.Store("подключение")
	trace := &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { phase.Store("поиск сетевого адреса") },
		ConnectStart:      func(_, _ string) { phase.Store("подключение") },
		TLSHandshakeStart: func() { phase.Store("установка защищённого соединения") },
		GotConn:           func(httptrace.GotConnInfo) { phase.Store("отправка запроса") },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				phase.CompareAndSwap("отправка запроса", "ожидание ответа")
			}
		},
	}
	ctx = context.WithValue(ctx, transferPhaseKey{}, &phase)
	return httptrace.WithClientTrace(ctx, trace), func(err error) error {
		last, elapsed := phase.Load(), time.Since(start)
		log.Printf("server_transfer id=%q step=%s phase=%q elapsed_ms=%d ok=%t", id, step, last, elapsed.Milliseconds(), err == nil)
		if err == nil {
			return nil
		}
		return fmt.Errorf("%s (%d мс): %w", last, elapsed.Milliseconds(), err)
	}
}
