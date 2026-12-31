package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultPort is the broker's port unless the owner picks another.
const DefaultPort = 47100

// Scopes of a hosted broker: "local" listens on 127.0.0.1 only, "lan" on all
// interfaces for this computer and private networks, "internet" on all
// interfaces for public addresses too (T-182, D-137). Access beyond this
// computer is always the owner's choice.
const (
	ScopeLocal    = "local"
	ScopeLAN      = "lan"
	ScopeInternet = "internet"
)

// Settings is the hosted broker's saved configuration.
type Settings struct {
	Enabled bool   `json:"enabled"`
	Scope   string `json:"scope"`
	Port    int    `json:"port"`
	// PublicAddress is the address other computers reach this one by from
	// the internet (host:port), given by the owner for the internet scope:
	// the program cannot know the router's address or its forwarded port.
	PublicAddress string `json:"public_address,omitempty"`
}

// HostStatus is what the window shows about the broker on this computer.
type HostStatus struct {
	Enabled   bool     `json:"enabled"`
	Running   bool     `json:"running"`
	Scope     string   `json:"scope"`
	Port      int      `json:"port"`
	Addresses []string `json:"addresses"`
	// PublicAddress: see Settings.PublicAddress.
	PublicAddress string   `json:"public_address,omitempty"`
	BrokerID      string   `json:"broker_id,omitempty"`
	Fingerprint   string   `json:"fingerprint,omitempty"`
	Devices       []Device `json:"devices"`
	// OpenInvitations are the IDs of invitations not used yet and not
	// expired, so the window can hide a code once it is spent.
	OpenInvitations []string `json:"open_invitations"`
	HostPeer        string   `json:"host_peer,omitempty"`
	Error           string   `json:"error,omitempty"`
	DiscoveryError  string   `json:"discovery_error,omitempty"`
}

// MemberStatus is what the window shows about this device's connection. It
// never contains the device key.
type MemberStatus struct {
	Connected   bool   `json:"connected"`
	Address     string `json:"address,omitempty"`
	BrokerID    string `json:"broker_id,omitempty"`
	DeviceID    string `json:"device_id,omitempty"`
	DeviceName  string `json:"device_name,omitempty"`
	ConnectedAt string `json:"connected_at,omitempty"`
	CheckedAt   string `json:"checked_at,omitempty"`
	Reachable   bool   `json:"reachable"`
	Error       string `json:"error,omitempty"`
}

// Status is the whole server state for the window.
type Status struct {
	Host   HostStatus   `json:"host"`
	Member MemberStatus `json:"member"`
	// Peers are the other computers of this computer's network: the devices
	// of the hosted broker, or the computers of the broker this computer
	// joined. This computer is not among them.
	Peers []Peer `json:"peers"`
	// Accept is whether this computer runs tasks that other computers of
	// its network start (T-037); the client fills it in.
	Accept bool `json:"accept"`
	// LogShare is whether this computer gives the end of its log to the
	// coordinators of the other computers (T-057); the client fills it in.
	LogShare bool `json:"log_share"`
	// Network is the last problem with sending or reading task messages,
	// if any; the client fills it in.
	Network  string          `json:"network_error,omitempty"`
	Transfer *ServerTransfer `json:"transfer,omitempty"`
}

