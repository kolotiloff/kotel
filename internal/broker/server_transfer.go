// Safe My Network server transfer between computers (T-449).
//
// Transferring the broker to a chosen paired computer preserves:
//   - the network's broker_id,
//   - every computer's peer ID (the successor keeps its existing dev-* ID as
//     host_peer_id; the former host keeps its previous host peer ID as a paired
//     device with a freshly minted key),
//   - all active devices and their key hashes (including offline computers),
//   - all pending mailbox messages and pending remote renames.
//
// Nothing is deleted or retried automatically on an uncertain outcome.
package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const networkTransferPath = "/v1/network/transfer"

const (
	transferStatePreparing   = "preparing"
	transferStateCopying     = "copying"
	transferStateRedirecting = "redirecting"
	transferStateCompleted   = "completed"
	transferStateUncertain   = "uncertain"
	transferStateFailed      = "failed"
	transferStateCancelled   = "cancelled"
)

// ServerTransfer tracks an active or completed My Network server transfer.
type ServerTransfer struct {
	ID          string `json:"id"`
	FromHost    string `json:"from_host"`
	Target      string `json:"target"`
	TargetName  string `json:"target_name,omitempty"`
	State       string `json:"state"`
	Address     string `json:"address,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Error       string `json:"error,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// ServerRedirect tells paired peers the new pinned broker endpoint after the
// successor has confirmed installation of the transferred state.
type ServerRedirect struct {
	BrokerID    string `json:"broker_id"`
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
	TransferID  string `json:"transfer_id"`
}

type transferDevice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	KeyHash   string `json:"key_hash"`
	CreatedAt string `json:"created_at"`
	LastSeen  string `json:"last_seen,omitempty"`
	RevokedAt string `json:"revoked_at,omitempty"`
}

type transferMailboxRow struct {
	Seq       int64  `json:"seq"`
	Recipient string `json:"recipient"`
	Sender    string `json:"sender"`
	OpID      string `json:"op_id"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

// TransferSnapshot is the full authoritative broker state copied to the
// elected successor during a server transfer.
type TransferSnapshot struct {
	StorageRules  *StorageRules        `json:"storage_rules,omitempty"`
	CodexContexts map[string]int       `json:"codex_contexts,omitempty"`
	BrokerID      string               `json:"broker_id"`
	HostPeer      string               `json:"host_peer"`
	Devices       []transferDevice     `json:"devices"`
	Mailbox       []transferMailboxRow `json:"mailbox"`
	Renames       map[string]string    `json:"renames,omitempty"`
}

type transferRequest struct {
	Action      string `json:"action"`
	TransferID  string `json:"transfer_id"`
	Address     string `json:"address,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Error       string `json:"error,omitempty"`
}

type transferResponse struct {
	BrokerID string            `json:"broker_id"`
	DeviceID string            `json:"device_id"`
	Transfer *ServerTransfer   `json:"transfer,omitempty"`
	Snapshot *TransferSnapshot `json:"snapshot,omitempty"`
	Problem  string            `json:"problem,omitempty"`
}

