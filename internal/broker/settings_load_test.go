package broker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These are real loopback TLS connections counted under one public address.
// The barrier can hold slot accounting after a socket has already closed.
type sharedAddressListener struct {
	net.Listener
	releaseBarrier *atomic.Pointer[chan struct{}]
}

type sharedAddressConn struct {
	net.Conn
	releaseBarrier <-chan struct{}
}

func (c sharedAddressConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(203, 0, 113, 7), Port: c.Conn.RemoteAddr().(*net.TCPAddr).Port}
}
func (c sharedAddressConn) Close() error {
	err := c.Conn.Close()
	if c.releaseBarrier != nil {
		<-c.releaseBarrier
	}
	return err
}

func (l sharedAddressListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	var barrier <-chan struct{}
	if pending := l.releaseBarrier.Load(); pending != nil {
		barrier = *pending
	}
	return sharedAddressConn{c, barrier}, nil
}

func TestSettingsBehindOnePublicAddress(t *testing.T) {
	host := newService(t, t.TempDir())
	if err := host.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	b := host.broker
	var loseNext atomic.Bool
	var teamCalls atomic.Int32
	var releaseBarrier atomic.Pointer[chan struct{}]
	handler := b.Handler()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == networkTeamPath {
			teamCalls.Add(1)
			if loseNext.Swap(false) {
				panic(http.ErrAbortHandler)
			}
		}
		handler.ServeHTTP(w, r)
	}))
	listener := newGuardedListener(sharedAddressListener{srv.Listener, &releaseBarrier})
	listener.public = true
	srv.Listener = listener
	srv.StartTLS()
	defer srv.Close()
	fp := sha256.Sum256(srv.Certificate().Raw)
	var clients [6]*Service
	for i := range clients {
		code, err := b.Invite(strings.TrimPrefix(srv.URL, "https://"))
		if err != nil {
			t.Fatal(err)
		}
		inv, err := ParseInvitation(code.Code)
		if err != nil {
			t.Fatal(err)
		}
		inv.Fingerprint = hex.EncodeToString(fp[:])
		m := newService(t, t.TempDir())
		if err = m.Connect(ctx(t), inv.String(), fmt.Sprintf("Computer %d", i)); err != nil {
			t.Fatal(err)
		}
		m.SetPresence(func() (Presence, error) { return Presence{}, nil })
		clients[i] = m
	}
	n, _ := clients[0].Network()
	if _, err := clients[0].PairedTeam(ctx(t), n, NetworkTeamRequest{Action: "team-create", Name: "Studio"}); err != nil {
		t.Fatal(err)
	}
	loseNext.Store(true)
	before := teamCalls.Load()
	if v, err := clients[0].PairedTeam(ctx(t), n, NetworkTeamRequest{Action: "team-status"}); err != nil || v.Name != "Studio" || teamCalls.Load() != before+2 {
		t.Fatal("lost team snapshot should recover with one read-only probe", err)
	}
	loseNext.Store(true)
	before = teamCalls.Load()
	if _, err := clients[0].PairedTeam(ctx(t), n, NetworkTeamRequest{Action: "team-rename-network", Name: "Other"}); err == nil || teamCalls.Load() != before+1 {
		t.Fatal("a mutation with an unknown outcome must never be resubmitted")
	}
	run, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	var watches sync.WaitGroup
	defer func() { cancel(); watches.Wait() }()
	for _, m := range clients[:publicPollLimit] {
		watches.Go(func() { member, _ := m.Network(); _, _ = m.WaitInbox(run, member, 0) })
	}
	for {
		b.polls.mu.Lock()
		active := b.polls.total
		b.polls.mu.Unlock()
		if active == publicPollLimit {
			break
		}
		select {
		case <-run.Done():
			t.Fatal("inbox watches not established")
		case <-time.After(time.Millisecond):
		}
	}
	// A full reply can reach the client before the server releases the
	// closed connection's slot. Hold accounting for one wave while the
	// same clients send the next one.
	previousWave := make(chan struct{})
	var releasePrevious sync.Once
	release := func() { releasePrevious.Do(func() { close(previousWave) }) }
	defer release()
	releaseBarrier.Store(&previousWave)
	for round := 0; round < 12; round++ {
		var reads sync.WaitGroup
		for i, m := range clients {
			reads.Go(func() {
				member, _ := m.Network()
				switch (i + round) % 3 {
				case 0:
					s, err := m.PairedTeam(run, member, NetworkTeamRequest{Action: "team-status"})
					if err != nil || s.Name != "Studio" {
						t.Errorf("team status lost on round %d: %v", round, err)
					}
				case 1:
					m.ReportPresence(run)
					if status := m.Status().Member; !status.Reachable || status.Error != "" {
						t.Errorf("presence interrupted on round %d: %q", round, status.Error)
					}
				case 2:
					if _, err := m.Inbox(run, member, 0); err != nil {
						t.Errorf("inbox interrupted on round %d: %v", round, err)
					}
				}
			})
		}
		reads.Wait()
		if round == 0 {
			releaseBarrier.Store(nil)
		}
		if round == 1 {
			release()
		}
		if t.Failed() {
			return
		}
	}
}
