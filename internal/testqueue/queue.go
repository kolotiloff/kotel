// Package testqueue prepares fresh SQLite files for tests that exercise an
// already initialized queue. Creation and migration tests use Open directly.
package testqueue

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// New returns a fixture factory. Only the closed, empty image is shared.
// Every copy goes through the real open path, including WAL and schema checks.
func New[T io.Closer](open func(string) (T, error)) func(testing.TB, string) T {
	image := sync.OnceValues(func() ([]byte, error) {
		dir, err := os.MkdirTemp("", "task-schema-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "queue.sqlite")
		st, err := open(path)
		if err != nil {
			return nil, err
		}
		if err := st.Close(); err != nil {
			return nil, err
		}
		// The last connection must have checkpointed the WAL before copying.
		if info, err := os.Stat(path + "-wal"); err == nil {
			if info.Size() != 0 {
				return nil, errors.New("empty task queue still has uncheckpointed changes")
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		return os.ReadFile(path)
	})
	return func(t testing.TB, path string) T {
		t.Helper()
		data, err := image()
		if err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = file.Write(data)
		if err := errors.Join(err, file.Close()); err != nil {
			t.Fatal(err)
		}
		st, err := open(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
}
