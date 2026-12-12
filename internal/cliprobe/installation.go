package cliprobe

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// InstallationDirs is also used by the desktop, which may have a much
// shorter PATH than an interactive shell. Never search relative to cwd.
func InstallationDirs(provider string) []string {
	var dirs []string
	if d := os.Getenv("CODEX_INSTALL_DIR"); provider == "codex" && filepath.IsAbs(d) {
		dirs = append(dirs, d)
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
		if provider == "claude" {
			dirs = append(dirs, filepath.Join(home, ".claude", "local"))
		}
	}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
		if runtime.GOOS == "linux" {
			dirs = append(dirs, "/usr/bin")
		}
	} else if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
		switch provider {
		case "cursor":
			dirs = append(dirs, filepath.Join(local, "cursor-agent"))
		case "codex":
			dirs = append(dirs, filepath.Join(local, "Programs", "OpenAI", "Codex", "bin"))
		case "antigravity":
			dirs = append(dirs, filepath.Join(local, "agy", "bin"))
		}
	}
	return dirs
}

// NativePackage finds directly executable programs behind Windows launch
// scripts. A shim itself must never be run as a task executable.
func NativePackage(provider string) string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("APPDATA"); provider == "codex" && filepath.IsAbs(d) {
			return NPMCodex(filepath.Join(d, "npm"))
		}
		if d := os.Getenv("LOCALAPPDATA"); provider == "cursor" && filepath.IsAbs(d) {
			return CursorNode(filepath.Join(d, "cursor-agent", "versions"))
		}
	}
	return ""
}

// FindInstallation is used for explicit installs and unregistered updates.
// The generic "agent" name is only a passive discovery hint outside the
// Windows installer directory. Do not execute an unrelated PATH match.
func FindInstallation(provider string) string {
	name := map[string]string{"codex": "codex", "claude": "claude", "cursor": "cursor-agent", "antigravity": "agy"}[provider]
	if name == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if found, err := exec.LookPath(name); err == nil {
		if path := platform.ExecutablePath(found); path != "" {
			return path
		}
	}
	for _, d := range InstallationDirs(provider) {
		if path := platform.ExecutablePath(filepath.Join(d, name)); path != "" {
			return path
		}
		if runtime.GOOS == "windows" && provider == "cursor" && strings.EqualFold(filepath.Base(d), "cursor-agent") {
			if path := platform.ExecutablePath(filepath.Join(d, "agent.exe")); path != "" {
				return path
			}
		}
	}
	return NativePackage(provider)
}

// NPMCodex handles both the older vendor/<target>/codex layout and
// vendor/<target>/bin. Quote glob characters in the installation root.
func NPMCodex(npm string) string {
	if !filepath.IsAbs(npm) {
		return ""
	}
	modules := filepath.Join(npm, "node_modules", "@openai")
	modules = strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace(modules)
	var found []string
	for _, folder := range []string{"codex", "bin"} {
		for _, prefix := range []string{modules, filepath.Join(modules, "codex", "node_modules", "@openai")} {
			matches, _ := filepath.Glob(filepath.Join(prefix, "codex*", "vendor", "*", folder, "codex.exe"))
			found = append(found, matches...)
		}
	}
	sort.Strings(found)
	for _, path := range found {
		if platform.ExecutablePath(path) != "" {
			return path
		}
	}
	return ""
}

func CursorNode(versions string) string {
	if filepath.IsAbs(versions) {
		if dir := adapters.LatestCursorVersion(versions); dir != "" {
			return platform.ExecutablePath(filepath.Join(dir, "node.exe"))
		}
	}
	return ""
}
