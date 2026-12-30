// Authenticated My Network management operations from any paired computer
// or the hosting computer (T-450, T-451, T-452, T-449).
package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const networkManagePath = "/v1/network/manage"

// NetworkManageRequest is sent by a paired device to its pinned broker.
type NetworkManageRequest struct {
	Storage *StorageRequest `json:"storage,omitempty"`
	Action  string          `json:"action"`
	Device  string          `json:"device,omitempty"`
	Name    string          `json:"name,omitempty"`
	Address string          `json:"address,omitempty"`
}

// NetworkManageReply is the broker's response to a management request.
type NetworkManageReply struct {
	Storage  *StorageView    `json:"storage,omitempty"`
	BrokerID string          `json:"broker_id"`
	DeviceID string          `json:"device_id"`
	HostPeer string          `json:"host_peer,omitempty"`
	HostName string          `json:"host_name,omitempty"`
	Invite   *InviteCode     `json:"invite,omitempty"`
	Devices  []Device        `json:"devices,omitempty"`
	Transfer *ServerTransfer `json:"transfer,omitempty"`
	Problem  string          `json:"problem,omitempty"`
}

// HostPeerID returns the peer ID used by the hosting computer on this broker.
// Fresh brokers use HostPeer ("host"); a broker that took over via server
// transfer preserves its original device ID so tasks and identities stay intact.
func (b *Broker) HostPeerID() string {
	var id string
	if err := b.db.QueryRow(`SELECT value FROM meta WHERE key='host_peer_id'`).Scan(&id); err == nil && validMemberID(id) {
		return id
	}
	return HostPeer
}