// Service runs the broker hosted by the background client and keeps this
// device's connection to a broker. Its files live in the client's data
// directory: broker/ for the hosted broker, server-connection.json for the
// connection (private to the owner, holds the device key).
type Service struct {
	root string
	base context.Context

	// op serializes starting and stopping the hosted broker; mu guards the
	// fields and is released while a stopping server finishes.
	op       sync.Mutex
	mu       sync.Mutex
	settings Settings
	// readySkip is until when reports leave out readiness, after the host
	// refused it (an older host, T-070).
	readySkip            time.Time
	launcherDisabledSkip time.Time
	sharedHistorySkip    time.Time
	sharedReportsSkip    time.Time
	nativeLevelsSkip     time.Time
	extendedHarnessSkip  time.Time
	sand3DSkip           time.Time
	openAISkip           time.Time
	harnessDefaultSkip   time.Time
	modelDetailsSkip     time.Time
	localInventorySkip   time.Time
	// versionSkip is the same for the program version (T-078).
	versionSkip time.Time
	// computerSkip is the same for the computer's lasting id (T-132).
	computerSkip time.Time
	// outboxSkip is the same for the unsent-messages count (T-150) and the
	// running workers (T-149), both new in 0.67.
	outboxSkip time.Time
	// updatePendingSkip is the same for a queued Messenger update (T-155).
	updatePendingSkip    time.Time
	updateRequestSkip    time.Time
	updateInstallingSkip time.Time
	// limitSkip is the same for the checked limit fields (T-191).
	limitSkip          time.Time
	authenticationSkip time.Time
	workspaceSkip      time.Time
	workspaceHints     map[string]workspaceHint
	// usageSkip is the same for usage. usageSent is the version of this
	// computer's usage that usageTo (broker/device) last accepted, at
	// usageAt; usageCopies holds the other computers' usage from there.
	usageSkip    time.Time
	usageSent    string
	usageAt      time.Time
	usageTo      string
	usageCopies  map[string]PresenceUsageReport
	broker       *Broker
	stop         context.CancelFunc
	done         chan struct{}
	hostErr      string
	discoveryErr string

	transferStatus   *ServerTransfer
	transferAttempt  string
	transferRevision uint64
	member           *Connection
	modelClient      *http.Client
	batchSkipNetwork Network
	batchSkipUntil   time.Time
	// former are this computer's own devices from earlier connections.
	former         []formerDevice
	lastMemberRead time.Time
	checkedAt      string
	reachable      bool
	memberErr      string
	damaged        bool // the connection file exists but cannot be read
	connecting     bool

	// presence reports this computer's agents; peers is the member's last
	// list of computers from its broker.
	contextCache    CodexContextSettings
	personalChat    PersonalChatHandler
	teamNetworkName func() string
	teamRename      func(string, string) error
	teamLeave       func(context.Context, string) error
	teamRoster      func(string) *NetworkTeamRoster
	teamPolicy      func(string, *TeamPolicySelection) (*TeamPolicySelection, error)
	hostRename      func(string) error
	assignedName    func(string) error
	presence        func() (Presence, error)
	presenceWake    chan struct{}
	peers           []Peer
	peersAt         time.Time

	// interfaces lists this computer's addresses; replaced in tests.
	interfaces func() ([]net.Addr, error)
}

