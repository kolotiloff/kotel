package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// LocalEngineInfo describes an inference engine's availability on this machine.
type LocalEngineInfo struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	State           string `json:"state"` // "installed", "not_installed", "downloading"
	Path            string `json:"path,omitempty"`
	Version         string `json:"version,omitempty"`
	LatestVersion   string `json:"latest_version,omitempty"`
	UpdateState     string `json:"update_state,omitempty"`
	UpdateAvailable bool   `json:"update_available,omitempty"`
	Managed         bool   `json:"managed,omitempty"`
	CanInstall      bool   `json:"can_install,omitempty"`
	DownloadURL     string `json:"download_url,omitempty"`
	downloadProgress
	Error string `json:"error,omitempty"`
}

// LocalModelRuntimeStatus reports the live process/VRAM state of a managed model.
type LocalModelRuntimeStatus struct {
	EndpointID      string   `json:"endpoint_id"`
	State           string   `json:"state"` // "unloaded", "loading", "loaded", "error"
	BaseURL         string   `json:"base_url,omitempty"`
	PID             int      `json:"pid,omitempty"`
	AutoLoadBlocked bool     `json:"auto_load_blocked,omitempty"`
	ActiveTasks     []string `json:"active_tasks,omitempty"`
	Error           string   `json:"error,omitempty"`
}

type managedEngineProc struct {
	endpointID  string
	engine      string
	binPath     string
	modelPath   string
	baseURL     string
	cmd         *exec.Cmd
	pid         int
	pgid        int
	state       string
	errMsg      string
	done        chan struct{}
	exitErr     error
	stderrTail  *cappedBuffer
	ready       chan struct{}
	users       int
	idleSince   time.Time
	idleStopped chan struct{}
	idleTimeout time.Duration
}

type localEngineManager struct {
	harnessMu      sync.Mutex
	mu             sync.Mutex
	procs          map[string]*managedEngineProc
	downloads      map[string]*componentDownload
	engineErrs     map[string]string
	latestVersions map[string]string
}

type cappedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.max <= 0 {
		c.max = 8192
	}
	if len(p) >= c.max {
		c.buf.Reset()
		c.buf.Write(p[len(p)-c.max:])
		return len(p), nil
	}
	if c.buf.Len()+len(p) > c.max {
		excess := c.buf.Len() + len(p) - c.max
		c.buf.Next(excess)
	}
	return c.buf.Write(p)
}

func (c *cappedBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.TrimSpace(c.buf.String())
}

// Release API URLs can be overridden in tests.
var (
	llamaReleaseAPIURL     = "https://api.github.com/repos/ggml-org/llama.cpp/releases?per_page=10"
	qwen4FastReleaseAPIURL = "https://api.github.com/repos/iamwavecut/ninfer-all/releases/latest"
	strataReleaseAPIURL    = "https://api.github.com/repos/Niko1221/Strata/releases/latest"
	ollamaReleaseAPIURL    = "https://api.github.com/repos/ollama/ollama/releases/latest"
)