// RenameDevice changes the display name of a network computer (host or paired
// device) without altering its peer ID, credentials, or task bindings (T-450).
func (b *Broker) RenameDevice(id, name string) error {
	name = strings.TrimSpace(name)
	if !validDeviceName(name) {
		return fmt.Errorf("имя компьютера: 1..%d символов в одну строку", MaxDeviceName)
	}
	hostPeer := b.HostPeerID()
	if id == "" {
		return errors.New("укажите компьютер")
	}
	taken, err := b.nameTaken(id, name)
	if err != nil {
		return err
	}
	if taken {
		return errors.New("компьютер с таким именем уже есть в сети")
	}
	if id == hostPeer {
		if b.hostRename == nil {
			return errors.New("переименование сервера сейчас недоступно")
		}
		return b.hostRename(name)
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE devices SET name=? WHERE id=? AND revoked_at IS NULL`, name, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("такого действующего компьютера нет")
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO device_renames(device_id,name) VALUES(?,?)`, id, name); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveDevice revokes a paired device from the network (T-452). The current
// server host cannot be removed directly; transfer the server first.
func (b *Broker) RemoveDevice(id string) error {
	if id == "" {
		return errors.New("укажите компьютер")
	}
	if id == b.HostPeerID() {
		return errors.New("нельзя удалить компьютер, на котором работает сервер сети; сначала перенесите сервер")
	}
	if _, err := b.db.Exec(`DELETE FROM device_renames WHERE device_id=?`, id); err != nil {
		return err
	}
	return b.Revoke(id)
}

func (b *Broker) currentHostName() string {
	var report string
	if err := b.db.QueryRow(`SELECT report FROM presence WHERE peer=?`, b.HostPeerID()).Scan(&report); err == nil && report != "" {
		var p Presence
		if json.Unmarshal([]byte(report), &p) == nil && p.Name != "" {
			return p.Name
		}
	}
	return hostName
}

func (b *Broker) handleNetworkManage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	device, ok := b.authorized(w, r)
	if !ok {
		return
	}
	var in NetworkManageRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	reply := NetworkManageReply{
		BrokerID: b.id,
		DeviceID: device.ID,
		HostPeer: b.HostPeerID(),
		HostName: b.currentHostName(),
	}
	switch in.Action {
	case "storage-list", "storage-status", "storage-refresh", "storage-rules", "storage-clean", "storage-sync":
		v, err := b.storage(device.ID, in)
		if err != nil {
			reply.Problem = err.Error()
		} else {
			reply.Storage = &v
		}
	case "device-list":
		devices, err := b.Devices()
		if err != nil {
			reply.Problem = err.Error()
		} else {
			reply.Devices = devices
		}
		if tr, err := b.ServerTransferStatus(); err == nil {
			reply.Transfer = tr
		}
	case "invite":
		addr := strings.TrimSpace(in.Address)
		if addr == "" && b.manageInviteAddr != nil {
			addr = b.manageInviteAddr()
		}
		if addr == "" {
			reply.Problem = "у сервера сети нет доступного адреса для приглашения"
			writeJSON(w, http.StatusOK, reply)
			return
		}
		inv, err := b.Invite(addr)
		if err != nil {
			reply.Problem = err.Error()
			writeJSON(w, http.StatusOK, reply)
			return
		}
		reply.Invite = &inv
	case "device-rename":
		if err := b.RenameDevice(in.Device, in.Name); err != nil {
			reply.Problem = err.Error()
		}
		reply.HostName = b.currentHostName()
		if devices, err := b.Devices(); err == nil {
			reply.Devices = devices
		}
	case "device-remove":
		if err := b.RemoveDevice(in.Device); err != nil {
			reply.Problem = err.Error()
		}
		if devices, err := b.Devices(); err == nil {
			reply.Devices = devices
		}
	case "server-transfer":
		tr, err := b.StartServerTransfer(in.Device)
		if err != nil {
			reply.Problem = err.Error()
		} else {
			reply.Transfer = &tr
		}
	case "server-transfer-cancel":
		if err := b.CancelServerTransfer(); err != nil {
			reply.Problem = err.Error()
		}
		if tr, err := b.ServerTransferStatus(); err == nil {
			reply.Transfer = tr
		}
	case "server-transfer-status":
		tr, err := b.ServerTransferStatus()
		if err != nil {
			reply.Problem = err.Error()
		} else {
			reply.Transfer = tr
		}
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

// ManageNetwork executes an authenticated network management request on the
// pinned broker.
func ManageNetwork(ctx context.Context, c Connection, req NetworkManageRequest) (NetworkManageReply, error) {
	if !c.Valid() {
		return NetworkManageReply{}, ErrRevoked
	}
	var out NetworkManageReply
	code, err := call(ctx, pinnedClient(c.Fingerprint), http.MethodPost, c.Address, networkManagePath, c.DeviceKey, req, &out)
	if err != nil {
		return NetworkManageReply{}, err
	}
	switch {
	case code == http.StatusUnauthorized:
		return NetworkManageReply{}, ErrRevoked
	case (req.Action == "storage-refresh" || req.Action == "storage-status") && (code == http.StatusBadRequest || code == http.StatusNotFound):
		return NetworkManageReply{}, ErrNoStorageRefresh
	case code == http.StatusNotFound:
		return NetworkManageReply{}, errors.New("сервер сети нужно обновить для удалённого управления")
	case code != http.StatusOK || out.BrokerID != c.BrokerID || out.DeviceID != c.DeviceID:
		return NetworkManageReply{}, fmt.Errorf("сервер не выполнил команду управления сетью (код %d)", code)
	}
	if out.Problem != "" {
		return out, errors.New(out.Problem)
	}
	return out, nil
}

// SetHostRenameHandler wires the callback invoked when the hosting computer
// itself is renamed remotely (T-450).
func (s *Service) SetHostRenameHandler(fn func(string) error) {
	s.mu.Lock()
	s.hostRename = fn
	if s.broker != nil {
		s.broker.hostRename = fn
	}
	s.mu.Unlock()
}

// SetAssignedNameHandler wires the callback invoked when a paired computer
// receives a broker-assigned name after being renamed remotely (T-450).
func (s *Service) SetAssignedNameHandler(fn func(string) error) {
	s.mu.Lock()
	s.assignedName = fn
	s.mu.Unlock()
}

// ManageNetwork runs a network management action either directly on the local
// hosted broker or over TLS against the pinned broker if this computer is a
// paired member.
func (s *Service) ManageNetwork(ctx context.Context, req NetworkManageRequest) (NetworkManageReply, error) {
	s.mu.Lock()
	b := s.broker
	var member *Connection
	if s.member != nil {
		copied := *s.member
		member = &copied
	}
	defaultAddr := s.defaultInviteAddressLocked()
	s.mu.Unlock()
	if b != nil {
		reply := NetworkManageReply{
			BrokerID: b.ID(),
			DeviceID: b.HostPeerID(),
			HostPeer: b.HostPeerID(),
			HostName: b.currentHostName(),
		}
		switch req.Action {
		case "storage-list", "storage-status", "storage-refresh", "storage-rules", "storage-clean", "storage-sync":
			v, err := b.storage(reply.DeviceID, req)
			reply.Storage = &v
			return reply, err
		case "device-list":
			devices, err := b.Devices()
			if err != nil {
				return reply, err
			}
			reply.Devices = devices
			if tr, err := b.ServerTransferStatus(); err == nil {
				reply.Transfer = tr
			}
			return reply, nil
		case "invite":
			addr := strings.TrimSpace(req.Address)
			if addr == "" {
				addr = defaultAddr
			}
			inv, err := s.Invite(addr)
			if err != nil {
				return reply, err
			}
			reply.Invite = &inv
			return reply, nil
		case "device-rename":
			if err := b.RenameDevice(req.Device, req.Name); err != nil {
				return reply, err
			}
			reply.HostName = b.currentHostName()
			if devices, err := b.Devices(); err == nil {
				reply.Devices = devices
			}
			s.NotifyPresence()
			return reply, nil
		case "device-remove":
			if err := b.RemoveDevice(req.Device); err != nil {
				return reply, err
			}
			if devices, err := b.Devices(); err == nil {
				reply.Devices = devices
			}
			s.NotifyPresence()
			return reply, nil
		case "server-transfer":
			tr, err := b.StartServerTransfer(req.Device)
			if err != nil {
				return reply, err
			}
			reply.Transfer = &tr
			s.NotifyPresence()
			return reply, nil
		case "server-transfer-cancel":
			if err := b.CancelServerTransfer(); err != nil {
				return reply, err
			}
			if tr, err := b.ServerTransferStatus(); err == nil {
				reply.Transfer = tr
			}
			return reply, nil
		case "server-transfer-status":
			tr, err := b.ServerTransferStatus()
			if err != nil {
				return reply, err
			}
			reply.Transfer = tr
			return reply, nil
		default:
			return reply, errors.New("неизвестная команда управления сетью")
		}
	}
	if member == nil {
		return NetworkManageReply{}, errors.New("компьютер не подключён к сети")
	}
	reply, err := ManageNetwork(ctx, *member, req)
	if err == nil && (req.Action == "server-transfer" || req.Action == "server-transfer-cancel") {
		s.mu.Lock()
		if s.member != nil && *s.member == *member {
			s.transferStatus = reply.Transfer
			s.transferRevision++
		}
		s.mu.Unlock()
	}
	if err == nil && (req.Action == "device-rename" || req.Action == "device-remove" || req.Action == "server-transfer") {
		s.NotifyPresence()
	}
	return reply, err
}

func (s *Service) defaultInviteAddressLocked() string {
	addrs := s.addressesLocked()
	if len(addrs) == 0 {
		return ""
	}
	if s.settings.PublicAddress != "" {
		return s.settings.PublicAddress
	}
	for _, a := range addrs {
		if !strings.HasPrefix(a, "127.") && !strings.HasPrefix(a, "[::1]") {
			return a
		}
	}
	return addrs[0]
}

// Unused import guard for sql.
var _ = sql.ErrNoRows