// NewService loads the saved settings and connection. It starts nothing and
// never fails: an unreadable file is shown in the window instead, so server
// settings can never keep the client from starting.
func NewService(ctx context.Context, root string) *Service {
	s := &Service{root: root, base: ctx, settings: Settings{Scope: ScopeLocal, Port: DefaultPort}, interfaces: net.InterfaceAddrs, presenceWake: make(chan struct{}, 1)}
	raw, err := os.ReadFile(s.settingsPath())
	if err == nil {
		var saved Settings
		if json.Unmarshal(raw, &saved) == nil && validScope(saved.Scope) && validPort(saved.Port) {
			s.settings = saved
		} else {
			s.hostErr = "файл настроек сервера повреждён, сервер остановлен: " + s.settingsPath()
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		s.hostErr = "не удалось прочитать настройки сервера: " + err.Error()
	}
	raw, err = os.ReadFile(s.connectionPath())
	if err == nil {
		var c Connection
		if json.Unmarshal(raw, &c) != nil || !c.Valid() {
			// Kept as it is; the client still starts and the window says so.
			s.memberErr = "файл подключения к серверу повреждён: " + s.connectionPath() + ". Нажмите «Отключить», чтобы удалить его, или исправьте файл"
			s.damaged = true
		} else {
			s.member = &c
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		s.memberErr = "не удалось прочитать подключение к серверу: " + err.Error()
		s.damaged = true
	}
	if raw, err := os.ReadFile(s.formerPath()); err == nil {
		_ = json.Unmarshal(raw, &s.former)
	}
	return s
}

func (s *Service) settingsPath() string   { return filepath.Join(s.root, "broker", "settings.json") }
func (s *Service) connectionPath() string { return filepath.Join(s.root, "server-connection.json") }

func validScope(scope string) bool {
	return scope == ScopeLocal || scope == ScopeLAN || scope == ScopeInternet
}

// listensWide says whether a scope listens on every interface.
func listensWide(scope string) bool { return scope == ScopeLAN || scope == ScopeInternet }

var publicHostName = regexp.MustCompile(`^(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?))*$`)

// PublicAddress checks the owner's external address for the internet scope:
// an IP address or a domain name, with a port or, without one, the server's
// port. It returns host:port.
func PublicAddress(address string, port int) (string, error) {
	bad := errors.New("внешний адрес: IP-адрес или домен, при необходимости с портом через двоеточие, например 203.0.113.7:47100")
	address = strings.TrimSpace(address)
	if address == "" || len(address) > 253 || strings.ContainsAny(address, "/?#@ \t") {
		return "", bad
	}
	host, p, err := net.SplitHostPort(address)
	if err != nil {
		host, p = strings.Trim(address, "[]"), strconv.Itoa(port)
	}
	if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
		return "", bad
	}
	if ip := net.ParseIP(host); ip == nil {
		if !publicHostName.MatchString(host) || !strings.Contains(host, ".") {
			return "", bad
		}
	} else if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return "", bad
	}
	out := net.JoinHostPort(host, p)
	if validAddress(out) != nil {
		return "", bad
	}
	return out, nil
}

func validPort(port int) bool { return port >= 1024 && port <= 65535 }

// Start starts the hosted broker if the owner enabled it. A failure is kept
// for the window; it does not stop the client.
func (s *Service) Start() {
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings.Enabled {
		if err := s.startLocked(); err != nil {
			s.hostErr = err.Error()
		}
	}
}