// DiscoverLocalEngines inspects this computer for installed inference engines.
func (s *Supervisor) DiscoverLocalEngines() []LocalEngineInfo {
	s.localRT.mu.Lock()
	progress := make(map[string]downloadProgress, len(s.localRT.downloads))
	for id, d := range s.localRT.downloads {
		progress[id] = d.downloadProgress
	}
	engineErrs := make(map[string]string, len(s.localRT.engineErrs))
	for k, v := range s.localRT.engineErrs {
		engineErrs[k] = v
	}
	latestVersions := make(map[string]string, len(s.localRT.latestVersions))
	for k, v := range s.localRT.latestVersions {
		latestVersions[k] = v
	}
	s.localRT.mu.Unlock()

	specs := []struct {
		id          string
		name        string
		desc        string
		dirName     string
		binNames    []string
		canInstall  bool
		downloadURL string
	}{
		{
			id:          localagent.EngineLlamaCpp,
			name:        "llama.cpp",
			desc:        "Универсальный движок для GGUF на macOS, Windows и Linux",
			dirName:     "llama-cpp",
			binNames:    exeNames("llama-server"),
			canInstall:  true,
			downloadURL: "https://github.com/ggml-org/llama.cpp/releases",
		},
		{
			id:          localagent.EngineQwen4Fast,
			name:        "NInfer",
			desc:        "Максимальная скорость для Qwen4 на NVIDIA GPU",
			dirName:     "qwen4-fast",
			binNames:    exeNames("ninfer-serve", "ninfer-server", "ninfer", "llama-server", "qwen4_fast"),
			canInstall:  true,
			downloadURL: "https://github.com/iamwavecut/ninfer-all/releases",
		},
		{
			id:          localagent.EngineStrata,
			name:        "Strata",
			desc:        "Крупные MoE-модели и Qwen4 с гибридным VRAM и RAM",
			dirName:     "strata",
			binNames:    strataBinNames(),
			canInstall:  true,
			downloadURL: "https://github.com/Niko1221/Strata/releases",
		},
	}

	out := make([]LocalEngineInfo, 0, len(specs))
	enginesRoot := filepath.Join(s.root, "engines")
	for _, sp := range specs {
		info := LocalEngineInfo{
			ID:            sp.id,
			Name:          sp.name,
			Description:   sp.desc,
			State:         "not_installed",
			LatestVersion: latestVersions[sp.id],
			CanInstall:    sp.canInstall,
			DownloadURL:   sp.downloadURL,
			Error:         engineErrs[sp.id],
		}
		if p, active := progress[sp.id]; active {
			info.State = "downloading"
			info.downloadProgress = p
			out = append(out, info)
			continue
		}
		if p, managed := findEngineBinary(enginesRoot, sp.dirName, sp.binNames); p != "" {
			info.State = "installed"
			info.Path = p
			info.Managed = managed
			if managed {
				if raw, err := os.ReadFile(filepath.Join(enginesRoot, sp.dirName, "version.txt")); err == nil {
					info.Version = strings.TrimSpace(string(raw))
				}
			}
			if _, checked := latestVersions[sp.id]; checked {
				info.UpdateState = releaseState(info.Version, info.LatestVersion)
				info.UpdateAvailable = info.Managed && info.UpdateState == "available"
			}
		}
		out = append(out, info)
	}
	return out
}

func exeNames(names ...string) []string {
	if runtime.GOOS != "windows" {
		return names
	}
	out := make([]string, 0, len(names)*2)
	for _, n := range names {
		out = append(out, n+".exe", n)
	}
	return out
}

func strataBinNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"strata.exe", "strata.cmd", "strata-control.exe", "strata-server.exe", "strata", "strata-control", "strata-server"}
	}
	return []string{"strata", "strata-control", "strata-server"}
}

func execEngineCmd(binPath string, args ...string) *exec.Cmd {
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(binPath), ".cmd") {
		cmdArgs := append([]string{"/c", binPath}, args...)
		return exec.Command("cmd.exe", cmdArgs...)
	}
	return exec.Command(binPath, args...)
}

func execEngineCmdContext(ctx context.Context, binPath string, args ...string) *exec.Cmd {
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(binPath), ".cmd") {
		cmdArgs := append([]string{"/c", binPath}, args...)
		return exec.CommandContext(ctx, "cmd.exe", cmdArgs...)
	}
	return exec.CommandContext(ctx, binPath, args...)
}

func findEngineBinary(enginesRoot, dirName string, binNames []string) (string, bool) {
	// 1. Kotel-managed engines directory (<root>/engines/<dirName>).
	managedDir := filepath.Join(enginesRoot, dirName)
	if p := searchBinaryInDir(managedDir, binNames); p != "" {
		return p, true
	}
	// 2. Acceptance test directory (~/KotelTest/local-models/<dirName>).
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		testDir := filepath.Join(home, "KotelTest", "local-models", dirName)
		if p := searchBinaryInDir(testDir, binNames); p != "" {
			return p, false
		}
	}
	// 3. System PATH.
	for _, name := range binNames {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return p, false
		}
	}
	return "", false
}

