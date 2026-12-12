package diagnostics

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// ResolveTerminalCLI validates the path reported by the owner's terminal.
// Windows command shims are resolved to programs we can launch directly.
func ResolveTerminalCLI(provider, path string) string {
	if resolved := platform.ExecutablePath(path); resolved != "" {
		return resolved
	}
	if runtime.GOOS != "windows" || !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") {
		return ""
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".ps1", ".bat":
	default:
		return ""
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	switch provider {
	case "codex":
		return cliprobe.NPMCodex(filepath.Dir(path))
	case "cursor":
		if cli := cliprobe.CursorNode(filepath.Join(filepath.Dir(path), "versions")); cli != "" {
			return cli
		}
		return cliprobe.NativePackage(provider)
	}
	return ""
}

// exeSuffix is the file extension of a program started directly. On Windows
// PATH lookup would otherwise also find .cmd scripts, which Messenger does
// not start (D-044).
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// CollectDesktop also checks explicit installation directories because a
// window opened from the desktop does not inherit the user's interactive
// PATH. Candidates are never executed by discovery.
func CollectDesktop(ctx context.Context, root string) Report {
	return desktopCandidates(Collect(ctx, root), nil)
}

// DesktopAgents is the window's passive lookup. It needs neither the
// controller status socket nor the data directory diagnostics.
func DesktopAgents() []Agent {
	return desktopCandidates(Report{Agents: collectPrograms()}, nil).Agents
}

func desktopCandidates(r Report, directories []string) Report {
	for i := range r.Agents {
		a := &r.Agents[i]
		if a.CLI.State == "candidate_found" {
			continue
		}
		dirs := directories
		if dirs == nil {
			dirs = cliprobe.InstallationDirs(a.Provider)
		}
		for _, p := range providers {
			if p.id != a.Provider {
				continue
			}
			for _, dir := range dirs {
				if !filepath.IsAbs(dir) {
					continue
				}
				for _, command := range p.commands {
					if path := platform.ExecutablePath(filepath.Join(dir, command+exeSuffix())); path != "" {
						a.CLI.State, a.CLI.Path, a.CLI.Command, a.CLI.Source = "candidate_found", path, command, "installation_directory"
						break
					}
				}
				if a.CLI.State == "candidate_found" {
					break
				}
			}
			if directories == nil && a.CLI.State != "candidate_found" {
				if path := cliprobe.NativePackage(p.id); path != "" {
					a.CLI.State, a.CLI.Path, a.CLI.Command, a.CLI.Source = "candidate_found", path, p.commands[0], "installation_directory"
				}
			}
			break
		}
	}
	return r
}