func (s *Service) startLocked() error {
	if s.broker != nil {
		return nil
	}
	b, err := Open(filepath.Join(s.root, "broker"))
	if err != nil {
		return err
	}
	listen := net.JoinHostPort("127.0.0.1", strconv.Itoa(s.settings.Port))
	if listensWide(s.settings.Scope) {
		listen = net.JoinHostPort("", strconv.Itoa(s.settings.Port))
	}
	var ln net.Listener
	if s.settings.Scope == ScopeInternet {
		ln, err = b.ListenPublic(listen)
	} else {
		ln, err = b.Listen(listen)
	}
	if err != nil {
		b.Close()
		var op *net.OpError
		if errors.As(err, &op) {
			return fmt.Errorf("порт %d занят или недоступен: %v", s.settings.Port, op.Err)
		}
		return err
	}
	b.teamRoster = s.teamRoster
	b.teamPolicy = s.teamPolicy
	b.teamLeave = s.teamLeave
	b.teamNetworkName = s.teamNetworkName
	b.personalChat = s.personalChat
	b.teamRename = s.teamRename
	b.hostRename = s.hostRename
	b.manageInviteAddr = func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.defaultInviteAddressLocked()
	}
	b.transferComplete = func(redir ServerRedirect, oldHostPeer, oldHostKey string) error {
		conn := Connection{
			Address:     redir.Address,
			BrokerID:    redir.BrokerID,
			Fingerprint: redir.Fingerprint,
			DeviceID:    oldHostPeer,
			DeviceKey:   oldHostKey,
			DeviceName:  b.currentHostName(),
			ConnectedAt: time.Now().UTC().Format(time.RFC3339),
		}
		raw, err := json.Marshal(conn)
		if err != nil {
			return err
		}
		if err := writeFile(s.connectionPath(), raw); err != nil {
			return err
		}
		s.mu.Lock()
		s.setMemberLocked(&conn)
		s.reachable = true
		s.memberErr = ""
		s.settings.Enabled = false
		_ = s.saveSettingsLocked()
		s.mu.Unlock()
		return nil
	}
	b.teamAddress = func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		if addrs := s.addressesLocked(); len(addrs) != 0 {
			return "https://" + addrs[0]
		}
		return ""
	}
	ctx, cancel := context.WithCancel(s.base)
	done := make(chan struct{})
	s.broker, s.stop, s.done, s.hostErr = b, cancel, done, ""
	s.discoveryErr = ""
	// Discovery for short invitations (T-052). If the port is taken, only
	// the long code works; nothing else depends on it.
	discoveryAt := net.JoinHostPort("127.0.0.1", strconv.Itoa(DiscoveryPort))
	if listensWide(s.settings.Scope) {
		discoveryAt = net.JoinHostPort("", strconv.Itoa(DiscoveryPort))
	}
	if pc, err := net.ListenPacket("udp4", discoveryAt); err == nil {
		port := s.settings.Port
		go serveDiscovery(ctx, pc, func() (discoverAnswer, bool) {
			return discoverAnswer{V: 1, Broker: b.id, Port: port}, b.ShortActive()
		})
	} else {
		s.discoveryErr = fmt.Sprintf("Поиск по шести цифрам недоступен: порт UDP %d занят или запрещён. Используйте длинный код.", DiscoveryPort)
	}
	go func() {
		// Serve returns after every request has ended; only then are the
		// database and the lock released, and only then is the broker
		// marked stopped, so a restart never meets its own lock.
		err := b.Serve(ctx, ln)
		failed := err != nil && ctx.Err() == nil
		cancel()
		b.Close()
		s.mu.Lock()
		if failed {
			s.hostErr = "сервер остановился: " + err.Error()
		}
		if s.broker == b {
			s.broker, s.stop, s.done = nil, nil, nil
		}
		s.mu.Unlock()
		close(done)
	}()
	return nil
}

// stopLocked stops the hosted broker and waits until it has released its
// data. It drops mu while waiting.
func (s *Service) stopLocked() {
	if s.done == nil {
		return
	}
	stop, done := s.stop, s.done
	s.mu.Unlock()
	stop()
	<-done
	s.mu.Lock()
}

// Enable saves the settings and (re)starts the hosted broker with them. The
// settings are saved only if the broker started.
func (s *Service) Enable(scope string, port int) error {
	return s.EnableWith(Settings{Scope: scope, Port: port})
}

// EnableWith is Enable with every setting, the external address of the
// internet scope included.
func (s *Service) EnableWith(want Settings) error {
	scope, port := want.Scope, want.Port
	if !validScope(scope) {
		return errors.New("доступ: только этот компьютер, локальная сеть или интернет")
	}
	if port == 0 {
		port = DefaultPort
	}
	if !validPort(port) {
		return errors.New("порт должен быть от 1024 до 65535")
	}
	public := ""
	if scope == ScopeInternet {
		var err error
		if public, err = PublicAddress(want.PublicAddress, port); err != nil {
			return err
		}
	}
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	// A computer either hosts its network or belongs to another one, never
	// both: tasks would go through one while the owner watches the other.
	if s.member != nil || s.damaged {
		return errors.New("этот компьютер подключён к другому серверу; сначала отключите его")
	}
	previous := s.settings
	s.stopLocked()
	s.settings = Settings{Enabled: true, Scope: scope, Port: port, PublicAddress: public}
	if err := s.startLocked(); err != nil {
		s.settings = previous
		if previous.Enabled {
			if again := s.startLocked(); again != nil {
				s.hostErr = again.Error()
			}
		}
		return err
	}
	if err := s.saveSettingsLocked(); err != nil {
		// Not remembered means not on: go back to what was saved.
		s.stopLocked()
		s.settings = previous
		if previous.Enabled {
			if again := s.startLocked(); again != nil {
				s.hostErr = again.Error()
			}
		}
		return fmt.Errorf("не удалось сохранить настройки сервера: %w", err)
	}
	return nil
}