func searchBinaryInDir(dir string, binNames []string) string {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return ""
	}
	want := make(map[string]bool, len(binNames))
	for _, n := range binNames {
		want[strings.ToLower(n)] = true
	}
	var found string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if want[strings.ToLower(d.Name())] {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// CheckLocalEngineUpdates queries GitHub for the latest release tags of
// supported engines and caches them for display in the Engines block.
func (s *Supervisor) CheckLocalEngineUpdates(ctx context.Context) (any, error) {
	urls := map[string]string{localagent.EngineLlamaCpp: llamaReleaseAPIURL, localagent.EngineQwen4Fast: qwen4FastReleaseAPIURL, localagent.EngineStrata: strataReleaseAPIURL, localagent.EngineOllama: ollamaReleaseAPIURL}
	check, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, engine := range s.DiscoverLocalEngines() {
		if engine.State != "installed" || urls[engine.ID] == "" {
			continue
		}
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			rel, err := fetchGitHubRelease(check, urls[id])
			if err != nil {
				rel.TagName = ""
			}
			s.localRT.mu.Lock()
			defer s.localRT.mu.Unlock()
			if s.localRT.latestVersions == nil {
				s.localRT.latestVersions = map[string]string{}
			}
			s.localRT.latestVersions[id] = rel.TagName
		}(engine.ID)
	}
	wg.Wait()
	return s.LocalAgentsState()
}

// InstallLocalEngine downloads and installs (or updates in-place) a supported
// inference engine into <root>/engines/<engine>/.
func (s *Supervisor) InstallLocalEngine(ctx context.Context, engineID string) (any, error) {
	engineID = strings.TrimSpace(engineID)
	if engineID != localagent.EngineLlamaCpp && engineID != localagent.EngineQwen4Fast && engineID != localagent.EngineStrata && engineID != localagent.EngineOllama {
		return nil, fmt.Errorf("автоматическая установка поддерживается для llama.cpp, NInfer, Strata и Ollama")
	}

	s.localRT.mu.Lock()
	for _, proc := range s.localRT.procs {
		if proc.engine == engineID && (proc.state == "loaded" || proc.state == "loading") {
			s.localRT.mu.Unlock()
			return nil, errors.New("сначала выгрузите модели, работающие на этом движке")
		}
	}
	ctx, err := s.localRT.startDownloadLocked(ctx, engineID)
	if err != nil {
		s.localRT.mu.Unlock()
		return nil, err
	}
	if s.localRT.engineErrs == nil {
		s.localRT.engineErrs = map[string]string{}
	}
	delete(s.localRT.engineErrs, engineID)
	s.localRT.mu.Unlock()
	onProgress := func(n, total int64, phase string) { s.localRT.reportDownload(engineID, n, total, phase) }
	var tag string
	switch engineID {
	case localagent.EngineLlamaCpp:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "llama-cpp"), llamaReleaseAPIURL, exeNames("llama-server"), pickLlamaAsset, pickLlamaCompanionAsset, onProgress)
	case localagent.EngineQwen4Fast:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "qwen4-fast"), qwen4FastReleaseAPIURL, exeNames("ninfer-serve", "ninfer-server", "ninfer", "llama-server", "qwen4_fast"), pickQwen4FastAsset, nil, onProgress)
	case localagent.EngineStrata:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "strata"), strataReleaseAPIURL, strataBinNames(), pickStrataAsset, nil, onProgress)
	case localagent.EngineOllama:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "ollama"), ollamaReleaseAPIURL, exeNames("ollama"), pickOllamaAsset, nil, onProgress)
	}

	s.localRT.mu.Lock()
	err = s.localRT.finishDownloadLocked(engineID, err)
	if err != nil && !errors.Is(err, errDownloadCancelled) {
		s.localRT.engineErrs[engineID] = err.Error()
	} else if err == nil && tag != "" {
		if s.localRT.latestVersions == nil {
			s.localRT.latestVersions = map[string]string{}
		}
		s.localRT.latestVersions[engineID] = tag
	}
	s.localRT.mu.Unlock()

	if err != nil {
		return nil, err
	}
	s.notifyEndpointChange()
	return s.LocalAgentsState()
}

