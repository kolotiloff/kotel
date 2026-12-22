package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallReplacesWrongBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture")
	for _, text := range []string{"first", "other", "other"} {
		if install(dir, "fixture", []byte(text)) != path {
			t.Fatal("install failed")
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != text {
			t.Fatal(err)
		}
	}
}