// Disable stops the hosted broker. Its data (identity, devices) is kept, so
// turning it on again keeps the devices.
func (s *Service) Disable() error {
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
	s.settings.Enabled = false
	s.hostErr = ""
	return s.saveSettingsLocked()
}

func (s *Service) saveSettingsLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.settingsPath()), 0o700); err != nil {
		return err
	}
	raw, _ := json.Marshal(s.settings)
	return writeFile(s.settingsPath(), raw)
}

// Close stops the hosted broker and releases idle model connections.
func (s *Service) Close() {
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeModelClientLocked()
	s.stopLocked()
}

// addressesLocked lists the addresses other devices may use.
func (s *Service) addressesLocked() []string {
	port := strconv.Itoa(s.settings.Port)
	if !listensWide(s.settings.Scope) {
		return []string{net.JoinHostPort("127.0.0.1", port)}
	}
	out := []string{}
	if s.settings.Scope == ScopeInternet && s.settings.PublicAddress != "" {
		out = append(out, s.settings.PublicAddress)
	}
	addrs, _ := s.interfaces()
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.To4() == nil || !ipnet.IP.IsPrivate() {
			continue
		}
		out = append(out, net.JoinHostPort(ipnet.IP.String(), port))
	}
	return out
}

// Invite creates an invitation for one of the broker's addresses.
func (s *Service) Invite(address string) (InviteCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broker == nil {
		return InviteCode{}, errors.New("сначала запустите сервер")
	}
	allowed := false
	for _, a := range s.addressesLocked() {
		allowed = allowed || a == address
	}
	if !allowed {
		return InviteCode{}, errors.New("выберите один из адресов этого сервера")
	}
	code, err := s.broker.Invite(address)
	if s.discoveryErr != "" {
		code.Short = ""
		code.ShortExpiresAt = ""
		code.ShortUnavailable = s.discoveryErr
	}
	return code, err
}

// Revoke revokes a device of the hosted broker.
func (s *Service) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broker == nil {
		return errors.New("сначала запустите сервер")
	}
	return s.broker.Revoke(id)
}

// Connect joins a broker with an invitation. A device belongs to one broker:
// joining another one needs an explicit disconnect first, so nothing is ever
// sent to a new broker silently. A computer that hosts a broker stops it
// first: it hosts its network or joins another one, not both.
func (s *Service) Connect(ctx context.Context, code, name string) error {
	short := shortCodeOf(code)
	var inv Invitation
	if short == "" {
		var err error
		if inv, err = ParseInvitation(code); err != nil {
			return err
		}
	}
	s.mu.Lock()
	switch {
	case s.broker != nil || s.settings.Enabled:
		s.mu.Unlock()
		return errors.New("на этом компьютере запущен свой сервер; сначала остановите его")
	case s.member != nil:
		s.mu.Unlock()
		return errors.New("этот компьютер уже подключён к серверу; сначала отключите его")
	case s.damaged:
		s.mu.Unlock()
		return errors.New("файл подключения к серверу повреждён; сначала нажмите «Отключить»")
	case s.connecting:
		s.mu.Unlock()
		return errors.New("подключение уже выполняется")
	}
	// Only one registration at a time, so no second device is left on a
	// broker with a key nobody keeps.
	s.connecting = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.connecting = false
		s.mu.Unlock()
	}()
	if short != "" {
		var err error
		if inv, err = pairOnNetwork(ctx, short); err != nil {
			return err
		}
	}
	c, err := Register(ctx, inv, name)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(c)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeFile(s.connectionPath(), raw); err != nil {
		return err
	}
	s.setMemberLocked(&c)
	s.checkedAt, s.reachable, s.memberErr = time.Now().UTC().Format(time.RFC3339), true, ""
	return nil
}

