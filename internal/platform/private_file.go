package platform

import (
	"os"
	"path/filepath"
)

// WritePrivateFile publishes a complete preference or version marker in
// an existing directory. Failure after replacement is unconfirmed. Leave
// the new file in place and let the caller report the error.
func WritePrivateFile(path string, raw []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kotel-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := ReplaceFile(tmp.Name(), path); err != nil {
		return err
	}
	return SyncDir(dir)
}
