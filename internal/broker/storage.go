package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/storageusage"
)

type StorageRules struct {
	Default   storageusage.Policy            `json:"default"`
	Overrides map[string]storageusage.Policy `json:"overrides"`
}

func (r StorageRules) For(device string) storageusage.Policy {
	if p, ok := r.Overrides[device]; ok {
		return p
	}
	return r.Default
}

type StorageCommand struct {
	Kind    string `json:"kind"`
	Preview string `json:"preview"`
	Issued  int64  `json:"issued"`
}

// StorageRefresh identifies the particular measurement requested by a manual refresh.
type StorageRefresh struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
	Issued int64  `json:"issued"`
}

const (
	StorageRefreshWake = "storage_refresh"
	storageRefreshTTL  = 2 * time.Minute
)

var ErrNoStorageRefresh = errors.New("Для обновления замеров хранилища обновите Котёл на шлюзе.")

func (r *StorageRefresh) awaiting(now time.Time) bool {
	return r != nil && r.Status == "pending" && now.Before(time.Unix(r.Issued, 0).Add(storageRefreshTTL))
}

type StorageDevice struct {
	wake    bool
	Refresh *StorageRefresh      `json:"refresh,omitempty"`
	ID      string               `json:"id"`
	Name    string               `json:"name"`
	Report  *storageusage.Report `json:"report,omitempty"`
	Pending *StorageCommand      `json:"pending,omitempty"`
	Result  string               `json:"result,omitempty"`
}
type StorageRequest struct {
	RefreshID    string               `json:"refresh_id,omitempty"`
	RefreshError string               `json:"refresh_error,omitempty"`
	Network      string               `json:"network"`
	Revision     string               `json:"revision,omitempty"`
	Policy       *storageusage.Policy `json:"policy,omitempty"`
	Kind         string               `json:"kind,omitempty"`
	Preview      string               `json:"preview,omitempty"`
	Report       *storageusage.Report `json:"report,omitempty"`
	Completed    *StorageCommand      `json:"completed,omitempty"`
	Result       string               `json:"result,omitempty"`
}
type StorageView struct {
	Network  string          `json:"network"`
	Self     string          `json:"self"`
	Host     string          `json:"host"`
	Rules    StorageRules    `json:"rules"`
	Revision string          `json:"revision"`
	Devices  []StorageDevice `json:"devices"`
}

const storageRulesKey = "storage_rules_v1"

func loadStorageRules(tx *sql.Tx) (StorageRules, error) {
	r := StorageRules{Default: storageusage.Default(), Overrides: map[string]storageusage.Policy{}}
	var raw string
	err := tx.QueryRow("SELECT value FROM meta WHERE key=?", storageRulesKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &r)
	}
	if err == nil && (!r.Default.Valid() || r.Overrides == nil) {
		err = errors.New("Некорректные правила хранения")
	}
	return r, err
}
func storageRevision(network string, r StorageRules) string {
	b, _ := json.Marshal(r)
	return storageusage.Revision(network + string(b))
}