// CheckConnection asks the broker whether this device is still a member.
func (s *Service) CheckConnection(ctx context.Context) error {
	s.mu.Lock()
	if s.member == nil {
		s.mu.Unlock()
		return errors.New("этот компьютер не подключён к серверу")
	}
	c := *s.member
	s.mu.Unlock()
	_, err := Check(ctx, c)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.member == nil || s.member.DeviceID != c.DeviceID {
		return err
	}
	s.checkedAt, s.reachable, s.memberErr = time.Now().UTC().Format(time.RFC3339), err == nil, ""
	if err != nil {
		s.memberErr = err.Error()
	}
	return err
}

// Disconnect forgets this device's connection. The device first leaves the
// broker, so the others stop listing it; if the broker cannot be reached or
// is older than leaving, the device stays listed there until its owner
// revokes it. Either way this computer remembers the device as a former one
// of its own and never lists it as another computer.
func (s *Service) Disconnect(ctx context.Context) error {
	s.mu.Lock()
	var c *Connection
	if s.member != nil {
		copied := *s.member
		c = &copied
	}
	own := s.broker
	s.mu.Unlock()
	if c != nil {
		if own != nil && own.ID() == c.BrokerID {
			_ = own.Revoke(c.DeviceID)
		} else {
			call, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = Leave(call, *c)
			cancel()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.connectionPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if c != nil {
		s.rememberFormerLocked(c.BrokerID, c.DeviceID)
	}
	s.setMemberLocked(nil)
	s.checkedAt, s.reachable, s.memberErr, s.damaged, s.peers = "", false, "", false, nil
	return nil
}

// formerDevice is a device this computer had on a broker before it
// disconnected.
type formerDevice struct {
	BrokerID string `json:"broker_id"`
	DeviceID string `json:"device_id"`
}

// maxFormer bounds the remembered former devices.
const maxFormer = 32

func (s *Service) formerPath() string { return filepath.Join(s.root, "server-former.json") }

func (s *Service) rememberFormerLocked(brokerID, deviceID string) {
	for _, f := range s.former {
		if f.BrokerID == brokerID && f.DeviceID == deviceID {
			return
		}
	}
	s.former = append(s.former, formerDevice{BrokerID: brokerID, DeviceID: deviceID})
	if len(s.former) > maxFormer {
		s.former = s.former[len(s.former)-maxFormer:]
	}
	// Only a list to hide; a failed write shows the device again after a
	// restart, nothing worse.
	if raw, err := json.Marshal(s.former); err == nil {
		_ = writeFile(s.formerPath(), raw)
	}
}

// formerLocked reports whether id was this computer's own device on broker.
func (s *Service) formerLocked(brokerID, id string) bool {
	for _, f := range s.former {
		if f.BrokerID == brokerID && f.DeviceID == id {
			return true
		}
	}
	return false
}

// MemberName is the name this computer has on the server it joined; empty
// when it joined none.
func (s *Service) MemberName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.member == nil {
		return ""
	}
	return s.member.DeviceName
}

// Status reports the hosted broker and the connection.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := HostStatus{Enabled: s.settings.Enabled, Running: s.broker != nil, Scope: s.settings.Scope, Port: s.settings.Port, PublicAddress: s.settings.PublicAddress, Devices: []Device{}, OpenInvitations: []string{}, Error: s.hostErr, DiscoveryError: s.discoveryErr}
	transfer := s.transferStatus
	if s.broker != nil {
		h.Addresses = s.addressesLocked()
		h.BrokerID, h.Fingerprint, h.HostPeer = s.broker.ID(), s.broker.Fingerprint(), s.broker.HostPeerID()
		if devices, err := s.broker.Devices(); err == nil {
			h.Devices = devices
		} else if h.Error == "" {
			h.Error = "список устройств не читается: " + err.Error()
		}
		if open, err := s.broker.OpenInvitations(); err == nil {
			h.OpenInvitations = open
		}
		if tr, err := s.broker.ServerTransferStatus(); err == nil && tr != nil {
			transfer = tr
		}
	}
	if h.Addresses == nil {
		h.Addresses = []string{}
	}
	m := MemberStatus{CheckedAt: s.checkedAt, Reachable: s.reachable, Error: s.memberErr}
	if s.member != nil {
		m.Connected, m.Address, m.BrokerID, m.DeviceID, m.DeviceName, m.ConnectedAt = true, s.member.Address, s.member.BrokerID, s.member.DeviceID, s.member.DeviceName, s.member.ConnectedAt
	}
	return Status{Host: h, Member: m, Peers: s.peersLocked(), Transfer: transfer}
}

