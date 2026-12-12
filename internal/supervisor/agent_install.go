package supervisor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/journal"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

const agentInstallTimeout = 5 * time.Minute

// runAgentInstallerFunc is overridden in tests so remote/local install flows
// are verified without network calls or mutating the host machine.
var runAgentInstallerFunc = runOfficialAgentInstaller

// runAgentInstalls polls for claimed local or remote CLI installation requests
// serially outside the mailbox loop so a slow installer never blocks tasks.
func (s *Supervisor) runAgentInstalls(ctx context.Context) {
	ticker := time.NewTicker(networkInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		brokerID := ""
		if net, ok := s.server.Network(); ok {
			brokerID = net.BrokerID
		}
		s.answerAgentInstall(ctx, brokerID)
		select {
		case <-ctx.Done():
			return
		case <-s.cliWake:
		case <-ticker.C:
		}
	}
}

func (s *Supervisor) wakeCLI() {
	select {
	case s.cliWake <- struct{}{}:
	default:
	}
}

func (s *Supervisor) answerAgentInstall(ctx context.Context, brokerID string) {
	r, err := s.store.ClaimAgentInstallRequest(brokerID)
	if err != nil {
		journal.Printf("agent install request could not be read")
		return
	}
	if r.ID == "" {
		return
	}
	defer s.notifyWindowChanges()
	// Drain pending work serially, including coalesced wakes.
	defer s.wakeCLI()
	if r.Update {
		s.updateInstalledCLI(ctx, r)
		return
	}
	confirm := func(cli, state string) {
		version := cliVersion(ctx, r.Agent, resolveCLIPath(cli))
		if version == "" {
			_ = s.store.ReplyAgentInstall(r, "unknown", "", "version_unavailable")
			return
		}
		if err := s.RegisterAgent(r.Agent, cli); err != nil {
			_ = s.store.ReplyAgentInstall(r, "failed", "", "registration_failed")
			return
		}
		_ = s.store.ReplyAgentInstall(r, state, version, "")
	}
	// A registered agent retains its profile, enabled state and model list.
	if version, _, err := cliprobe.RegisteredVersion(ctx, s.store, r.Agent); err == nil && version != "" {
		_ = s.store.ReplyAgentInstall(r, "already_installed", version, "")
		return
	}
	cli, err := s.installedCLI(r.Agent)
	if err != nil {
		_ = s.store.ReplyAgentInstall(r, "unknown", "", "registry_unavailable")
		return
	}
	if cli == "" {
		cli = findInstalledAgentCLI(r.Agent)
	}
	if cli != "" {
		confirm(cli, "already_installed")
		return
	}
	if err := s.store.ReplyAgentInstall(r, "running", "", ""); err != nil {
		return
	}
	installCtx, cancel := context.WithTimeout(ctx, agentInstallTimeout)
	defer cancel()

	cli, reason := runAgentInstallerFunc(installCtx, r.Agent, s.root)
	if installCtx.Err() != nil || reason == "timeout_or_cancelled" {
		_ = s.store.ReplyAgentInstall(r, "unknown", "", "timeout_or_cancelled")
		return
	}
	if reason != "" {
		_ = s.store.ReplyAgentInstall(r, "failed", "", reason)
		return
	}
	if cli == "" {
		cli = findInstalledAgentCLI(r.Agent)
	}
	if cli == "" {
		_ = s.store.ReplyAgentInstall(r, "failed", "", "not_found_after_install")
		return
	}
	confirm(cli, "installed")

}

func agentBinaryName(provider string) string {
	switch provider {
	case "claude":
		return "claude"
	case "codex":
		return "codex"
	case "cursor":
		return "cursor-agent"
	case "antigravity":
		return "agy"
	default:
		return ""
	}
}

func resolveCLIPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !platform.IsExecutable(path, info) {
		return ""
	}
	return path
}

