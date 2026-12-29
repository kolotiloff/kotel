package updatefeed

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// SupersededPackages uses the publication lock and the same per-platform
// shelves as the updater. Keep both referenced packages and the newest
// unreferenced package for rollback. Recently staged files are never swept.
func SupersededPackages(root string, remove bool) (int64, error) {
	var total int64
	for _, shelf := range []string{"", "share/darwin-arm64", "share/darwin-amd64", "share/windows-amd64", "share/linux-amd64", "share/linux-arm64"} {
		dir := filepath.Join(root, "updates", shelf)
		// Refuse to traverse an installer shelf redirected outside the data root.
		real, err := filepath.EvalSymlinks(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return total, err
		}
		base, err := filepath.EvalSymlinks(root)
		if err != nil {
			return total, err
		}
		if real != filepath.Join(base, "updates", shelf) {
			continue
		}
		size, e := supersededShelf(dir, remove)
		total += size
		if e != nil {
			return total, e
		}
	}
	return total, nil
}
func supersededShelf(dir string, remove bool) (int64, error) {
	lock, err := platform.Acquire(filepath.Join(dir, "download.lock"))
	if errors.Is(err, platform.ErrAlreadyRunning) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer lock.Release()
	keep := map[string]bool{}
	for _, name := range []string{"current.json", "manifest.json"} {
		raw, e := regularRead(filepath.Join(dir, name), 46000)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return 0, e
		}
		if name == "current.json" {
			var env signedEnvelope
			if json.Unmarshal(raw, &env) != nil {
				return 0, nil
			}
			raw = env.Manifest
		}
		var m Manifest
		if json.Unmarshal(raw, &m) != nil || !digestPattern.MatchString(m.SHA256) {
			return 0, nil
		}
		keep[m.SHA256] = true
	}
	if len(keep) == 0 {
		return 0, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var old []os.FileInfo
	for _, e := range entries {
		digest, ok := strings.CutSuffix(e.Name(), ".zip")
		if !ok || !digestPattern.MatchString(digest) || keep[digest] || !e.Type().IsRegular() {
			continue
		}
		f, err := e.Info()
		if err != nil {
			return 0, err
		}
		old = append(old, f)
	}
	sort.Slice(old, func(i, j int) bool { return old[i].ModTime().After(old[j].ModTime()) })
	var total int64
	for i, f := range old {
		if i == 0 || time.Since(f.ModTime()) < 24*time.Hour {
			continue
		}
		if remove {
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil {
				return total, err
			}
		}
		total += f.Size()
	}
	return total, nil
}