// ServerTransferStatus returns the current server transfer record, if any.
func (b *Broker) ServerTransferStatus() (*ServerTransfer, error) {
	var raw string
	err := b.db.QueryRow(`SELECT value FROM meta WHERE key='server_transfer'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tr ServerTransfer
	if err := json.Unmarshal([]byte(raw), &tr); err != nil {
		return nil, err
	}
	return &tr, nil
}

func (b *Broker) saveTransfer(tr ServerTransfer) error {
	raw, err := json.Marshal(tr)
	if err != nil {
		return err
	}
	_, err = b.db.Exec(`INSERT OR REPLACE INTO meta(key,value) VALUES('server_transfer',?)`, string(raw))
	return err
}

// StartServerTransfer initiates a server transfer to targetID, which must be an
// active, non-revoked paired device (not the current host).
func (b *Broker) StartServerTransfer(targetID string) (ServerTransfer, error) {
	b.transferMu.Lock()
	defer b.transferMu.Unlock()
	if targetID == "" || targetID == b.HostPeerID() {
		return ServerTransfer{}, errors.New("выберите другой компьютер сети для переноса сервера")
	}
	if cur, err := b.ServerTransferStatus(); err != nil {
		return ServerTransfer{}, err
	} else if cur != nil {
		if cur.State == transferStatePreparing || cur.State == transferStateCopying || cur.State == transferStateRedirecting {
			return *cur, errors.New("перенос сервера уже выполняется")
		}
		if cur.State == transferStateUncertain {
			return *cur, errors.New("сначала проверьте результат предыдущего переноса на обоих компьютерах")
		}
	}
	var targetName string
	err := b.db.QueryRow(`SELECT name FROM devices WHERE id=? AND revoked_at IS NULL`, targetID).Scan(&targetName)
	if errors.Is(err, sql.ErrNoRows) {
		return ServerTransfer{}, errors.New("выбранный компьютер не найден в сети")
	}
	if err != nil {
		return ServerTransfer{}, err
	}
	idHex, err := randomHex(8)
	if err != nil {
		return ServerTransfer{}, err
	}
	now := b.now().UTC().Format(time.RFC3339)
	tr := ServerTransfer{
		ID:         "xfr-" + idHex,
		FromHost:   b.HostPeerID(),
		Target:     targetID,
		TargetName: targetName,
		State:      transferStatePreparing,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := b.saveTransfer(tr); err != nil {
		return ServerTransfer{}, err
	}
	b.transferHostKey = ""
	return tr, nil
}

// CancelServerTransfer aborts a transfer that has not yet been installed on
// the successor. Once redirecting or uncertain, it refuses automatic rollback
// so neither side drops state.
func (b *Broker) CancelServerTransfer() error {
	b.transferMu.Lock()
	defer b.transferMu.Unlock()
	cur, err := b.ServerTransferStatus()
	if err != nil {
		return err
	}
	if cur == nil {
		return nil
	}
	if cur.State != transferStatePreparing {
		return errors.New("отмена возможна только до начала передачи данных")
	}
	cur.State = transferStateCancelled
	cur.UpdatedAt = b.now().UTC().Format(time.RFC3339)
	b.transferHostKey = ""
	return b.saveTransfer(*cur)
}

// ExportTransferSnapshot builds a consistent snapshot of the broker's
// membership, pending mailbox, and pending renames for the elected successor.
// The former host is included as a paired device with oldHostKeyHash.
func (b *Broker) ExportTransferSnapshot(targetID, oldHostKeyHash, oldHostName string) (TransferSnapshot, error) {
	tx, err := b.db.Begin()
	if err != nil {
		return TransferSnapshot{}, err
	}
	defer tx.Rollback()
	snap := TransferSnapshot{
		BrokerID: b.id,
		HostPeer: targetID,
		Renames:  map[string]string{},
	}
	rules, err := loadStorageRules(tx)
	if err != nil {
		return TransferSnapshot{}, err
	}
	snap.StorageRules = &rules
	snap.CodexContexts, err = loadCodexContexts(tx)
	if err != nil {
		return TransferSnapshot{}, err
	}
	rows, err := tx.Query(`SELECT id,name,key_hash,created_at,COALESCE(last_seen,''),COALESCE(revoked_at,'') FROM devices WHERE id<>? ORDER BY created_at, id`, targetID)
	if err != nil {
		return TransferSnapshot{}, err
	}
	for rows.Next() {
		var d transferDevice
		if err := rows.Scan(&d.ID, &d.Name, &d.KeyHash, &d.CreatedAt, &d.LastSeen, &d.RevokedAt); err != nil {
			rows.Close()
			return TransferSnapshot{}, err
		}
		snap.Devices = append(snap.Devices, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return TransferSnapshot{}, err
	}
	rows.Close()
	fromHost := b.HostPeerID()
	if oldHostName == "" {
		oldHostName = hostName
	}
	now := b.now().UTC().Format(time.RFC3339)
	snap.Devices = append(snap.Devices, transferDevice{
		ID:        fromHost,
		Name:      oldHostName,
		KeyHash:   oldHostKeyHash,
		CreatedAt: now,
		LastSeen:  now,
	})
	mrows, err := tx.Query(`SELECT seq,recipient,sender,op_id,body,created_at FROM messages ORDER BY seq`)
	if err != nil {
		return TransferSnapshot{}, err
	}
	for mrows.Next() {
		var m transferMailboxRow
		if err := mrows.Scan(&m.Seq, &m.Recipient, &m.Sender, &m.OpID, &m.Body, &m.CreatedAt); err != nil {
			mrows.Close()
			return TransferSnapshot{}, err
		}
		snap.Mailbox = append(snap.Mailbox, m)
	}
	if err := mrows.Err(); err != nil {
		mrows.Close()
		return TransferSnapshot{}, err
	}
	mrows.Close()
	rrows, err := tx.Query(`SELECT device_id,name FROM device_renames`)
	if err != nil {
		return TransferSnapshot{}, err
	}
	for rrows.Next() {
		var id, name string
		if err := rrows.Scan(&id, &name); err != nil {
			rrows.Close()
			return TransferSnapshot{}, err
		}
		snap.Renames[id] = name
	}
	if err := rrows.Err(); err != nil {
		rrows.Close()
		return TransferSnapshot{}, err
	}
	rrows.Close()
	return snap, nil
}

// ImportTransferSnapshot atomically installs the transferred broker identity,
// devices, mailbox, and pending renames into this broker.
func (b *Broker) ImportTransferSnapshot(snap TransferSnapshot) error {
	if !brokerID.MatchString(snap.BrokerID) || !validMemberID(snap.HostPeer) {
		return errors.New("некорректный снимок переноса сервера")
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR REPLACE INTO meta(key,value) VALUES('broker_id',?),('host_peer_id',?)`, snap.BrokerID, snap.HostPeer); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM devices; DELETE FROM messages; DELETE FROM device_renames; DELETE FROM meta WHERE key='server_transfer'`); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM meta WHERE key=? OR key LIKE 'storage_device:%'", storageRulesKey); err != nil {
		return err
	}
	if snap.StorageRules != nil {
		if !snap.StorageRules.Default.Valid() {
			return errors.New("invalid storage rules")
		}
		for _, p := range snap.StorageRules.Overrides {
			if !p.Valid() {
				return errors.New("invalid storage override")
			}
		}
		if err := saveTeamValue(tx, storageRulesKey, snap.StorageRules); err != nil {
			return err
		}
	}
	if err := saveCodexContexts(tx, snap.CodexContexts); err != nil {
		return err
	}
	for _, d := range snap.Devices {
		if !validMemberID(d.ID) || !hexKey.MatchString(d.KeyHash) {
			return errors.New("некорректная запись устройства в снимке переноса")
		}
		var lastSeen, revoked any
		if d.LastSeen != "" {
			lastSeen = d.LastSeen
		}
		if d.RevokedAt != "" {
			revoked = d.RevokedAt
		}
		if _, err := tx.Exec(`INSERT INTO devices(id,name,key_hash,created_at,last_seen,revoked_at) VALUES(?,?,?,?,?,?)`,
			d.ID, d.Name, d.KeyHash, d.CreatedAt, lastSeen, revoked); err != nil {
			return err
		}
	}
	for _, m := range snap.Mailbox {
		if _, err := tx.Exec(`INSERT INTO messages(seq,recipient,sender,op_id,body,created_at) VALUES(?,?,?,?,?,?)`,
			m.Seq, m.Recipient, m.Sender, m.OpID, m.Body, m.CreatedAt); err != nil {
			return err
		}
	}
	for id, name := range snap.Renames {
		if _, err := tx.Exec(`INSERT INTO device_renames(device_id,name) VALUES(?,?)`, id, name); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	b.id = snap.BrokerID
	return nil
}

func (b *Broker) handleNetworkTransfer(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	device, ok := b.authorized(w, r)
	if !ok {
		return
	}
	var in transferRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// The usual ten-second write deadline includes time spent preparing
	// the snapshot or checking the new host. Extend only this paired call.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(transferWriteTimeout))
	b.transferMu.Lock()
	defer b.transferMu.Unlock()
	tr, err := b.ServerTransferStatus()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unavailable"})
		return
	}
	resp := transferResponse{BrokerID: b.id, DeviceID: device.ID, Transfer: tr}
	if tr == nil || tr.ID != in.TransferID {
		resp.Problem = "перенос сервера не найден или устарел"
		writeJSON(w, http.StatusOK, resp)
		return
	}
	now := b.now().UTC().Format(time.RFC3339)
	switch in.Action {
	case "snapshot":
		if device.ID != tr.Target {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if tr.State != transferStatePreparing {
			resp.Problem = "перенос сервера уже обработан"
			writeJSON(w, http.StatusOK, resp)
			return
		}
		if validAddress(in.Address) != nil || !hexKey.MatchString(in.Fingerprint) {
			resp.Problem = "новый сервер передал некорректный адрес или сертификат"
			writeJSON(w, http.StatusOK, resp)
			return
		}
		if b.transferHostKey == "" {
			key, kerr := randomHex(32)
			if kerr != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unavailable"})
				return
			}
			b.transferHostKey = key
		}
		logTransfer(tr.ID, "snapshot_received", started, nil)
		exportStart := time.Now()
		snap, serr := b.ExportTransferSnapshot(tr.Target, hash(b.transferHostKey), b.currentHostName())
		logTransfer(tr.ID, "export", exportStart, serr)
		if serr != nil {
			resp.Problem = serr.Error()
			writeJSON(w, http.StatusOK, resp)
			return
		}
		tr.State = transferStateCopying
		tr.Address = in.Address
		tr.Fingerprint = in.Fingerprint
		tr.UpdatedAt = now
		if err := b.saveTransfer(*tr); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unavailable"})
			return
		}
		resp.Transfer = tr
		resp.Snapshot = &snap
	case "installed":
		if device.ID != tr.Target || tr.State != transferStateCopying || tr.Address == "" || tr.Fingerprint == "" || b.transferHostKey == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// Verify the new broker is reachable with the minted key for the old host
		// before switching state to redirecting.
		verifyConn := Connection{
			Address:     tr.Address,
			BrokerID:    b.id,
			Fingerprint: tr.Fingerprint,
			DeviceID:    tr.FromHost,
			DeviceKey:   b.transferHostKey,
			DeviceName:  b.currentHostName(),
			ConnectedAt: now,
		}
		if perr := checkTransfer(r.Context(), tr.ID, "verify_successor", verifyConn); perr != nil {
			tr.State = transferStateUncertain
			tr.Error = "новый сервер подтвердил установку, но проверка связи не удалась: " + perr.Error()
			tr.UpdatedAt = now
			_ = b.saveTransfer(*tr)
			resp.Transfer = tr
			resp.Problem = tr.Error
			writeJSON(w, http.StatusOK, resp)
			return
		}
		tr.State = transferStateRedirecting
		tr.Error = ""
		tr.UpdatedAt = now
		if err := b.saveTransfer(*tr); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unavailable"})
			return
		}
		redir := ServerRedirect{
			BrokerID:    b.id,
			Address:     tr.Address,
			Fingerprint: tr.Fingerprint,
			TransferID:  tr.ID,
		}
		if b.transferComplete != nil {
			if cerr := b.transferComplete(redir, tr.FromHost, b.transferHostKey); cerr != nil {
				tr.State = transferStateUncertain
				tr.Error = "новый сервер готов, но локальное переключение не завершилось: " + cerr.Error()
				tr.UpdatedAt = now
				_ = b.saveTransfer(*tr)
				resp.Transfer = tr
				resp.Problem = tr.Error
				writeJSON(w, http.StatusOK, resp)
				return
			}
		}
		resp.Transfer = tr
	case "failed":
		if device.ID != tr.Target {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if tr.State == transferStatePreparing || tr.State == transferStateCopying {
			tr.State = transferStateFailed
			tr.Error = strings.TrimSpace(in.Error)
			if tr.Error == "" {
				tr.Error = "выбранный компьютер не смог запустить сервер"
			}
			tr.UpdatedAt = now
			_ = b.saveTransfer(*tr)
			b.transferHostKey = ""
		}
		resp.Transfer = tr
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	err = json.NewEncoder(w).Encode(resp)
	if err == nil {
		err = http.NewResponseController(w).Flush()
	}
	logTransfer(tr.ID, "reply_"+in.Action, started, err)
}

func callTransfer(ctx context.Context, c Connection, req transferRequest) (transferResponse, error) {
	var out transferResponse
	ctx, finish := traceTransfer(ctx, req.TransferID, req.Action)
	code, err := call(ctx, transferClient(c.Fingerprint), http.MethodPost, c.Address, networkTransferPath, c.DeviceKey, req, &out)
	if err != nil {
		return transferResponse{}, finish(err)
	}
	if code == http.StatusUnauthorized {
		return transferResponse{}, finish(ErrRevoked)
	}
	if code != http.StatusOK || out.BrokerID != c.BrokerID || out.DeviceID != c.DeviceID {
		return transferResponse{}, finish(fmt.Errorf("сервер не выполнил шаг переноса (код %d)", code))
	}
	if out.Problem != "" {
		err = errors.New(out.Problem)
		finish(err)
		return out, err
	}
	return out, finish(nil)
}

func (s *Service) enableForTransfer(want Settings) error {
	scope, port := want.Scope, want.Port
	if !validScope(scope) {
		scope = ScopeLAN
	}
	if port == 0 {
		port = DefaultPort
	}
	if !validPort(port) {
		return errors.New("порт должен быть от 1024 до 65535")
	}
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.settings
	s.stopLocked()
	s.settings = Settings{Enabled: true, Scope: scope, Port: port, PublicAddress: want.PublicAddress}
	if err := s.startLocked(); err != nil {
		s.settings = previous
		return err
	}
	return nil
}

func (s *Service) rollbackTransferBroker(previous Settings) {
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
	s.settings = previous
	_ = s.saveSettingsLocked()
}

// acceptServerTransfer runs on the elected successor when it sees a preparing
// transfer targeting its own DeviceID.
func (s *Service) acceptServerTransfer(ctx context.Context, c Connection, tr ServerTransfer) {
	s.mu.Lock()
	previous := s.settings
	s.mu.Unlock()
	fail := func(msg string, rollback bool) {
		if rollback {
			s.rollbackTransferBroker(previous)
		}
		reply, err := callTransfer(ctx, c, transferRequest{Action: "failed", TransferID: tr.ID, Error: msg})
		tr.State, tr.Error = transferStateFailed, msg
		if err != nil {
			tr.State = transferStateUncertain
			tr.Error += ". Не удалось сообщить об ошибке прежнему серверу: " + err.Error()
		} else if reply.Transfer != nil {
			tr = *reply.Transfer
		}
		s.mu.Lock()
		if s.member != nil && *s.member == c && s.transferAttempt == tr.ID {
			s.transferStatus = &tr
			s.transferRevision++
		}
		s.mu.Unlock()
	}
	// Start the local broker temporarily while still keeping the member
	// connection intact until the old host confirms installation.
	want := previous
	sourceHost, _, _ := net.SplitHostPort(c.Address)
	sourceIP := net.ParseIP(sourceHost)
	if want.Scope == "" || (want.Scope == ScopeLocal && sourceHost != "localhost" && !sourceIP.IsLoopback()) {
		want.Scope = ScopeLAN
	}
	started := time.Now()
	err := s.enableForTransfer(want)
	logTransfer(tr.ID, "start_successor", started, err)
	if err != nil {
		fail("не удалось запустить локальный сервер: "+err.Error(), false)
		return
	}
	s.mu.Lock()
	b := s.broker
	addr := s.defaultInviteAddressLocked()
	s.mu.Unlock()
	if b == nil || addr == "" {
		fail("у нового сервера нет доступного сетевого адреса", true)
		return
	}
	fp := b.Fingerprint()
	snapResp, err := callTransfer(ctx, c, transferRequest{
		Action:      "snapshot",
		TransferID:  tr.ID,
		Address:     addr,
		Fingerprint: fp,
	})
	if err != nil || snapResp.Snapshot == nil {
		if err != nil {
			fail("не удалось получить данные сети от прежнего сервера: "+err.Error(), true)
		} else {
			fail("пустой снимок переноса", true)
		}
		return
	}
	started = time.Now()
	err = b.ImportTransferSnapshot(*snapResp.Snapshot)
	logTransfer(tr.ID, "import", started, err)
	if err != nil {
		fail("не удалось импортировать состояние сервера: "+err.Error(), true)
		return
	}
	// Confirm installation to the old host; once confirmed, persist settings
	// and drop our old member connection because this computer is now host.
	confirmation, err := callTransfer(ctx, c, transferRequest{
		Action:      "installed",
		TransferID:  tr.ID,
		Address:     addr,
		Fingerprint: fp,
	})
	if err != nil {
		// Keep the imported state when the source's decision is unknown.
		s.mu.Lock()
		tr.State, tr.Error = transferStateUncertain, "не получено подтверждение от прежнего сервера: "+err.Error()
		if confirmation.Transfer != nil && confirmation.Transfer.State == transferStateUncertain {
			tr = *confirmation.Transfer
		}
		s.transferStatus = &tr
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	_ = s.saveSettingsLocked()
	s.setMemberLocked(nil)
	tr.State, tr.Error = transferStateCompleted, ""
	s.transferStatus = &tr
	s.reachable = false
	s.memberErr = ""
	_ = os.Remove(s.connectionPath())
	s.mu.Unlock()
	s.NotifyPresence()
}

// followServerRedirect verifies the successor broker and atomically updates
// this paired peer's saved connection to point at the new host.
func (s *Service) followServerRedirect(ctx context.Context, c Connection, redir ServerRedirect) {
	if redir.BrokerID != c.BrokerID || validAddress(redir.Address) != nil || !hexKey.MatchString(redir.Fingerprint) {
		return
	}
	if c.Address == redir.Address && c.Fingerprint == redir.Fingerprint {
		return
	}
	next := c
	next.Address = redir.Address
	next.Fingerprint = redir.Fingerprint
	if err := checkTransfer(ctx, redir.TransferID, "follow_redirect", next); err != nil {
		s.mu.Lock()
		if s.member != nil && *s.member == c && s.transferStatus != nil && s.transferStatus.ID == redir.TransferID {
			failed := *s.transferStatus
			failed.State = transferStateUncertain
			failed.Error = "этот компьютер не смог подключиться к новому серверу: " + err.Error()
			s.transferStatus = &failed
		}
		s.mu.Unlock()
		return
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.member == nil || *s.member != c {
		return
	}
	if err := writeFile(s.connectionPath(), raw); err != nil {
		return
	}
	result := s.transferStatus
	s.setMemberLocked(&next)
	if result != nil && result.ID == redir.TransferID {
		completed := *result
		completed.State, completed.Error = transferStateCompleted, ""
		s.transferStatus = &completed
	}
	s.reachable = true
	s.memberErr = ""
}
