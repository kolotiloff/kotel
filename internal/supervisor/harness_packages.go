package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func (s *Supervisor) harnesses(ctx context.Context) []componentVersion {
	list := []componentVersion{{ID: "kotel", Name: "Kotel Harness", Version: buildinfo.Version, State: "builtin"}}
	for _, id := range localagent.ExternalHarnessIDs {
		v := componentVersion{ID: id, Name: localagent.HarnessPackages[id].Name, State: "not_installed"}
		v.Version, _ = localagent.ResolveHarness(filepath.Join(s.root, "harnesses"), id, "")
		s.localRT.mu.Lock()
		if job := s.localRT.downloads[id]; job != nil {
			v.downloadProgress = job.downloadProgress
			v.State = "downloading"
		}
		s.localRT.mu.Unlock()
		if v.State != "downloading" && v.Version != "" {
			v.State = "installed"
		}
		list = append(list, v)
	}
	if ctx != nil {
		var checks sync.WaitGroup
		for i := range list {
			v := &list[i]
			if v.State != "installed" {
				continue
			}
			checks.Add(1)
			go func() {
				defer checks.Done()
				v.Latest = latestComponent(ctx, v.ID)
				v.State = releaseState(v.Version, v.Latest)
			}()
		}
		checks.Wait()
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
	s.localRT.mu.Lock()
	ctx, err := s.localRT.startDownloadLocked(ctx, id)
	s.localRT.mu.Unlock()
	if err != nil {
		return nil, err
	}
	err = s.installHarnessVersion(ctx, id, h.Name, h.Pkg)
	s.localRT.mu.Lock()
	err = s.localRT.finishDownloadLocked(id, err)
	s.localRT.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.harnesses(nil), nil
}

func (s *Supervisor) installHarnessVersion(ctx context.Context, id, name, pkg string) error {
	report := func(n, total int64, phase string) { s.localRT.reportDownload(id, n, total, phase) }
	rel, err := getHarnessRelease(ctx, pkg, "latest")
	latest := rel.Version
	if err != nil {
		return errors.New("не удалось проверить версию " + name)
	}
	root := filepath.Join(s.root, "harnesses")
	dest := filepath.Join(root, id)
	if old, entry := localagent.ResolveHarness(root, id, ""); old != "" && !buildinfo.Older(old, latest) {
		if localagent.HarnessPackages[id].MinimumNode != "" || len(localagent.HarnessProgram(root, id, entry)) == 0 {
			if _, _, err := harnessNodeTools(ctx, root, id, report); err != nil {
				return err
			}
		}
		return checkHarnessExecutable(ctx, id, name, entry, old, root)
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	args := []string{"install", "--prefix", stage, "--ignore-scripts", "--no-fund", "--no-audit", "--no-save", "--registry=https://registry.npmjs.org"}
	node, npm, err := harnessNodeTools(ctx, root, id, report)
	if err != nil {
		return err
	}
	archives, err := os.MkdirTemp(root, ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(archives)
	paths, err := downloadHarness(ctx, archives, rel, report)
	if err != nil {
		return err
	}
	args = append(args, paths...)
	report(0, 0, "installing")
	if runtime.GOOS == "windows" && filepath.Base(npm) != "npm-cli.js" {
		npm = filepath.Join(filepath.Dir(npm), "node_modules", "npm", "bin", "npm-cli.js")
	}
	if filepath.Base(npm) == "npm-cli.js" {
		args = append([]string{npm}, args...)
		npm = node
	}
	cmd := exec.Command(npm, args...)
	cmd.Dir = stage
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(node)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.WaitDelay = 2 * time.Second
	runErr := platform.RunChildGroup(ctx, cmd)
	report(0, 0, "verifying")
	v, entry := localagent.InspectHarness(stage, id)
	if runErr != nil || v != latest {
		return errors.New("не удалось установить и проверить " + name + " через npm")
	}
	if err := checkHarnessExecutable(ctx, id, name, entry, latest, root); err != nil {
		return err
	}
	report(0, 0, "publishing")
	if err := ctx.Err(); err != nil {
		return err
	}
	return activateHarness(ctx, stage, dest, latest)
}

// Check the version of the actual entry point before changing current.
// The manifest and a successful exit alone cannot confirm a matching build.
func checkHarnessExecutable(ctx context.Context, id, name, entry, version, root string) error {
	program := localagent.HarnessProgram(root, id, entry)
	if len(program) == 0 {
		return errors.New("не удалось найти исполняемый файл harness")
	}
	home, err := os.MkdirTemp(root, ".probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	env := []string{"PATH=" + filepath.Dir(program[0]) + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + home, "USERPROFILE=" + home, "SystemRoot=" + os.Getenv("SystemRoot"), "CI=1"}
	pkg := localagent.HarnessPackages[id]
	env = append(env, pkg.ProbeEnv...)
	out := cliprobe.RunWithTimeout(ctx, program[0], home, env, append(program[1:], "--version"), 20*time.Second)
	if out.Failure != "" || out.Exit != 0 {
		return errors.New("не удалось запустить " + name + ". Проверьте совместимость Node.js и операционной системы")
	}
	want := pkg.VersionPrefix + version
	if strings.TrimSpace(string(out.Stdout)) != want {
		return fmt.Errorf("%s не подтвердил версию %s", name, version)
	}
	return nil
}

// Retain earlier releases for live workers and pinned benchmark runs.
func activateHarness(ctx context.Context, stage, dest, version string) error {
	dir := filepath.Join(dest, version)
	if err := os.Rename(stage, dir); err != nil {
		id := filepath.Base(dest)
		v, entry := localagent.InspectHarness(dir, id)
		if v != version {
			return err
		}
		if err := checkHarnessExecutable(ctx, id, localagent.HarnessPackages[id].Name, entry, version, filepath.Dir(dest)); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return platform.WritePrivateFile(filepath.Join(dest, "current"), []byte(version))
}

// Remove only the managed installations of a known external harness.
// Leave agent profiles, journals, shared Node tools and global CLIs alone.
func (s *Supervisor) uninstallHarness(id string) (any, error) {
	if _, ok := localagent.HarnessPackages[id]; !ok {
		return nil, errors.New("этот harness нельзя удалить")
	}
	if !s.localRT.harnessMu.TryLock() {
		return nil, errors.New("дождитесь окончания установки harness")
	}
	defer s.localRT.harnessMu.Unlock()
	if s.activeBenchmark() != nil {
		return nil, errors.New("дождитесь завершения бенчмарка")
	}
	active, err := s.store.ActiveLocalTasksByEndpoint()
	if err != nil {
		return nil, err
	}
	for _, refs := range active {
		for _, ref := range refs {
			snap, ok, e := s.store.TaskLocalSnapshot(ref.TaskID)
			if e != nil || !ok || snap.Agent.Harness == id {
				return nil, errors.New("дождитесь завершения задач harness")
			}
		}
	}
	root := filepath.Join(s.root, "harnesses")
	dir := filepath.Join(root, id)
	for _, path := range []string{root, dir} {
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("папка harness недоступна")
		}
	}
	if v, _ := localagent.ResolveHarness(root, id, ""); v == "" {
		return nil, errors.New("harness не установлен")
	}
	// Detach all versions together before deleting. A failed rename leaves
	// the previous installation selectable.
	trash, e := os.MkdirTemp(root, ".removing-")
	if e != nil {
		return nil, e
	}
	if e = os.Rename(dir, filepath.Join(trash, id)); e != nil {
		_ = os.Remove(trash)
		return nil, errors.New("не удалось удалить harness, проверьте запущенные задачи")
	}
	s.notifyLocalSettings()
	if e = os.RemoveAll(trash); e != nil {
		return nil, errors.New("harness отключён, часть файлов не удалось удалить")
	}
	return s.harnesses(nil), nil
}
