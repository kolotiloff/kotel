package broker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTeamProtocolScope(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	invite, key := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if _, err = b.db.Exec("INSERT INTO meta(key,value) VALUES('team_name','Fixture'),('team_invite_hash',?)", hash(invite)); err != nil {
		t.Fatal(err)
	}
	send := func(path, key string, payload any) int {
		t.Helper()
		raw, e := json.Marshal(payload)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		b.Handler().ServeHTTP(w, r)
		return w.Code
	}
	if got := send("/v1/team", invite, TeamCall{Version: 1, Action: "join", KeyHash: hash(key)}); got != http.StatusOK {
		t.Fatalf("join: %d", got)
	}
	for _, size := range []int{64, 65, 80, 81} {
		q := TeamCall{Version: 1, Action: "sync", Offer: TeamOffer{Name: "Host", Network: "Local", Models: []string{strings.Repeat("m", size)}}}
		if code := send("/v1/team", key, q); (code == 200) != (size <= 80) {
			t.Fatalf("model length %d: %d", size, code)
		}
	}
	for _, version := range []string{"1.0.25-preview.120", "invalid version"} {
		q := TeamCall{Version: 1, Action: "sync", Offer: TeamOffer{Name: "Host", Network: "Local", Version: version}}
		if code := send("/v1/team", key, q); (code == http.StatusOK) != (version == "1.0.25-preview.120") {
			t.Fatalf("version %q: %d", version, code)
		}
	}
	for _, path := range []string{"/v1/presence", "/v1/inbox", "/v1/tasks"} {
		if code := send(path, key, map[string]any{}); code == 200 {
			t.Fatalf("team key accepted by %s", path)
		}
	}
	if code := send(networkTeamPath, key, NetworkTeamRequest{Action: "team-status"}); code != http.StatusUnauthorized {
		t.Fatalf("team credential at network setup: %d", code)
	}
	if code := send(networkTeamPath, key, NetworkTeamRequest{Action: "team-policy", Grant: &TeamPolicySelection{Policy: "allow"}}); code != http.StatusUnauthorized {
		t.Fatalf("foreign team credential accepted for permission update: %d", code)
	}
	for _, q := range []any{
		TeamCall{Version: 2, Action: "sync"},
		TeamCall{Version: 1, Action: "admin"},
		map[string]any{"version": 1, "action": "send", "frame": map[string]string{"kind": "start", "role": "coordinator"}},
	} {
		if code := send("/v1/team", key, q); code == 200 {
			t.Fatal("accepted incompatible team request")
		}
	}
	checkSeats := func(want int) {
		t.Helper()
		tx, err := b.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		book, err := loadChat(tx)
		if err != nil || len(book.Unbound) != want || len(book.People) != want || len(book.Groups[0].Seats) != want || len(book.Devices) != 0 {
			t.Fatal("automatic membership must follow team membership without adding a device", err)
		}
	}
	checkSeats(1)
	if code := send("/v1/team", key, TeamCall{Version: 1, Action: "leave"}); code != 200 {
		t.Fatal("leave refused")
	}
	checkSeats(0)
	if code := send("/v1/team", key, TeamCall{Version: 1, Action: "sync", Offer: TeamOffer{Name: "Host", Network: "Local"}}); code == 200 {
		t.Fatal("revoked membership accepted")
	}
}

func TestPairedTeamEnrollment(t *testing.T) {
	host := newService(t, t.TempDir())
	if err := host.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	pair := func(name string) *Service {
		t.Helper()
		code, err := host.Invite(host.Status().Host.Addresses[0])
		if err != nil {
			t.Fatal(err)
		}
		member := newService(t, t.TempDir())
		if err := member.Connect(ctx(t), code.Code, name); err != nil {
			t.Fatal(err)
		}
		return member
	}
	first, second := pair("Laptop"), pair("Desktop")
	// Both computers can act for the network, but only one team can be created.
	errs := make(chan error, 2)
	for _, member := range []*Service{first, second} {
		n, _ := member.Network()
		go func(m *Service, n Network) {
			_, err := m.PairedTeam(context.Background(), n, NetworkTeamRequest{Action: "team-create", Name: "Studio"})
			errs <- err
		}(member, n)
	}
	var accepted, already int
	for i := 0; i < 2; i++ {
		err := <-errs
		switch {
		case err == nil:
			accepted++
		case err.Error() == errTeamJoined.Error():
			already++
		default:
			t.Fatal(err)
		}
	}
	if accepted != 1 || already != 1 {
		t.Fatalf("created %d, already joined %d", accepted, already)
	}
	c, err := host.TeamConnection()
	if err != nil || !c.Owner || c.Name != "Studio" {
		t.Fatal("host membership missing", err)
	}
	host.Close()
	host.Start()
	n, _ := first.Network()
	view, err := first.PairedTeam(ctx(t), n, NetworkTeamRequest{Action: "team-status"})
	if err != nil || view.Invitation != c.Link() || view.Gateway != host.Status().Host.Addresses[0] {
		t.Fatal("incorrect invitation on member", err)
	}
	first.mu.Lock()
	verified := !first.lastMemberRead.IsZero()
	first.mu.Unlock()
	if !verified {
		t.Fatal("verified team status did not corroborate contact")
	}
	if err := host.Revoke(n.Self); err != nil {
		t.Fatal(err)
	}
	if denied, err := first.PairedTeam(ctx(t), n, NetworkTeamRequest{Action: "team-status"}); !errors.Is(err, ErrRevoked) || denied.Interrupted {
		t.Fatalf("revoked device: %v", err)
	}
}

