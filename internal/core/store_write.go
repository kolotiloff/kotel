package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Pin the connection until SQLite has finished the transaction. After a
// failed COMMIT database/sql considers the Tx done, but SQLite may still
// hold the writer lock and expose the uncommitted rows on that connection.
// Never put it back in the pool or replay the operation.
type storeWrite struct {
	*sql.Tx
	conn *sql.Conn
}

func beginWrite(ctx context.Context, db *sql.DB) (*storeWrite, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		releaseWriter(conn, busySnapshot(err))
		return nil, err
	}
	return &storeWrite{Tx: tx, conn: conn}, nil
}

func releaseWriter(conn *sql.Conn, discard bool) {
	if discard {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	}
	_ = conn.Close()
}

func (w *storeWrite) Commit() error {
	if w.conn == nil {
		return sql.ErrTxDone
	}
	err := w.Tx.Commit()
	releaseWriter(w.conn, err != nil)
	w.conn = nil
	return err
}

func (w *storeWrite) Rollback() error { return w.rollback(false) }

func (w *storeWrite) rollback(discard bool) error {
	if w.conn == nil {
		return sql.ErrTxDone
	}
	err := w.Tx.Rollback()
	releaseWriter(w.conn, discard || err != nil)
	w.conn = nil
	return err
}

func (s *Store) tx(fn func(*sql.Tx) error) error {
	err, started := s.runTx(fn)
	if !started && busySnapshot(err) {
		// BEGIN failed before any operation ran. Use a fresh connection.
		err, _ = s.runTx(fn)
	}
	return err
}

func busySnapshot(err error) bool {
	var dbErr *sqlite.Error
	return errors.As(err, &dbErr) && dbErr.Code() == sqlite3.SQLITE_BUSY_SNAPSHOT
}

func (s *Store) runTx(fn func(*sql.Tx) error) (err error, started bool) {
	w, err := beginWrite(context.Background(), s.db)
	if err != nil {
		return err, false
	}
	defer func() { _ = w.rollback(busySnapshot(err)) }()
	if err := fn(w.Tx); err != nil {
		return err, true
	}
	return w.Commit(), true
}

// A multi-query read needs a consistent snapshot, without reserving the
// writer lock while a worker streams output in another connection.
func (s *Store) readTx(read func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return read(tx)
}