// WindowPeers returns the same roster as Status without reading host devices,
// invitations, network addresses or pending server transfers on each tick.
func (s *Service) WindowPeers() []Peer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peersLocked()
}

func (s *Service) peersLocked() []Peer {
	peers := []Peer{}
	if s.broker != nil {
		hostPeer := s.broker.HostPeerID()
		if roster, err := s.broker.Roster(nil); err == nil {
			for _, p := range roster {
				// A computer that joined its own server is not its own peer.
				if p.ID != hostPeer && (s.member == nil || p.ID != s.member.DeviceID) && !s.formerLocked(s.broker.ID(), p.ID) {
					peers = append(peers, p)
				}
			}
		}
	} else if s.member != nil {
		// Ages grow while no new list arrives, so a lost connection shows
		// every computer as not reporting.
		late := int(time.Since(s.peersAt) / time.Second)
		for _, p := range s.peers {
			// A device under this computer's own name is its earlier one,
			// left there when it joined again (a host before preview.59
			// still lists it).
			if p.ID != s.member.DeviceID && !s.formerLocked(s.member.BrokerID, p.ID) && !strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(s.member.DeviceName)) {
				if p.Age >= 0 {
					p.Age += late
				}
				if p.ContactAge != nil {
					age := *p.ContactAge + late
					p.ContactAge = &age
				}
				s.applyWorkspaceHint(&p)
				peers = append(peers, p)
			}
		}
	}
	return peers
}

// Summary is the one-word server state for the status command:
// not_configured, hosting, connected or hosting+connected.
func (s *Service) Summary() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.broker != nil && s.member != nil:
		return "hosting+connected"
	case s.broker != nil:
		return "hosting"
	case s.member != nil:
		return "connected"
	}
	return "not_configured"
}

// SetTeamNetworkName installs the host name reader before the service starts.
func (s *Service) SetTeamNetworkName(fn func() string, rename func(string, string) error) {
	s.teamNetworkName = fn
	s.teamRename = rename
}

// SetTeamPolicyHandler installs the host callback before the service starts.
func (s *Service) SetTeamPolicyHandler(fn func(string, *TeamPolicySelection) (*TeamPolicySelection, error)) {
	s.teamPolicy = fn
}

// SetTeamLeaveHandler installs the host departure callback before startup.
func (s *Service) SetTeamLeaveHandler(fn func(context.Context, string) error) {
	s.teamLeave = fn
}

// Network is the network this computer exchanges tasks in: the broker it
// hosts, or else the broker it joined. Self is this computer's ID there.
type Network struct {
	BrokerID string
	Self     string
}

// ErrNetworkChanged means the network changed while a message was on its
// way; nothing was sent or read.
var ErrNetworkChanged = errors.New("сеть изменилась")

// Network returns the current network, if any.
func (s *Service) Network() (Network, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.networkLocked()
}

