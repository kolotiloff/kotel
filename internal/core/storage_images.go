package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/storageusage"
	"sort"
	"strings"
)

type storedPicture struct {
	id   string
	task string
	size int64
}
type pictureBatch struct {
	db       *sql.DB
	pictures []storedPicture
}

// A preview contains only pictures of completed tasks outside the protected
// recent history. Retain the newest tasks across the computer's project stores.
func (s *Store) StoragePictures(ctx context.Context, keep int, expected string) (used, old, count int64, revision string, err error) {
	if keep < 1 || keep > 10000 {
		err = ErrRejected
		return
	}
	stores := []*sql.DB{s.db}
	if s.split != nil {
		stores = nil
		err = s.eachProjectStore(func(p *Store) error { stores = append(stores, p.db); return nil })
		if err != nil {
			return
		}
	}
	type recentTask struct{ id, at string }
	var recent []recentTask
	for _, db := range stores {
		rows, e := db.QueryContext(ctx, "SELECT id,finished_at FROM tasks WHERE state IN ('done','cancelled','failed') AND finished_at IS NOT NULL ORDER BY finished_at DESC,id DESC LIMIT ?", keep)
		if e != nil {
			err = e
			return
		}
		for rows.Next() {
			var t recentTask
			if e = rows.Scan(&t.id, &t.at); e != nil {
				break
			}
			recent = append(recent, t)
		}
		err = errors.Join(e, rows.Err(), rows.Close())
		if err != nil {
			return
		}
	}
	sort.Slice(recent, func(i, j int) bool {
		if recent[i].at == recent[j].at {
			return recent[i].id > recent[j].id
		}
		return recent[i].at > recent[j].at
	})
	protected := map[string]bool{}
	for _, t := range recent[:min(keep, len(recent))] {
		protected[t.id] = true
	}
	var batches []pictureBatch
	var identity []string
	for _, db := range stores {
		var size int64
		if err = db.QueryRowContext(ctx, "SELECT coalesce(sum(length(data)),0) FROM task_images").Scan(&size); err != nil {
			return
		}
		used += size
		rows, e := db.QueryContext(ctx, `SELECT i.id,i.task_id,length(i.data) FROM task_images i JOIN tasks t ON t.id=i.task_id WHERE t.state='done' AND t.finished_at IS NOT NULL AND NOT EXISTS(SELECT 1 FROM net_outbox o WHERE o.task_id=t.id)`)
		if e != nil {
			err = e
			return
		}
		batch := pictureBatch{db: db}
		for rows.Next() {
			var p storedPicture
			if e = rows.Scan(&p.id, &p.task, &p.size); e != nil {
				break
			}
			if protected[p.task] {
				continue
			}
			batch.pictures = append(batch.pictures, p)
			identity = append(identity, fmt.Sprintf("%s/%s/%d", p.task, p.id, p.size))
			old += p.size
			count++
		}
		err = errors.Join(e, rows.Err(), rows.Close())
		if err != nil {
			return
		}
		if len(batch.pictures) > 0 {
			batches = append(batches, batch)
		}
	}
	sort.Strings(identity)
	revision = storageusage.Revision(strings.Join(identity, "\n"))
	if expected == "" {
		return
	}
	if expected != revision {
		err = errors.New("Состав вложений изменился. Обновите предпросмотр.")
		return
	}
	for _, batch := range batches {
		err = func() error {
			tx, e := beginWrite(ctx, batch.db)
			if e != nil {
				return e
			}
			defer tx.Rollback()
			for _, p := range batch.pictures {
				res, e := tx.ExecContext(ctx, `DELETE FROM task_images WHERE id=? AND task_id=? AND EXISTS(SELECT 1 FROM tasks WHERE id=? AND state='done') AND NOT EXISTS(SELECT 1 FROM net_outbox WHERE task_id=?)`, p.id, p.task, p.task, p.task)
				if e != nil {
					return e
				}
				if n, e := res.RowsAffected(); e != nil || n != 1 {
					return errors.New("Задача изменилась. Обновите предпросмотр.")
				}
			}
			return tx.Commit()
		}()
		if err != nil {
			return
		}
	}
	return
}

// A normal deletion makes pages reusable by the next report. Return space to
// the OS only on an idle store with sufficient room for SQLite's temporary copy.
func (s *Store) CompactStorage(ctx context.Context, root string, reserve int64) error {
	compact := func(st *Store) error {
		var freePages, pageSize, pages int64
		for _, q := range []struct {
			sql string
			n   *int64
		}{{"pragma freelist_count", &freePages}, {"pragma page_size", &pageSize}, {"pragma page_count", &pages}} {
			if err := st.db.QueryRowContext(ctx, q.sql).Scan(q.n); err != nil {
				return err
			}
		}
		if freePages*pageSize < 1<<20 {
			return nil
		}
		free, err := platform.FreeDiskBytes(root)
		if err != nil {
			return err
		}
		if free < 2*pages*pageSize+reserve {
			return errors.New("Освобождённые страницы будут использованы следующими отчётами. Для сжатия файла мало места на диске.")
		}
		var busy bool
		if err := st.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE state NOT IN ('done','cancelled','failed'))").Scan(&busy); err != nil {
			return err
		}
		if busy {
			return errors.New("Освобождённые страницы доступны новым отчётам. Сжатие файла отложено, пока есть активные задачи.")
		}
		_, err = st.db.ExecContext(ctx, "VACUUM")
		return err
	}
	if s.split != nil {
		return s.eachProjectStore(compact)
	}
	return compact(s)
}