// UninstallLocalEngine removes a Kotel-managed engine directory.
func (s *Supervisor) UninstallLocalEngine(engineID string) (any, error) {
	engineID = strings.TrimSpace(engineID)
	dirName := engineDirName(engineID)
	if dirName == "" {
		return nil, errors.New("неизвестный движок")
	}

	s.localRT.mu.Lock()
	for _, proc := range s.localRT.procs {
		if proc.engine == engineID && (proc.state == "loaded" || proc.state == "loading") {
			s.localRT.mu.Unlock()
			return nil, errors.New("сначала выгрузите модели, работающие на этом движке")
		}
	}
	s.localRT.mu.Unlock()

	managedDir := filepath.Join(s.root, "engines", dirName)
	if err := os.RemoveAll(managedDir); err != nil {
		return nil, fmt.Errorf("не удалось удалить движок: %w", err)
	}
	s.notifyEndpointChange()
	return s.LocalAgentsState()
}

func engineDirName(engineID string) string {
	switch engineID {
	case localagent.EngineLlamaCpp:
		return "llama-cpp"
	case localagent.EngineQwen4Fast:
		return "qwen4-fast"
	case localagent.EngineStrata:
		return "strata"
	case localagent.EngineOllama:
		return "ollama"
	default:
		return ""
	}
}

// LocalModelRuntime returns the live runtime state for one managed model endpoint.
func (s *Supervisor) LocalModelRuntime(ep localagent.EndpointConfig) LocalModelRuntimeStatus {
	st := LocalModelRuntimeStatus{
		EndpointID:      ep.ID,
		State:           "unloaded",
		BaseURL:         ep.BaseURL,
		AutoLoadBlocked: ep.AutoLoadBlocked,
	}
	s.localRT.mu.Lock()
	proc := s.localRT.procs[ep.ID]
	if proc != nil {
		st.State = proc.state
		st.BaseURL = proc.baseURL
		st.PID = proc.pid
		st.Error = proc.errMsg
	}
	s.localRT.mu.Unlock()
	return st
}

const unloadedManagedModelMsg = "Модель не загружена — включите её в Настройках → Модели"

// prepareManagedLocalTask ensures a task targeting a managed local model has a
// live running engine and uses its current BaseURL (never a stale SQLite port).
// If the model is not loaded and auto-load is allowed, it attempts to load it;
// otherwise it returns a clear Russian error instead of letting local-worker
// fail with a raw TCP connection refused error.
func (s *Supervisor) prepareManagedLocalTask(ctx context.Context, taskID string) (string, func(), error) {
	if s.store == nil || taskID == "" {
		return "", nil, nil
	}
	snap, err := s.store.LocalTaskLaunchSettings(taskID)
	if err != nil {
		return "", nil, fmt.Errorf("Не удалось прочитать настройки локальной задачи: %w", err)
	}
	ep := snap.Endpoint
	if ep.Mode != localagent.EndpointModeManaged && !(ep.Mode == "" && ep.ModelPath != "") {
		return "", nil, nil
	}
	url, release, err := s.acquireManagedModel(ctx, ep, 120*time.Second)
	if err != nil {
		return "", nil, err
	}
	if ep.BaseURL != url {
		if err := s.store.UpdateTaskLocalSnapshotEndpointURL(taskID, url); err != nil {
			release()
			return "", nil, err
		}
	}
	return url, release, nil
}

// Resolve on the model host. Reuse one discovery snapshot for a whole list,
// and skip filesystem discovery entirely for server-only inventories.
func (s *Supervisor) engineResolver(engines []LocalEngineInfo) func(localagent.EndpointConfig) string {
	return func(ep localagent.EndpointConfig) string {
		if path := strings.TrimSpace(ep.EnginePath); path != "" {
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return path
			}
			return ""
		}
		if engines == nil {
			engines = s.DiscoverLocalEngines()
		}
		for _, eng := range engines {
			if eng.ID == ep.Engine && eng.State == "installed" {
				return eng.Path
			}
		}
		return ""
	}
}

// LoadLocalModel starts the local inference engine process for a managed model
// file, waits for /health to become ready, and clears AutoLoadBlocked.
func (s *Supervisor) LoadLocalModel(ctx context.Context, endpointID string) (any, error) {
	return s.loadLocalModel(ctx, endpointID, false)
}

