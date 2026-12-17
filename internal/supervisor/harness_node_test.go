package supervisor

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestStageNodeTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tar fixture")
	}
	root := t.TempDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"bundle/bin/node", "bundle/lib/node_modules/npm/bin/npm-cli.js", "bundle/bin/extra", "bundle/lib/node_modules/npm/../../../../escape"} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0700, Size: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	hash := fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := stageNodeTools(canceled, root, "bundle", hash, bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatal("published cancelled download")
	}
	if _, _, err := stageNodeTools(ctx, root, "bundle", "invalid", bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatal("accepted wrong digest")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("left staged data", entries, err)
	}
	node, npm, err := stageNodeTools(ctx, root, "bundle", hash, bytes.NewReader(buf.Bytes()))
	if err != nil || node == "" || npm == "" {
		t.Fatal(node, npm, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(node), "extra")); !os.IsNotExist(err) {
		t.Fatal("unexpected extra file", err)
	}
	n, m, err := harnessNodeTools(ctx, root, "pi", func(int64, int64, string) { t.Fatal("second download") })
	if err != nil || node != n || npm != m {
		t.Fatal(n, m, err)
	}
	if cmd := localagent.HarnessProgram(root, "qwen-code", "fixture.js"); len(cmd) != 2 || cmd[0] != node {
		t.Fatal(cmd)
	}
}
func TestNodeArchivePins(t *testing.T) {
	for _, osname := range []string{"darwin", "linux", "win"} {
		for _, arch := range []string{"x64", "arm64"} {
			d := nodeDigests[osname+"-"+arch]
			if len(d) != 64 || strings.Trim(d, "0123456789abcdef") != "" {
				t.Fatal(osname, arch, d)
			}
		}
	}
}

func TestPiSystemNodeCompatibility(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	root := t.TempDir()
	node := filepath.Join(root, "node")
	for _, tc := range []struct {
		output string
		ok     bool
	}{
		{"v20.12.2", false}, {"v22.18.9", false}, {"v22.19.0", true}, {"v24.24.0", true}, {"unknown", false},
	} {
		if err := os.WriteFile(node, []byte("#!/bin/sh\n[ \"$1\" = --version ] || exit 1\necho "+tc.output+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if compatibleHarnessNode(context.Background(), "pi", node, root) != tc.ok {
			t.Errorf("unexpected compatibility for %s", tc.output)
		}
		if !compatibleHarnessNode(context.Background(), "qwen-code", node, root) {
			t.Fatal("Pi requirement applied to another harness")
		}
	}
}
