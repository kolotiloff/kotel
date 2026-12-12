package localagent

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
)

// NodeTool also covers desktop launches without the user's shell PATH.
func NodeTool(name string) string {
	if name != "node" && name != "npm" {
		return ""
	}
	if path, err := exec.LookPath(name); err == nil && filepath.IsAbs(path) {
		return path
	}
	if runtime.GOOS == "darwin" {
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
			if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
				return path
			}
		}
	}
	return ""
}

var HarnessPackages = map[string]struct{ Name, Pkg, Bin string }{
	"opencode":  {"OpenCode", "opencode-ai", "opencode"},
	"qwen-code": {"Qwen Code", "@qwen-code/qwen-code", "qwen"},
}

func InspectHarness(root, id string) (string, string) {
	h, ok := HarnessPackages[id]
	if !ok {
		return "", ""
	}
	dir := filepath.Join(root, "node_modules", h.Pkg)
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", ""
	}
	var pkg struct {
		Name, Version string
		Bin           json.RawMessage
	}
	if json.Unmarshal(data, &pkg) != nil || pkg.Name != h.Pkg || !buildinfo.IsStable(pkg.Version) {
		return "", ""
	}
	var entry string
	if json.Unmarshal(pkg.Bin, &entry) != nil {
		var bins map[string]string
		if json.Unmarshal(pkg.Bin, &bins) != nil {
			return "", ""
		}
		entry = bins[h.Bin]
	}
	if !filepath.IsLocal(entry) {
		return "", ""
	}
	info, err := os.Stat(filepath.Join(dir, entry))
	if err != nil || !info.Mode().IsRegular() {
		return "", ""
	}
	return pkg.Version, filepath.Join(dir, entry)
}

func ResolveHarness(root, id, version string) (string, string) {
	if _, ok := HarnessPackages[id]; !ok || !filepath.IsAbs(root) {
		return "", ""
	}
	if version == "" {
		raw, err := os.ReadFile(filepath.Join(root, id, "current"))
		if err != nil {
			return "", ""
		}
		version = strings.TrimSpace(string(raw))
	}
	if !buildinfo.IsStable(version) {
		return "", ""
	}
	actual, bin := InspectHarness(filepath.Join(root, id, version), id)
	if actual != version {
		return "", ""
	}
	return actual, bin
}