func (s *Supervisor) loadLocalModel(ctx context.Context, endpointID string, automatic bool) (any, error) {
	endpointID = strings.TrimSpace(endpointID)
	ep, ok, err := s.store.LocalEndpoint(endpointID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("модель не найдена")
	}
	if ep.Mode != localagent.EndpointModeManaged {
		return nil, errors.New("загрузка в память доступна только для локальных файлов моделей")
	}
	if automatic && !ep.CanAutoLoad() {
		return nil, errors.New(unloadedManagedModelMsg)
	}
	if _, err := os.Stat(ep.ModelPath); err != nil {
		return nil, fmt.Errorf("файл модели не найден: %s", ep.ModelPath)
	}

	binPath := s.engineResolver(nil)(ep)
	if binPath == "" {
		return nil, fmt.Errorf("движок %s не установлен — установите его в блоке «Движки»", ep.Engine)
	}

	// If already loaded, return current state.
	s.localRT.mu.Lock()
	if cur := s.localRT.procs[endpointID]; cur != nil {
		state, ready, stopping := cur.state, cur.ready, cur.idleStopped
		s.localRT.mu.Unlock()
		if state == "unloading" && stopping != nil {
			// A new request arrived just after the idle check claimed the process.
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-stopping:
				return s.loadLocalModel(ctx, endpointID, automatic)
			}
		}
		if state == "loading" {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-ready:
				state = s.LocalModelRuntime(ep).State
			}
		}
		if state != "loaded" {
			return nil, errors.New(unloadedManagedModelMsg)
		}
		return s.LocalAgentsState()
	}
	port, err := pickFreeLocalPort()
	if err != nil {
		s.localRT.mu.Unlock()
		return nil, fmt.Errorf("не удалось выбрать свободный порт: %w", err)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	launch := ep
	if !automatic && ep.AutoLoadBlocked {
		launch.ContextWindow = localagent.NativeCheckWindow(ep)
	}
	args := buildEngineArgs(launch, port)
	cmd := execEngineCmd(binPath, args...)
	cmd.Dir = filepath.Dir(binPath)
	if ep.Engine == localagent.EngineOllama {
		cmd.Env = append(os.Environ(), fmt.Sprintf("OLLAMA_HOST=127.0.0.1:%d", port))
	}
	platform.HideConsole(cmd)
	if err := platform.SetNewGroup(cmd); err != nil {
		s.localRT.mu.Unlock()
		return nil, err
	}
	tail := &cappedBuffer{max: 8192}
	cmd.Stdout = tail
	cmd.Stderr = tail

	if err := platform.StartGroup(cmd); err != nil {
		s.localRT.mu.Unlock()
		return nil, fmt.Errorf("не удалось запустить движок %s: %w", ep.Engine, err)
	}
	pid := cmd.Process.Pid
	proc := &managedEngineProc{
		endpointID:  endpointID,
		engine:      ep.Engine,
		binPath:     binPath,
		modelPath:   ep.ModelPath,
		baseURL:     baseURL,
		cmd:         cmd,
		pid:         pid,
		pgid:        pid,
		state:       "loading",
		done:        make(chan struct{}),
		stderrTail:  tail,
		ready:       make(chan struct{}),
		idleTimeout: ep.IdleTimeout(),
	}
	if s.localRT.procs == nil {
		s.localRT.procs = map[string]*managedEngineProc{}
	}
	s.localRT.procs[endpointID] = proc
	defer close(proc.ready)
	s.localRT.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		s.localRT.mu.Lock()
		proc.exitErr = waitErr
		// Strata `launch --no-tui` daemonizes its server and returns 0.
		if ep.Engine == localagent.EngineStrata && waitErr == nil {
			s.localRT.mu.Unlock()
			close(proc.done)
			return
		}
		if s.localRT.procs[endpointID] == proc {
			if proc.state != "unloading" {
				proc.state = "unloaded"
				if waitErr != nil {
					proc.state = "error"
					proc.errMsg = waitErr.Error()
				}
			}
			delete(s.localRT.procs, endpointID)
		}
		s.localRT.mu.Unlock()
		close(proc.done)
		s.notifyWindowChanges()
		if s.server != nil {
			s.server.NotifyPresence()
		}
	}()

	if err := waitForEngineHealth(ctx, ep.Engine, baseURL, proc); err != nil {
		_ = stopManagedProc(proc)
		s.localRT.mu.Lock()
		if s.localRT.procs[endpointID] == proc {
			delete(s.localRT.procs, endpointID)
		}
		s.localRT.mu.Unlock()
		return nil, formatEngineStartError(err, tail.String())
	}

	s.localRT.mu.Lock()
	if s.localRT.procs[endpointID] != proc || proc.state != "loading" {
		s.localRT.mu.Unlock()
		return nil, errors.New("загрузка модели прервана")
	}
	defaultModel := strings.TrimSuffix(filepath.Base(ep.ModelPath), filepath.Ext(ep.ModelPath))
	if err := s.store.RecordLocalModelReady(ep, baseURL, defaultModel); err != nil {
		proc.state = "unloading"
		s.localRT.mu.Unlock()
		stopErr := stopManagedProc(proc)
		s.localRT.mu.Lock()
		if stopErr == nil && s.localRT.procs[endpointID] == proc {
			delete(s.localRT.procs, endpointID)
		}
		s.localRT.mu.Unlock()
		return nil, errors.Join(err, stopErr)
	}
	proc.state = "loaded"
	proc.idleSince = time.Now()
	proc.errMsg = ""
	s.localRT.mu.Unlock()
	if ep.Engine == localagent.EngineLlamaCpp && ep.ReasoningLevels == "" {
		if levels := reportedReasoningLevels(ctx, baseURL); levels != "" {
			// Optional metadata must not fail an otherwise usable engine.
			_ = s.store.RecordReportedLevels(ep, baseURL, levels)
		}
	}
	s.notifyWindowChanges()
	if s.server != nil {
		s.server.NotifyPresence()
	}
	return s.LocalAgentsState()
}

