package supervisor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func (s *Supervisor) harnesses(ctx context.Context) []componentVersion {
	list := []componentVersion{{ID: "kotel", Name: "Kotel Harness", Version: buildinfo.Version, State: "builtin"}}
	for _, id := range []string{"opencode", "qwen-code"} {
		v := componentVersion{ID: id, Name: localagent.HarnessPackages[id].Name, State: "not_installed"}
		v.Version, _ = localagent.ResolveHarness(filepath.Join(s.root, "harnesses"), id, "")
		if v.Version != "" {
			v.State = "installed"
			if ctx != nil {
				v.Latest = latestComponent(ctx, id)
				v.State = releaseState(v.Version, v.Latest)
			}
		}
		list = append(list, v)
	}
	return list
}

// Install only allowlisted stable packages in a private prefix. Do not modify
// global npm packages or run package lifecycle scripts.
func (s *Supervisor) installHarness(ctx context.Context, id string) (any, error) {
	h, ok := localagent.HarnessPackages[id]
	if !ok {
		return nil, errors.New("неизвестный harness")
	}
	if !s.localRT.harnessMu.TryLock() {
		return nil, errors.New("уже идёт установка harness")
	}
	defer s.localRT.harnessMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	latest := latestComponent(ctx, id)
	if latest == "" {
		return nil, errors.New("не удалось проверить версию " + h.Name)
	}
	root := filepath.Join(s.root, "harnesses")
	dest := filepath.Join(root, id)
	if old, _ := localagent.ResolveHarness(root, id, ""); old != "" && !buildinfo.Older(old, latest) {
		return s.harnesses(nil), nil
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	args := []string{"install", "--prefix", stage, "--ignore-scripts", "--no-fund", "--no-audit", "--no-save", "--registry=https://registry.npmjs.org", h.Pkg + "@" + latest}
	npm, node := localagent.NodeTool("npm"), localagent.NodeTool("node")
	if npm == "" || node == "" {
		return nil, errors.New("для установки нужен Node.js с npm")
	}
	if runtime.GOOS == "windows" {
		dir := filepath.Dir(npm)
		npm = node
		args = append([]string{filepath.Join(dir, "node_modules", "npm", "bin", "npm-cli.js")}, args...)
	}
	cmd := exec.CommandContext(ctx, npm, args...)
	cmd.Dir = stage
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(node)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.WaitDelay = 2 * time.Second
	platform.HideConsole(cmd)
	runErr := cmd.Run()
	v, entry := localagent.InspectHarness(stage, id)
	if runErr != nil || v != latest {
		return nil, errors.New("не удалось установить и проверить " + h.Name + " через npm")
	}
	// The npm wrapper can be present even when the platform binary is missing.
	probeCtx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	probe := exec.CommandContext(probeCtx, node, entry, "--version")
	probe.Dir = stage
	probe.Env = []string{"PATH=" + filepath.Dir(node) + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + stage, "USERPROFILE=" + stage, "SystemRoot=" + os.Getenv("SystemRoot"), "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_MODELS_FETCH=1", "CI=1"}
	probe.WaitDelay = 2 * time.Second
	platform.HideConsole(probe)
	if err := probe.Run(); err != nil {
		return nil, errors.New("не удалось запустить " + h.Name + ". Проверьте совместимость Node.js и операционной системы")
	}
	if err := activateHarness(stage, dest, latest); err != nil {
		return nil, err
	}
	return s.harnesses(nil), nil
}

// Retain earlier releases for live workers and pinned benchmark runs.
func activateHarness(stage, dest, version string) error {
	dir := filepath.Join(dest, version)
	if err := os.Rename(stage, dir); err != nil {
		if v, _ := localagent.InspectHarness(dir, filepath.Base(dest)); v != version {
			return err
		}
	}
	f, err := os.CreateTemp(dest, ".current-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(version)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return platform.ReplaceFile(f.Name(), filepath.Join(dest, "current"))
}
