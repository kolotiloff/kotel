package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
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
type StorageDevice struct {
	ID      string               `json:"id"`
	Name    string               `json:"name"`
	Report  *storageusage.Report `json:"report,omitempty"`
	Pending *StorageCommand      `json:"pending,omitempty"`
	Result  string               `json:"result,omitempty"`
}
type StorageRequest struct {
	Network   string               `json:"network"`
	Revision  string               `json:"revision,omitempty"`
	Policy    *storageusage.Policy `json:"policy,omitempty"`
	Kind      string               `json:"kind,omitempty"`
	Preview   string               `json:"preview,omitempty"`
	Report    *storageusage.Report `json:"report,omitempty"`
	Completed *StorageCommand      `json:"completed,omitempty"`
	Result    string               `json:"result,omitempty"`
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
	if !b.transferMu.TryLock() {
		return StorageView{}, ErrNetworkChanged
	}
	defer b.transferMu.Unlock()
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
	return storageTransaction(b.db, b.ID(), self, host, members, req)
}
func storageTransaction(db *sql.DB, network, self, host string, members []Device, req NetworkManageRequest) (StorageView, error) {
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
	case "storage-list":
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
				if q.Report == nil && q.Completed == nil {
					break
				}
				if q.Report != nil {
					d.Report = q.Report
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
	return v, tx.Commit()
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
	return storageTransaction(db, "", HostPeer, HostPeer, []Device{{ID: HostPeer, Name: "Этот компьютер"}}, req)
}
