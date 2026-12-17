package localagent

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/platform"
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

// ExternalHarnessIDs is also the display order in settings and benchmarks.
var ExternalHarnessIDs = []string{"opencode", "qwen-code", "pi", "codex-cli"}

// The same registration drives discovery, activation and runtime selection.
// Entries are immutable. Each invocation gets a new event decoder.
type harnessPackage struct {
	Name, Pkg, Bin                  string
	MinimumNode, VersionPrefix      string
	ProbeEnv                        []string
	nativePackage                   func() string
	nativePlaceholder               string
	responses, includeProjectSkills bool
	pathHint                        func(mode, dir string) string
	lineLimit                       int
	childNames                      map[string]string
	classifyTool                    func(ToolFunction) (string, string)
	replyObserver                   func(RunOptions) func() harnessReplyObserver
	harnessAdapter
}

var HarnessPackages = map[string]harnessPackage{
	"opencode":  openCodePackage,
	"qwen-code": qwenPackage,
	"pi":        piPackage,
	"codex-cli": codexPackage,
}

// Optional archives come only from the registered package, never an
// arbitrary dependency supplied by the manifest.
func HarnessArchive(pkg string) string {
	for _, h := range HarnessPackages {
		if pkg == h.Pkg && h.nativePackage != nil {
			return h.nativePackage()
		}
	}
	return ""
}

func nativeHarnessEntry(root, version, name, bin string) string {
	dir := filepath.Join(root, "node_modules", name)
	var pkg struct{ Name, Version string }
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil || json.Unmarshal(data, &pkg) != nil || pkg.Name != name || pkg.Version != version {
		return ""
	}

	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	path := filepath.Join(dir, "bin", bin)
	info, err := os.Lstat(path)
	if err != nil || !platform.IsExecutable(path, info) {
		return ""
	}
	return path
}

// A portable toolchain lives under the owning data root. Never search a
// project's working directory or change the user's shell configuration.
const HarnessNodeVersion = "24.24.0"

func PrivateNodePaths(root string) (string, string) {
	dir := filepath.Join(root, "node-"+HarnessNodeVersion+"-"+runtime.GOOS+"-"+runtime.GOARCH)
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, "node.exe"), filepath.Join(dir, "node_modules", "npm", "bin", "npm-cli.js")
	}
	return filepath.Join(dir, "bin", "node"), filepath.Join(dir, "lib", "node_modules", "npm", "bin", "npm-cli.js")
}

func PrivateNodeTools(root string) (string, string) {
	if !filepath.IsAbs(root) {
		return "", ""
	}
	node, npm := PrivateNodePaths(root)
	bin, err := os.Lstat(node)
	if err != nil || !bin.Mode().IsRegular() || !platform.IsExecutable(node, bin) {
		return "", ""
	}
	if fi, err := os.Lstat(npm); err != nil || !fi.Mode().IsRegular() {
		return "", ""
	}
	return node, npm
}

// HarnessProgram is shared by the pre-activation probe and the real runner.
// Its entry must come from InspectHarness or ResolveHarness.
func HarnessProgram(root, id, entry string) []string {
	if native := HarnessPackages[id].nativePackage; native != nil && filepath.Base(filepath.Dir(filepath.Dir(entry))) == native() {
		return []string{entry}
	}
	if node, _ := PrivateNodeTools(root); node != "" {
		return []string{node, entry}
	}
	if node := NodeTool("node"); node != "" {
		return []string{node, entry}
	}
	return nil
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
	if h.nativePackage != nil && filepath.ToSlash(filepath.Clean(entry)) == h.nativePlaceholder {
		if native := nativeHarnessEntry(root, pkg.Version, h.nativePackage(), h.Bin); native != "" {
			return pkg.Version, native
		}
		return "", ""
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