func (s *Service) networkLocked() (Network, bool) {
	if s.broker != nil {
		return Network{BrokerID: s.broker.ID(), Self: s.broker.HostPeerID()}, true
	}
	if s.member != nil {
		return Network{BrokerID: s.member.BrokerID, Self: s.member.DeviceID}, true
	}
	return Network{}, false
}

// Send sends a message to another computer of the network n.
func (s *Service) Send(ctx context.Context, n Network, to, opID string, body []byte) error {
	s.mu.Lock()
	current, ok := s.networkLocked()
	if !ok || current != n {
		s.mu.Unlock()
		return ErrNetworkChanged
	}
	if s.broker != nil {
		b := s.broker
		s.mu.Unlock()
		return b.Send(b.HostPeerID(), to, opID, body)
	}
	c := *s.member
	client := s.mailClientLocked()
	s.mu.Unlock()
	return sendMessageWith(ctx, client, c, to, opID, body)
}

// Inbox acknowledges this computer's messages up to after and returns the
// next ones from the network n.
func (s *Service) Inbox(ctx context.Context, n Network, after int64) ([]Message, error) {
	s.mu.Lock()
	current, ok := s.networkLocked()
	if !ok || current != n {
		s.mu.Unlock()
		return nil, ErrNetworkChanged
	}
	if s.broker != nil {
		b := s.broker
		s.mu.Unlock()
		return b.Inbox(b.HostPeerID(), after)
	}
	c := *s.member
	s.mu.Unlock()
	call, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	messages, err := ReadInbox(call, c, after)
	if err == nil {
		// ReadInbox verified both identities. This is evidence of contact only,
		// never a fresh roster, capability report or delivery acknowledgment.
		s.noteMemberRead(c)
	}
	return messages, err
}

// Only validated reads for this exact membership can corroborate presence.
func (s *Service) noteMemberRead(c Connection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.member != nil && *s.member == c {
		s.lastMemberRead = time.Now()
	}
}

// shortCodeOf returns the 6 digits of a short invitation code, which the
// owner may type with spaces or a dash; empty if code is not one.
func shortCodeOf(code string) string {
	digits := strings.NewReplacer(" ", "", "-", "", "\u00a0", "").Replace(strings.TrimSpace(code))
	if !ValidShortCode(digits) {
		return ""
	}
	return digits
}

// pairOnNetwork finds the host with an open short invitation and proves the
// code to it.
func pairOnNetwork(ctx context.Context, code string) (Invitation, error) {
	hosts, err := Discover(ctx, 2*time.Second)
	if err != nil {
		return Invitation{}, err
	}
	if len(hosts) == 0 {
		return Invitation{}, ErrNoHost
	}
	return pairCandidates(ctx, hosts, code)
}

// pairCandidates tries the code on the hosts that answered discovery, in
// order. Anyone on the network can answer, so a candidate that cannot prove
// the code or has no invitation does not end the search. Each server (told
// apart by its certificate) is asked once: the real host may answer on
// several addresses, and every exchange with it costs one of its tries. A
// host that proved the code and then refused this computer's proof is
// final.
func pairCandidates(ctx context.Context, hosts []string, code string) (Invitation, error) {
	asked := map[string]bool{}
	var unproven, gone, last error
	for _, address := range hosts {
		inv, fp, err := pairShort(ctx, address, code, asked)
		if fp != "" {
			asked[fp] = true
		}
		switch {
		case err == nil, errors.Is(err, ErrShortCode):
			return inv, err
		case errors.Is(err, errSkipped):
		case errors.Is(err, errUnproven):
			unproven = ErrShortCode
		case errors.Is(err, ErrShortGone):
			gone = err
		default:
			last = err
		}
	}
	for _, err := range []error{unproven, gone, last} {
		if err != nil {
			return Invitation{}, err
		}
	}
	return Invitation{}, ErrNoHost
}