// UnloadLocalModel stops the managed engine process to free VRAM and blocks
// automatic reloads until explicitly loaded again.
func (s *Supervisor) UnloadLocalModel(ctx context.Context, endpointID string, force bool) (any, error) {
	endpointID = strings.TrimSpace(endpointID)
	ep, ok, err := s.store.LocalEndpoint(endpointID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("модель не найдена")
	}

	s.localRT.mu.Lock()
	proc := s.localRT.procs[endpointID]
	if proc != nil {
		proc.state = "unloading"
	}
	s.localRT.mu.Unlock()

	if proc != nil {
		if err := stopManagedProc(proc); err != nil {
			return nil, fmt.Errorf("не удалось выгрузить модель: %w", err)
		}
		s.localRT.mu.Lock()
		if s.localRT.procs[endpointID] == proc {
			delete(s.localRT.procs, endpointID)
		}
		s.localRT.mu.Unlock()
	}
	if err := s.store.SetLocalEndpointAutoLoadBlocked(ep.ID, true); err != nil {
		return nil, err
	}
	s.notifyWindowChanges()
	if s.server != nil {
		s.server.NotifyPresence()
	}
	return s.LocalAgentsState()
}

// ShutdownLocalModels stops all managed local model processes cleanly.
func (s *Supervisor) ShutdownLocalModels() {
	s.localRT.mu.Lock()
	procs := make([]*managedEngineProc, 0, len(s.localRT.procs))
	for _, p := range s.localRT.procs {
		p.state = "unloading"
		procs = append(procs, p)
	}
	s.localRT.mu.Unlock()
	for _, p := range procs {
		_ = stopManagedProc(p)
	}
}

func stopManagedProc(proc *managedEngineProc) error {
	if proc == nil {
		return nil
	}
	if proc.engine == localagent.EngineStrata && proc.binPath != "" {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		stopCmd := execEngineCmdContext(stopCtx, proc.binPath, "launch", "--stop")
		platform.HideConsole(stopCmd)
		_ = stopCmd.Run()
		cancel()
	}
	if proc.cmd == nil || proc.cmd.Process == nil {
		return nil
	}
	select {
	case <-proc.done:
		return nil
	default:
	}
	_ = platform.SignalGroup(proc.pgid)
	select {
	case <-proc.done:
		return nil
	case <-time.After(5 * time.Second):
	}
	_ = proc.cmd.Process.Kill()
	select {
	case <-proc.done:
		return nil
	case <-time.After(3 * time.Second):
		return errors.New("процесс движка не завершился вовремя")
	}
}

