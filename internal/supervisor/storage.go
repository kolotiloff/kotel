package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/storageusage"
	"github.com/kolotiloff/agent-messenger/internal/updatefeed"
)

type storageState struct {
	mu      sync.Mutex
	network broker.Network
	policy  storageusage.Policy
	report  storageusage.Report
}

func (s *Supervisor) measureStorage(ctx context.Context, p storageusage.Policy) (r storageusage.Report, pictures string, err error) {
	r.Free, err = platform.FreeDiskBytes(s.root)
	if err != nil {
		return
	}
	err = filepath.WalkDir(s.root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			if errors.Is(e, fs.ErrNotExist) {
				return nil
			}
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !d.Type().IsRegular() {
			return nil
		}
		f, e := d.Info()
		if errors.Is(e, fs.ErrNotExist) {
			return nil
		}
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(s.root, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		r.Total += f.Size()
		if strings.HasPrefix(rel, "updates/") {
			r.Packages += f.Size()
		}
		if strings.HasSuffix(rel, ".sqlite") || strings.HasSuffix(rel, ".sqlite-wal") || strings.HasSuffix(rel, ".sqlite-shm") {
			r.Databases += f.Size()
			if filepath.Base(path) == "broker.sqlite" || strings.HasPrefix(filepath.Base(path), "broker.sqlite-") {
				r.GatewayBytes += f.Size()
			}
		}
		return nil
	})
	if err != nil {
		return
	}
	r.Cache, err = updatefeed.SupersededPackages(s.root, false)
	if err != nil {
		return
	}
	r.Images, r.OldImages, r.Count, pictures, err = s.store.StoragePictures(ctx, p.Keep, "")
	if err != nil {
		return
	}
	var chatRevision string
	r.ChatBytes, r.OldChatBytes, chatRevision, err = s.server.StorageChat(ctx, p.Keep, "")
	if err != nil {
		return
	}
	r.Measured = time.Now().UTC()
	r.Preview = storageusage.Revision(fmt.Sprintf("%v/%s/%s/%d", p, pictures, chatRevision, r.Cache))
	return
}
func (s *Supervisor) syncStorage(ctx context.Context, force bool) (broker.StorageView, error) {
	s.storage.mu.Lock()
	defer s.storage.mu.Unlock()
	state := &s.storage
	network, _ := s.server.Network()
	syncRequest := broker.NetworkManageRequest{Action: "storage-sync", Storage: &broker.StorageRequest{Network: network.BrokerID}}
	v, err := s.server.Storage(ctx, syncRequest)
	if err != nil {
		return v, err
	}
	p := v.Rules.For(v.Self)
	var pending *broker.StorageCommand
	for _, d := range v.Devices {
		if d.ID == v.Self {
			pending = d.Pending
			break
		}
	}
	if pending == nil && !force && state.network == network && state.policy == p && time.Since(state.report.Measured) < 15*time.Minute {
		return v, nil
	}
	r, pictures, err := s.measureStorage(ctx, p)
	if err != nil {
		return v, err
	}
	if n, _ := s.server.Network(); n != network {
		return v, broker.ErrNetworkChanged
	}
	if pending != nil {
		syncRequest.Storage.Completed = pending
		switch {
		case pending.Preview != r.Preview || time.Since(time.Unix(0, pending.Issued)) > 30*time.Minute:
			err = errors.New("Данные изменились. Обновите предпросмотр очистки.")
		case pending.Kind == "cache":
			_, err = updatefeed.SupersededPackages(s.root, true)
		case pending.Kind == "chat-pictures":
			var chatRevision string
			_, _, chatRevision, err = s.server.StorageChat(ctx, p.Keep, "")
			if err == nil && storageusage.Revision(fmt.Sprintf("%v/%s/%s/%d", p, pictures, chatRevision, r.Cache)) == pending.Preview && chatRevision != "" {
				_, _, _, err = s.server.StorageChat(ctx, p.Keep, chatRevision)
			} else if err == nil {
				err = errors.New("Вложения чата изменились")
			}
		case pending.Kind == "pictures":
			_, _, _, _, err = s.store.StoragePictures(ctx, p.Keep, pictures)
			if err == nil {
				err = s.store.CompactStorage(ctx, s.root, int64(p.ReserveMiB)<<20)
			}
		default:
			err = errors.New("Неизвестная операция очистки")
		}
		if err != nil {
			syncRequest.Storage.Result = err.Error()
		} else {
			syncRequest.Storage.Result = "Очистка завершена"
		}
	} else if p.Auto && r.Pressure(p) && (r.Cache > 0 || p.TrimPictures && r.OldImages > 0) {
		_, err = updatefeed.SupersededPackages(s.root, true)
		if err != nil {
			return v, err
		}
		if p.TrimPictures && r.OldImages > 0 {
			after, _, e := s.measureStorage(ctx, p)
			if e != nil {
				return v, e
			}
			if after.Pressure(p) {
				_, _, _, _, e = s.store.StoragePictures(ctx, p.Keep, pictures)
				if e != nil {
					return v, e
				}
				if e = s.store.CompactStorage(ctx, s.root, int64(p.ReserveMiB)<<20); e != nil {
					syncRequest.Storage.Result = e.Error()
				}
			}
		}
	} else {
		goto publish
	}
	r, _, err = s.measureStorage(ctx, p)
	if err != nil {
		return v, err
	}
publish:
	syncRequest.Storage.Report = &r
	v, err = s.server.Storage(ctx, syncRequest)
	if err == nil {
		state.network = network
		state.policy = p
		state.report = r
	}
	return v, err
}
func (s *Supervisor) storageLoop(ctx context.Context) {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		call, cancel := context.WithTimeout(ctx, 2*time.Minute)
		_, _ = s.syncStorage(call, false)
		cancel()
		timer.Reset(time.Minute)
	}
}
func (s *Supervisor) storageAction(ctx context.Context, action string, payload json.RawMessage) (any, error) {
	var in struct {
		Storage *broker.StorageRequest `json:"storage"`
		Device  string                 `json:"device"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	if action == "storage-list" {
		return s.syncStorage(ctx, false)
	}
	if in.Storage == nil || (action != "storage-rules" && action != "storage-clean") {
		return nil, errors.New("Некорректная операция")
	}
	v, err := s.server.Storage(ctx, broker.NetworkManageRequest{Action: action, Device: in.Device, Storage: in.Storage})
	if err == nil && (in.Device == v.Self || action == "storage-rules") {
		return s.syncStorage(ctx, true)
	}
	return v, err
}
