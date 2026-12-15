package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestReportImagesStayInProject(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "project")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte("\x89PNG\r\n\x1a\nfixture")
	for _, name := range []string{filepath.Join(root, "outside.png"), filepath.Join(dir, "grid.png")} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := reportImages(dir, []string{"grid.png"})
	if err != nil || len(out) != 1 || !bytes.Equal(out[0].Data, data) {
		t.Fatal(out, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "text.png"), []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, paths := range [][]string{{"../outside.png"}, {filepath.Join(root, "outside.png")}, {"grid.png", "text.png"}, {"grid.png", "grid.png", "grid.png", "grid.png", "grid.png"}} {
		if got, err := reportImages(dir, paths); err == nil || len(got) > 0 {
			t.Fatal(paths, err)
		}
	}
	if os.Symlink(root, filepath.Join(dir, "link")) == nil {
		if _, err := reportImages(dir, []string{"link/outside.png"}); err == nil {
			t.Fatal("followed symlink outside project")
		}
	}
}