func findInstalledAgentCLI(provider string) string {
	bin := agentBinaryName(provider)
	if bin == "" {
		return ""
	}
	if found, err := exec.LookPath(bin); err == nil {
		if resolved := resolveCLIPath(found); resolved != "" {
			return resolved
		}
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	if provider == "codex" && os.Getenv("CODEX_INSTALL_DIR") != "" {
		candidates = append(candidates, filepath.Join(os.Getenv("CODEX_INSTALL_DIR"), bin))
	}
	if home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", bin),
			filepath.Join(home, ".claude", "local", bin),
		)
	}
	if runtime.GOOS == "windows" {
		for _, c := range candidates {
			candidates = append(candidates, c+".exe")
		}
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			switch provider {
			case "cursor":
				candidates = append(candidates,
					filepath.Join(localApp, "cursor-agent", "cursor-agent.exe"),
					filepath.Join(localApp, "cursor-agent", "agent.exe"),
				)
			case "codex":
				candidates = append(candidates,
					filepath.Join(localApp, "Programs", "OpenAI", "Codex", "bin", "codex.exe"),
				)
			case "antigravity":
				candidates = append(candidates,
					filepath.Join(localApp, "agy", "bin", "agy.exe"),
				)
			}
		}
	} else {
		candidates = append(candidates, filepath.Join("/opt/homebrew/bin", bin), filepath.Join("/usr/local/bin", bin))
	}
	for _, c := range candidates {
		if resolved := resolveCLIPath(c); resolved != "" {
			return resolved
		}
	}
	return ""
}

func runOfficialAgentInstaller(ctx context.Context, provider, root string) (string, string) {
	if !core.TaskProviders[provider] {
		return "", "unsupported_os"
	}
	if root == "" {
		return "", "installer_failed"
	}
	dir := filepath.Join(root, "agent-setup", "remote-"+provider)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", "installer_failed"
	}
	if runtime.GOOS == "windows" {
		urls := map[string]string{
			"claude":      "https://claude.ai/install.ps1",
			"codex":       "https://chatgpt.com/codex/install.ps1",
			"cursor":      "https://cursor.com/install?win32=true",
			"antigravity": "https://antigravity.google/cli/install.ps1",
		}
		scriptPath := filepath.Join(dir, "installer.ps1")
		dl := exec.Command("powershell.exe", "-NoProfile", "-Command",
			"Invoke-WebRequest -UseBasicParsing -Uri '"+urls[provider]+"' -OutFile '"+strings.ReplaceAll(scriptPath, "'", "''")+"'")
		if err := platform.RunChildGroup(ctx, dl); err != nil {
			if ctx.Err() != nil {
				return "", "timeout_or_cancelled"
			}
			return "", "download_failed"
		}
		run := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", scriptPath)
		if err := platform.RunChildGroup(ctx, run); err != nil {
			if ctx.Err() != nil {
				return "", "timeout_or_cancelled"
			}
			return "", "installer_failed"
		}
		return findInstalledAgentCLI(provider), ""
	}
	urls := map[string]string{
		"claude":      "https://claude.ai/install.sh",
		"codex":       "https://chatgpt.com/codex/install.sh",
		"cursor":      "https://cursor.com/install",
		"antigravity": "https://antigravity.google/cli/install.sh",
	}
	scriptPath := filepath.Join(dir, "installer.sh")
	dl := exec.Command("curl", "-fsSL", urls[provider], "-o", scriptPath)
	if err := platform.RunChildGroup(ctx, dl); err != nil {
		if ctx.Err() != nil {
			return "", "timeout_or_cancelled"
		}
		return "", "download_failed"
	}
	run := exec.Command("bash", scriptPath)
	if err := platform.RunChildGroup(ctx, run); err != nil {
		if ctx.Err() != nil {
			return "", "timeout_or_cancelled"
		}
		return "", "installer_failed"
	}
	return findInstalledAgentCLI(provider), ""
}
