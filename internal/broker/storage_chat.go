package broker

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/storageusage"
)

// Gateway attachments are shared originals. Only an explicit preview-and-confirm
// operation may remove them. Retain the newest posts and unread attachments.
// Rooms with a private session or unknown membership are left intact.
func (s *Service) StorageChat(ctx context.Context, keep int, expected string) (used, eligible int64, revision string, err error) {
	s.mu.Lock()
	b := s.broker
	hosting := b != nil && !s.contextOnMemberLocked()
	s.mu.Unlock()
	if !hosting {
		if expected != "" {
			err = ErrNetworkChanged
		}
		return
	}
	if expected == "" {
		b.transferMu.RLock()
		defer b.transferMu.RUnlock()
	} else {
		b.transferMu.Lock()
		defer b.transferMu.Unlock()
		transfer, e := b.ServerTransferStatus()
		if e != nil {
			err = e
			return
		}
		if transfer != nil && (transfer.State == transferStatePreparing || transfer.State == transferStateCopying || transfer.State == transferStateRedirecting || transfer.State == transferStateUncertain) {
			err = ErrNetworkChanged
			return
		}
	}
	tx, e := b.db.BeginTx(ctx, nil)
	if e != nil {
		err = e
		return
	}
	defer tx.Rollback()
	var moving bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM meta WHERE key='team_move')").Scan(&moving); err != nil {
		return
	}
	if moving && expected != "" {
		err = ErrNetworkChanged
		return
	}
	if err = tx.QueryRow("SELECT coalesce(sum(length(data)),0) FROM chat_images WHERE n>0").Scan(&used); err != nil || moving || (used == 0 && expected == "") {
		return
	}
	book, e := loadChat(tx)
	if e != nil {
		err = e
		return
	}
	groups := map[string]chatGroup{}
	for _, g := range book.Groups {
		groups[g.ID] = g
		if g.ID == "all" {
			continue
		}
		board := boardGroup(g)
		groups[board.ID] = board
		workers := workerGroup(g, time.Now().Unix())
		for _, seat := range g.Seats {
			for id, w := range seat.Workers {
				if seat.Since >= 0 {
					workers.Seats[id] = chatSeat{Since: seat.Since, Read: max(seat.Since, w.Read)}
				}
			}
		}
		groups[workers.ID] = workers
	}
	var ids []int64
	for room, g := range groups {
		if len(g.Seats) == 0 {
			continue
		}
		rows, e := tx.QueryContext(ctx, `SELECT p.seq,p.author,length(i.data) FROM chat_posts p JOIN chat_images i USING(seq) WHERE i.n>0 AND p.room=? AND p.seq < (SELECT seq FROM chat_posts WHERE room=? ORDER BY seq DESC LIMIT 1 OFFSET ?) ORDER BY p.seq`, room, room, keep-1)
		if e != nil {
			err = e
			return
		}
		for rows.Next() {
			var seq, size int64
			var author string
			if e = rows.Scan(&seq, &author, &size); e != nil {
				break
			}
			read := true
			for id, seat := range g.Seats {
				if id != author && seat.Since >= 0 && seat.Since < seq && seat.Read < seq {
					read = false
					break
				}
			}
			if read {
				ids = append(ids, seq)
				eligible += size
			}
		}
		if err = errors.Join(e, rows.Err(), rows.Close()); err != nil {
			return
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	revision = storageusage.Revision(fmt.Sprint(b.ID(), ids, eligible))
	if expected == "" {
		return
	}
	if expected != revision {
		err = errors.New("Вложения чата изменились. Обновите предпросмотр.")
		return
	}
	rules, e := loadStorageRules(tx)
	if e != nil {
		err = e
		return
	}
	var host string
	if err = tx.QueryRow("SELECT coalesce((SELECT value FROM meta WHERE key='host_peer_id'),?)", HostPeer).Scan(&host); err != nil {
		return
	}
	for _, seq := range ids {
		var raw []byte
		if err = tx.QueryRow("SELECT data FROM chat_images WHERE seq=? AND n>0", seq).Scan(&raw); err != nil {
			return
		}
		if _, err = tx.Exec("UPDATE chat_images SET n=0,data=? WHERE seq=?", []byte(hash(string(raw))), seq); err != nil {
			return
		}
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO meta(key,value) VALUES('chat_media_revision',?)", revision); err == nil {
		err = tx.Commit()
	}
	if err == nil && eligible >= 1<<20 {
		err = b.compactGatewayStorage(ctx, int64(rules.For(host).ReserveMiB)<<20)
	}
	return
}

func (b *Broker) compactGatewayStorage(ctx context.Context, reserve int64) error {
	var bytes int64
	var pending bool
	if err := b.db.QueryRowContext(ctx, "SELECT page_size*page_count,EXISTS(SELECT 1 FROM messages) FROM pragma_page_size,pragma_page_count").Scan(&bytes, &pending); err != nil {
		return err
	}
	free, err := platform.FreeDiskBytes(b.dir)
	if err != nil {
		return err
	}
	if pending || free < 2*bytes+reserve {
		return errors.New("Вложения удалены. Место внутри базы доступно новым сообщениям. Для сжатия файла нужны свободный диск и пустая очередь шлюза.")
	}
	_, err = b.db.ExecContext(ctx, "VACUUM")
	return err
}

func storedChatImageDigest(data []byte) bool {
	return len(data) == 64 && hexKey.MatchString(string(data))
}