func (b *Broker) storage(self string, req NetworkManageRequest) (StorageView, error) {
	q := req.Storage
	if q == nil || q.Network != b.ID() {
		return StorageView{}, ErrNetworkChanged
	}
	// Transfers exclude storage changes; independent storage requests
	// share this guard and serialize their updates inside SQLite.
	if !b.transferMu.TryRLock() {
		return StorageView{}, ErrNetworkChanged
	}
	defer b.transferMu.RUnlock()
	tr, err := b.ServerTransferStatus()
	if err != nil {
		return StorageView{}, err
	}
	if tr != nil && (tr.State == transferStateCopying || tr.State == transferStateRedirecting || tr.State == transferStateUncertain) {
		return StorageView{}, ErrNetworkChanged
	}
	host := b.HostPeerID()
	devices, err := b.Devices()
	if err != nil {
		return StorageView{}, err
	}
	members := []Device{{ID: host, Name: b.currentHostName()}}
	for _, d := range devices {
		if d.ID != host && d.RevokedAt == "" {
			members = append(members, d)
		}
	}
	v, err := storageTransaction(b.db, b.ID(), self, host, members, req, b.now())
	if err == nil {
		for _, d := range v.Devices {
			if d.wake {
				// A full mailbox delays the hint, but storage-sync still carries the durable request.
				_ = b.Send(self, d.ID, "storage-refresh:"+d.Refresh.ID+":"+d.ID, []byte(`{"kind":"`+StorageRefreshWake+`"}`))
			}
		}
	}
	return v, err
}
func storageTransaction(db *sql.DB, network, self, host string, members []Device, req NetworkManageRequest, now time.Time) (StorageView, error) {
	q := req.Storage
	v := StorageView{Network: network, Self: self, Host: host}
	if q == nil || q.Network != network {
		return v, ErrNetworkChanged
	}
	tx, err := db.Begin()
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	if network != "" && self != host {
		var valid int
		if err := tx.QueryRow("SELECT count(*) FROM devices WHERE id=? AND revoked_at IS NULL", self).Scan(&valid); err != nil || valid != 1 {
			return v, ErrRevoked
		}
	}
	v.Rules, err = loadStorageRules(tx)
	if err != nil {
		return v, err
	}
	v.Revision = storageRevision(network, v.Rules)
	target := req.Device
	found := false
	for _, d := range members {
		if d.ID == target {
			found = true
		}
		var entry StorageDevice
		var raw string
		err = tx.QueryRow("SELECT value FROM meta WHERE key=?", "storage_device:"+d.ID).Scan(&raw)
		if err == nil {
			err = json.Unmarshal([]byte(raw), &entry)
		} else if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		if err != nil {
			return v, err
		}
		entry.ID = d.ID
		entry.Name = d.Name
		v.Devices = append(v.Devices, entry)
	}
	if target != "" && !found {
		return v, errors.New("Компьютер больше не входит в эту сеть")
	}
	changed := errors.New("Данные изменились. Обновите хранилище.")
	switch req.Action {
	case "storage-list", "storage-status":
	case "storage-refresh":
		// If two windows ask at once, they observe the same measurements.
		// An offline member can still answer that round when it reconnects.
		var round string
		var issued int64
		for i, d := range v.Devices {
			if d.Refresh.awaiting(now) && !storageOffline(members[i], self, host, now) {
				round, issued = d.Refresh.ID, d.Refresh.Issued
				break
			}
		}
		if round == "" {
			round, err = randomHex(16)
			if err != nil {
				return v, err
			}
			issued = now.Unix()
		}
		for i := range v.Devices {
			d := &v.Devices[i]
			if d.Refresh != nil && d.Refresh.ID == round {
				continue
			}
			d.Refresh = &StorageRefresh{ID: round, Issued: issued, Status: "pending"}
			if err = saveTeamValue(tx, "storage_device:"+d.ID, d); err != nil {
				return v, err
			}
			d.wake = d.ID != self
		}
	case "storage-rules":
		if q.Revision != v.Revision {
			return v, changed
		}
		if q.Policy != nil && !q.Policy.Valid() {
			return v, errors.New("Проверьте лимиты хранения")
		}
		if target == "" {
			if q.Policy == nil {
				return v, changed
			}
			v.Rules.Default = *q.Policy
		} else if q.Policy == nil {
			delete(v.Rules.Overrides, target)
		} else {
			v.Rules.Overrides[target] = *q.Policy
		}
		if err = saveTeamValue(tx, storageRulesKey, v.Rules); err != nil {
			return v, err
		}
		v.Revision = storageRevision(network, v.Rules)
	case "storage-clean", "storage-sync":
		if req.Action == "storage-sync" {
			target = self
		}
		if target == "" {
			return v, changed
		}
		for i := range v.Devices {
			d := &v.Devices[i]
			if d.ID != target {
				continue
			}
			if req.Action == "storage-sync" {
				updated := d.applyMeasurement(q, now)
				if !updated && q.Completed == nil {
					break
				}
				if q.Completed != nil && d.Pending != nil && *d.Pending == *q.Completed {
					d.Pending = nil
					d.Result = q.Result
				}
			} else {
				if q.Revision != v.Revision || d.Report == nil || q.Preview != d.Report.Preview || len(q.Preview) != 64 || time.Since(d.Report.Measured) > 30*time.Minute {
					return v, changed
				}
				if q.Kind != "cache" && q.Kind != "pictures" && (q.Kind != "chat-pictures" || target != host) {
					return v, changed
				}
				if d.Pending != nil {
					return v, errors.New("Очистка уже ожидает выполнения")
				}
				d.Pending = &StorageCommand{Kind: q.Kind, Preview: q.Preview, Issued: time.Now().UnixNano()}
				d.Result = ""
			}
			if err = saveTeamValue(tx, "storage_device:"+target, d); err != nil {
				return v, err
			}
			break
		}
	default:
		return v, errors.New("Неизвестная операция хранилища")
	}
	// Reachability and deadlines are a projection. Reading status never
	// updates the sample or acknowledges the round on behalf of a device.
	for i, d := range v.Devices {
		if d.Refresh == nil || d.Refresh.Status != "pending" {
			continue
		}
		if storageOffline(members[i], self, host, now) {
			d.Refresh.Status = "offline"
		} else if !d.Refresh.awaiting(now) {
			d.Refresh.Status = "timeout"
		}
	}
	return v, tx.Commit()
}