func formatEngineStartError(err error, stderr string) error {
	low := strings.ToLower(stderr)
	for _, needle := range []string{
		"out of memory",
		"cudamalloc",
		"failed to allocate",
		"insufficient memory",
		"not enough memory",
		"ggml_backend_cuda_buffer_type_alloc_buffer",
		"vk::outofdevicememory",
		"metal buffer",
		"allocate buffer",
		"cuda error 2",
	} {
		if strings.Contains(low, needle) {
			return errors.New("не хватает видеопамяти (VRAM) для загрузки модели. Освободите видеокарту, уменьшите контекст или переключите размещение на «VRAM и RAM»")
		}
	}
	if strings.Contains(low, "address already in use") {
		return errors.New("не удалось занять локальный порт для движка, попробуйте загрузить модель ещё раз")
	}
	if strings.Contains(low, "--ngram-table") {
		return errors.New("модель не запустилась: требуется файл n-gram таблицы (--ngram-table). Скачайте companion-файл с n-gram таблицей из того же репозитория HuggingFace и положите его в папку рядом с файлом модели")
	}
	detail := strings.TrimSpace(stderr)
	if len(detail) > 240 {
		detail = detail[len(detail)-240:]
	}
	if detail != "" {
		return fmt.Errorf("модель не запустилась: %w (%s)", err, detail)
	}
	return fmt.Errorf("модель не запустилась: %w", err)
}

func buildEngineArgs(ep localagent.EndpointConfig, port int) []string {
	ctxLen := localagent.EffectiveContextWindow(ep.ContextWindow)
	var args []string
	switch ep.Engine {
	case localagent.EngineQwen4Fast:
		// NInfer (ninfer-serve) takes positional artifact path + --max-context / --kv-capacity.
		args = []string{
			ep.ModelPath,
			"--host", "127.0.0.1",
			"--port", strconv.Itoa(port),
			"--max-context", strconv.Itoa(ctxLen),
			"--kv-capacity", strconv.Itoa(ctxLen),
		}
		if !strings.Contains(strings.ToLower(ep.ExtraArgs), "--ngram-table") {
			if ngramPath := findCompanionNgramTable(ep.ModelPath); ngramPath != "" {
				args = append(args, "--ngram-table", ngramPath)
			}
		}
	case localagent.EngineStrata:
		// Strata CLI (`strata launch`) manages VRAM/RAM/SSD placement and serves OpenAI API.
		args = []string{
			"launch",
			"--model-path", ep.ModelPath,
			"--context", strconv.Itoa(ctxLen),
			"--access", "local",
			"--port", strconv.Itoa(port),
			"--no-api-key",
			"--tune", "skip",
			"--restart",
			"--yes",
			"--no-tui",
		}
	case localagent.EngineOllama:
		args = []string{"serve"}
	default:
		// llama.cpp (llama-server) and compatible servers.
		// Use Flash Attention + Q8_0 KV-cache by default to halve context VRAM usage.
		ngl := "99"
		if ep.MemoryMode == localagent.MemoryRAM {
			ngl = "0"
		}
		args = []string{
			"-m", ep.ModelPath,
			"--host", "127.0.0.1",
			"--port", strconv.Itoa(port),
			"-c", strconv.Itoa(ctxLen),
			"-ngl", ngl,
			"-fa", "on",
			"-ctk", "q8_0",
			"-ctv", "q8_0",
			"--jinja",
		}
		switch ep.MemoryMode {
		case localagent.MemoryVRAMKVRAM, localagent.MemoryRAM:
			args = append(args, "--no-kv-offload")
		case localagent.MemoryVRAMRAM:
			args = append(args, "--fit", "on")
		}
	}
	extra := splitExtraArgs(ep.ExtraArgs)
	if ep.Engine == localagent.EngineLlamaCpp {
		if projector := dustProjector(ep, extra); projector != "" {
			args = append(args, "--mmproj", projector)
		}
	}
	return append(args, extra...)
}

