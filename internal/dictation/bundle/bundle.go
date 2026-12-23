// Package bundle prepares the recognizer shipped inside a single-file desktop update.
package bundle

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
)

var payload, license []byte

// Prepare never searches PATH or executes an unverified file from the data directory.
// Use an atomic replacement so another window cannot see a partial executable.
func Prepare(home string) string {
	if len(payload) == 0 {
		return ""
	}
	name := "whisper-cli"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := filepath.Join(home, "dictation", "bin")
	if len(license) == 0 || install(dir, "LICENSE", license) == "" {
		return ""
	}
	return install(dir, name, payload)
}

func install(dir, name string, data []byte) string {
	if os.MkdirAll(dir, 0700) != nil {
		return ""
	}
	path := filepath.Join(dir, name)
	mode := os.FileMode(0700)
	if name == "LICENSE" {
		mode = 0600
	}
	matches := func() bool {
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(data)) || runtime.GOOS != "windows" && mode&0111 != 0 && st.Mode()&0111 == 0 {
			return false
		}
		got, err := os.ReadFile(path)
		return err == nil && bytes.Equal(got, data)
	}
	if matches() {
		return path
	}
	f, err := os.CreateTemp(dir, ".whisper-*")
	if err != nil {
		return ""
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Chmod(f.Name(), mode) != nil {
		return ""
	}
	if err = os.Rename(f.Name(), path); err != nil && !matches() {
		return ""
	}
	return path
}