func TestPairedTeamOlderHost(t *testing.T) {
	old := httptest.NewTLSServer(http.NotFoundHandler())
	defer old.Close()
	pin := sha256.Sum256(old.Certificate().Raw)
	member := newService(t, t.TempDir())
	member.member = &Connection{Address: strings.TrimPrefix(old.URL, "https://"), Fingerprint: hex.EncodeToString(pin[:]), BrokerID: "brk-0000000000000001", DeviceID: "dev-0000000000000001"}
	n, _ := member.Network()
	_, err := member.PairedTeam(ctx(t), n, NetworkTeamRequest{Action: "team-status"})
	if err == nil || !strings.Contains(err.Error(), "Обновите Kotel на сервере") {
		t.Fatalf("older server: %v", err)
	}
}

func TestTeamSyncFallsBackWithoutComputerVersion(t *testing.T) {
	observed := make(chan TeamCall, 4)
	old := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q TeamCall
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case observed <- q:
		default:
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if (q.Host != nil && q.Host.TeamCoordinators) || q.Offer.Version != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, TeamReply{})
	}))
	defer old.Close()
	pin := sha256.Sum256(old.Certificate().Raw)
	c := TeamConnection{
		Invitation: Invitation{Address: strings.TrimPrefix(old.URL, "https://"), Fingerprint: hex.EncodeToString(pin[:]), BrokerID: "brk-0000000000000001"},
		Key:        strings.Repeat("a", 64),
	}
	s := newService(t, t.TempDir())
	if err := s.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.broker.db.Exec("INSERT INTO meta(key,value) VALUES('team_connection',?)", string(raw)); err != nil {
		t.Fatal(err)
	}
	offer := TeamOffer{Network: "Design", Name: "Host", Version: "1.0.25", Project: "Game", Projects: []string{"Game"}}
	if _, transition, err := s.TeamSync(ctx(t), c, TeamCall{Action: "sync", Offer: offer}); err != nil || transition {
		t.Fatalf("older gateway synchronization: transition=%v, err=%v", transition, err)
	}
	if len(observed) != 4 {
		t.Fatalf("expected initial sync and three compatibility retries, got %d requests", len(observed))
	}
	first, withoutAdmins, withoutRoom, withoutVersion := <-observed, <-observed, <-observed, <-observed
	if first.Host == nil || !first.Host.AutoAdmins || withoutAdmins.Host == nil || withoutAdmins.Host.AutoAdmins || !withoutAdmins.Host.TeamCoordinators || !first.Host.TeamCoordinators || first.Offer.Version != offer.Version ||
		withoutRoom.Host == nil || withoutRoom.Host.TeamCoordinators || withoutRoom.Offer.Version != offer.Version ||
		withoutVersion.Host == nil || withoutVersion.Host.TeamCoordinators || withoutVersion.Offer.Version != "" ||
		len(withoutVersion.Offer.Projects) != 1 {
		t.Fatalf("compatibility retries dropped the wrong fields: %+v, %+v, %+v", first, withoutRoom, withoutVersion)
	}
}

func TestStandaloneComputerCanJoinTeamWithoutEnablingServer(t *testing.T) {
	creator := newService(t, t.TempDir())
	if err := creator.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	if err := creator.EnrollTeam(ctx(t), "", "Design Team", ""); err != nil {
		t.Fatalf("create team: %v", err)
	}
	conn, err := creator.TeamConnection()
	if err != nil || conn.Link() == "" {
		t.Fatalf("creator team link: %+v, %v", conn, err)
	}

	// Joiner has not enabled "My Server" yet.
	joiner := newService(t, t.TempDir())
	joiner.mu.Lock()
	joiner.settings.Port = freePort(t)
	joiner.mu.Unlock()

	// Invalid link must fail cleanly without leaving a server enabled.
	if err := joiner.EnrollTeam(ctx(t), "", "", "https://example.invalid/not-a-team"); err == nil {
		t.Fatal("expected invalid link to fail")
	}
	if joiner.Status().Host.Running {
		t.Fatal("invalid link should not leave local server running")
	}

	// Valid link auto-enables local broker and joins the team.
	if err := joiner.EnrollTeam(ctx(t), "", "", conn.Link()); err != nil {
		t.Fatalf("standalone joiner EnrollTeam: %v", err)
	}
	joined, err := joiner.TeamConnection()
	if err != nil || joined.Name != "Design Team" || joined.Key == "" {
		t.Fatalf("unexpected joined connection: %+v, %v", joined, err)
	}
}