// Only pair the matching Dust release and parameter count. Never pick the
// first projector in a shared models directory. Explicit CLI flags win.
func dustProjector(ep localagent.EndpointConfig, extra []string) string {
	family := localagent.DustFamily(ep.Model)
	if family == "" || !strings.EqualFold(filepath.Ext(ep.ModelPath), ".gguf") || localagent.DustFamily(filepath.Base(ep.ModelPath)) != family {
		return ""
	}
	for _, flag := range extra {
		key, _, _ := strings.Cut(flag, "=")
		switch key {
		case "--no-mmproj", "-mm", "--mmproj", "--mmproj-url":
			return ""
		}
	}
	// GGUF publishers put mmproj before or after the model family. Keep
	// the original pair first and retain the actual casing on Linux.
	dir := filepath.Dir(ep.ModelPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	preferred := []string{
		family + ".mmproj-bf16.gguf", family + ".mmproj-q8_0.gguf",
		family + ".mmproj-f16.gguf", "mmproj-" + family + "-bf16.gguf",
		"mmproj-" + family + "-q8_0.gguf", "mmproj-" + family + "-f16.gguf",
	}
	var best string
	for _, entry := range entries {
		rank := slices.Index(preferred, strings.ToLower(entry.Name()))
		if rank < 0 {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			best = path
			preferred = preferred[:rank]
		}
	}
	return best
}

// findCompanionNgramTable scans the directory of modelPath for a companion
// n-gram table file (a non-directory file other than modelPath whose lowercase
// name contains "ngram").
func findCompanionNgramTable(modelPath string) string {
	modelPath = strings.TrimSpace(modelPath)
	if modelPath == "" {
		return ""
	}
	dir := filepath.Dir(modelPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	modelBase := filepath.Base(modelPath)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.EqualFold(name, modelBase) {
			continue
		}
		if strings.Contains(strings.ToLower(name), "ngram") {
			return filepath.Join(dir, name)
		}
	}
	return ""
}

// splitExtraArgs splits a user-entered flag string into CLI arguments,
// respecting single and double quotes.
func splitExtraArgs(raw string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	inTok := false
	for _, r := range raw {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inTok = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inTok {
				out = append(out, cur.String())
				cur.Reset()
				inTok = false
			}
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	if inTok {
		out = append(out, cur.String())
	}
	return out
}

func pickFreeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

func waitForEngineHealth(ctx context.Context, engine, baseURL string, proc *managedEngineProc) error {
	timeout := 90 * time.Second
	if engine == localagent.EngineStrata {
		// First Strata launch may download its GPU backend pack.
		timeout = 180 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second}
	healthPath := "/health"
	if engine == localagent.EngineOllama {
		healthPath = "/api/tags"
	}
	healthURL := strings.TrimRight(baseURL, "/") + healthPath
	delay := 25 * time.Millisecond
	done := proc.done
	for {
		select {
		case <-done:
			// The launcher may exit successfully before its server is ready.
			// Stop watching a closed channel and run just one check per tick.
			if engine != localagent.EngineStrata || proc.exitErr != nil {
				return errors.New("процесс движка завершился до готовности")
			}
			done = nil
		default:
		}
		if ctx.Err() != nil {
			break
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
		case <-done:
		case <-time.After(delay):
			delay = min(delay*2, 300*time.Millisecond)
		}
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("превышено время ожидания запуска модели")
	}
	return ctx.Err()
}

// Read only the template capabilities of our new loopback server. This
// endpoint does not generate any tokens. Older builds can omit /props.
func reportedReasoningLevels(ctx context.Context, baseURL string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/props", nil)
	if err != nil {
		return ""
	}
	client := &http.Client{Timeout: 500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var props struct {
		Template struct {
			Levels []string `json:"reasoning_effort_levels"`
		} `json:"chat_template_caps"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&props) != nil {
		return ""
	}
	for _, id := range props.Template.Levels {
		if strings.Contains(id, ",") {
			return ""
		}
	}
	levels, _ := localagent.NormalizeReasoningLevels(strings.Join(props.Template.Levels, ","))
	return levels
}