func storageOffline(d Device, self, host string, now time.Time) bool {
	if d.ID == self || d.ID == host {
		return false
	}
	at, err := time.Parse(time.RFC3339, d.LastSeen)
	return err == nil && now.Sub(at) > 3*PresenceInterval
}

func (d *StorageDevice) applyMeasurement(q *StorageRequest, now time.Time) bool {
	if q.RefreshID != "" {
		if !d.Refresh.awaiting(now) || q.RefreshID != d.Refresh.ID {
			return false
		}
		if q.RefreshError != "" {
			detail := []rune(strings.TrimSpace(q.RefreshError))
			if len(detail) > 256 {
				detail = detail[:256]
			}
			d.Refresh.Status, d.Refresh.Detail = "error", string(detail)
			return true
		}
		if q.Report == nil || q.Report.Measured.IsZero() {
			return false
		}
		d.Report = q.Report
		d.Refresh.Status = "fresh"
		return true
	}
	// Current clients advertise support on their read. An older client can
	// upload its usual sample, but it never acknowledges a manual request.
	if d.Refresh.awaiting(now) && q.Kind == "" && q.Report == nil && q.Completed == nil {
		d.Refresh.Status = "unsupported"
		return true
	}
	if q.Report != nil && !q.Report.Measured.IsZero() && (d.Report == nil || q.Report.Measured.After(d.Report.Measured)) {
		d.Report = q.Report
		return true
	}
	return false
}

// A standalone computer uses the same transaction protocol and a separate
// identity from any paired network.
func (s *Service) Storage(ctx context.Context, req NetworkManageRequest) (StorageView, error) {
	if _, ok := s.Network(); ok {
		res, err := s.ManageNetwork(ctx, req)
		if err != nil {
			return StorageView{}, err
		}
		if res.Storage == nil {
			return StorageView{}, fmt.Errorf("Для управления хранилищем обновите шлюз")
		}
		return *res.Storage, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.member != nil || s.broker != nil {
		return StorageView{}, ErrNetworkChanged
	}
	db, err := openBrokerDB(filepath.Join(s.root, "broker"))
	if err != nil {
		return StorageView{}, err
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL)"); err != nil {
		return StorageView{}, err
	}
	return storageTransaction(db, "", HostPeer, HostPeer, []Device{{ID: HostPeer, Name: "Этот компьютер"}}, req, time.Now())
}
