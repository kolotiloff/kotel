package platform

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrivateFilePublishesWholeSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings")
	for _, value := range []string{"first, a longer value", "next"} {
		if err := WritePrivateFile(path, []byte(value)); err != nil {
			t.Fatal(err)
		}
		if raw, err := ReadFile(path); err != nil || !bytes.Equal(raw, []byte(value)) {
			t.Fatal(err, string(raw))
		}
		if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
			t.Fatal("unexpected settings permissions", err)
		}
	}
	target := filepath.Join(dir, "existing")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFile(target, []byte("after")); err == nil {
		t.Fatal("invalid replacement accepted")
	}
	if raw, err := os.ReadFile(filepath.Join(target, "keep")); err != nil || string(raw) != "before" {
		t.Fatal("existing data lost")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatal("temporary file left behind", err)
	}
}
