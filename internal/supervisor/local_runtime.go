package supervisor

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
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
	DownloadedBytes int64  `json:"downloaded_bytes,omitempty"`
	TotalBytes      int64  `json:"total_bytes,omitempty"`
	DownloadPhase   string `json:"download_phase,omitempty"`
	Error           string `json:"error,omitempty"`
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
	endpointID string
	engine     string
	binPath    string
	modelPath  string
	baseURL    string
	cmd        *exec.Cmd
	pid        int
	pgid       int
	state      string
	errMsg     string
	done       chan struct{}
	exitErr    error
	stderrTail *cappedBuffer
}

type engineDownloadProgress struct {
	Downloaded int64
	Total      int64
	Phase      string
}

type localEngineManager struct {
	harnessMu      sync.Mutex
	mu             sync.Mutex
	procs          map[string]*managedEngineProc
	downloading    map[string]bool
	progress       map[string]engineDownloadProgress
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
	downloading := make(map[string]bool, len(s.localRT.downloading))
	for k, v := range s.localRT.downloading {
		downloading[k] = v
	}
	progress := make(map[string]engineDownloadProgress, len(s.localRT.progress))
	for k, v := range s.localRT.progress {
		progress[k] = v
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
			name:        "qwen4_fast (NInfer)",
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
		if downloading[sp.id] {
			info.State = "downloading"
			if p, ok := progress[sp.id]; ok {
				info.DownloadedBytes = p.Downloaded
				info.TotalBytes = p.Total
				info.DownloadPhase = p.Phase
			}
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
		return nil, fmt.Errorf("автоматическая установка поддерживается для llama.cpp, qwen4_fast, Strata и Ollama")
	}

	s.localRT.mu.Lock()
	for _, proc := range s.localRT.procs {
		if proc.engine == engineID && (proc.state == "loaded" || proc.state == "loading") {
			s.localRT.mu.Unlock()
			return nil, errors.New("сначала выгрузите модели, работающие на этом движке")
		}
	}
	if s.localRT.downloading == nil {
		s.localRT.downloading = map[string]bool{}
	}
	if s.localRT.progress == nil {
		s.localRT.progress = map[string]engineDownloadProgress{}
	}
	if s.localRT.engineErrs == nil {
		s.localRT.engineErrs = map[string]string{}
	}
	if s.localRT.downloading[engineID] {
		s.localRT.mu.Unlock()
		return s.LocalAgentsState()
	}
	s.localRT.downloading[engineID] = true
	s.localRT.progress[engineID] = engineDownloadProgress{Phase: "downloading"}
	delete(s.localRT.engineErrs, engineID)
	s.localRT.mu.Unlock()

	onProgress := func(downloaded, total int64, phase string) {
		s.localRT.mu.Lock()
		if s.localRT.progress == nil {
			s.localRT.progress = map[string]engineDownloadProgress{}
		}
		s.localRT.progress[engineID] = engineDownloadProgress{
			Downloaded: downloaded,
			Total:      total,
			Phase:      phase,
		}
		s.localRT.mu.Unlock()
	}

	var tag string
	var err error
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
	delete(s.localRT.downloading, engineID)
	delete(s.localRT.progress, engineID)
	if err != nil {
		s.localRT.engineErrs[engineID] = err.Error()
	} else if tag != "" {
		if s.localRT.latestVersions == nil {
			s.localRT.latestVersions = map[string]string{}
		}
		s.localRT.latestVersions[engineID] = tag
	}
	s.localRT.mu.Unlock()

	if err != nil {
		return nil, err
	}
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

type ghReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghRelease struct {
	TagName string           `json:"tag_name"`
	Assets  []ghReleaseAsset `json:"assets"`
}

func fetchGitHubRelease(ctx context.Context, apiURL string) (ghRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return ghRelease{}, err
	}
	req.Header.Set("User-Agent", "Kotel")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ghRelease{}, fmt.Errorf("не удалось получить список релизов: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ghRelease{}, fmt.Errorf("GitHub вернул статус %d при поиске релиза", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ghRelease{}, fmt.Errorf("ошибка чтения ответа GitHub API: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var list []ghRelease
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return ghRelease{}, fmt.Errorf("некорректный ответ GitHub API: %w", err)
		}
		for _, r := range list {
			if len(r.Assets) > 0 {
				return r, nil
			}
		}
		if len(list) > 0 {
			return list[0], nil
		}
		return ghRelease{}, errors.New("список релизов GitHub пуст")
	}
	var release ghRelease
	if err := json.Unmarshal(trimmed, &release); err != nil {
		return ghRelease{}, fmt.Errorf("некорректный ответ GitHub API: %w", err)
	}
	return release, nil
}

type progressReader struct {
	r        io.Reader
	total    int64
	read     int64
	lastEmit time.Time
	onUpdate func(downloaded, total int64)
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		p.read += int64(n)
		if p.onUpdate != nil && (err != nil || time.Since(p.lastEmit) >= 120*time.Millisecond) {
			p.lastEmit = time.Now()
			p.onUpdate(p.read, p.total)
		}
	}
	return n, err
}

func downloadAndExtractAsset(ctx context.Context, assetURL, assetName, tmpDir, destDir string, onProgress func(downloaded, total int64, phase string)) error {
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return err
	}
	dlReq.Header.Set("User-Agent", "Kotel")
	dlClient := &http.Client{Timeout: 15 * time.Minute}
	dlResp, err := dlClient.Do(dlReq)
	if err != nil {
		return fmt.Errorf("не удалось скачать %s: %w", assetName, err)
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		return fmt.Errorf("ошибка скачивания %s: статус %d", assetName, dlResp.StatusCode)
	}

	totalBytes := dlResp.ContentLength
	if totalBytes < 0 {
		totalBytes = 0
	}
	if onProgress != nil {
		onProgress(0, totalBytes, "downloading")
	}

	tmpArchive, err := os.CreateTemp(tmpDir, "engine-dl-*")
	if err != nil {
		return err
	}
	tmpPath := tmpArchive.Name()
	defer os.Remove(tmpPath)
	pr := &progressReader{
		r:     dlResp.Body,
		total: totalBytes,
		onUpdate: func(downloaded, total int64) {
			if onProgress != nil {
				onProgress(downloaded, total, "downloading")
			}
		},
	}
	if _, err := io.Copy(tmpArchive, pr); err != nil {
		tmpArchive.Close()
		return fmt.Errorf("ошибка записи архива: %w", err)
	}
	if err := tmpArchive.Close(); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(pr.read, totalBytes, "extracting")
	}

	low := strings.ToLower(assetName)
	switch {
	case strings.HasSuffix(low, ".zip"):
		err = extractZip(tmpPath, destDir)
	case strings.HasSuffix(low, ".tar.gz"), strings.HasSuffix(low, ".tgz"), strings.HasSuffix(low, ".tar.gz.001"):
		err = extractTarGz(tmpPath, destDir)
	case strings.HasSuffix(low, ".7z"), strings.HasSuffix(low, ".7z.001"):
		err = extract7zArchive(ctx, tmpPath, destDir)
	case strings.HasSuffix(low, ".tar.zst"):
		err = extractTarZstArchive(ctx, tmpPath, destDir)
	default:
		err = extractTarGz(tmpPath, destDir)
	}
	if err != nil {
		return fmt.Errorf("не удалось распаковать %s: %w", assetName, err)
	}
	return nil
}

func extract7zArchive(ctx context.Context, archivePath, destDir string) error {
	for _, bin := range []string{"7z", "7zz", "7za"} {
		if p, err := exec.LookPath(bin); err == nil && p != "" {
			cmd := exec.CommandContext(ctx, p, "x", "-y", "-o"+destDir, archivePath)
			platform.HideConsole(cmd)
			if out, err := cmd.CombinedOutput(); err == nil {
				return nil
			} else if len(out) > 0 {
				// Fall through to system tar if 7z failed.
				_ = out
			}
		}
	}
	if p, err := exec.LookPath("tar"); err == nil && p != "" {
		cmd := exec.CommandContext(ctx, p, "-xf", archivePath, "-C", destDir)
		platform.HideConsole(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return errors.New("для распаковки .7z нужен 7-Zip или системный tar")
}

func extractTarZstArchive(ctx context.Context, archivePath, destDir string) error {
	if p, err := exec.LookPath("tar"); err == nil && p != "" {
		cmd := exec.CommandContext(ctx, p, "--zstd", "-xf", archivePath, "-C", destDir)
		platform.HideConsole(cmd)
		if _, err := cmd.CombinedOutput(); err == nil {
			return nil
		}
		cmd2 := exec.CommandContext(ctx, p, "-xf", archivePath, "-C", destDir)
		platform.HideConsole(cmd2)
		if out, err := cmd2.CombinedOutput(); err != nil {
			return fmt.Errorf("%w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return errors.New("для распаковки .tar.zst нужен tar с поддержкой zstd")
}

func installGitHubEngine(
	ctx context.Context,
	destDir string,
	apiURL string,
	binNames []string,
	picker func([]ghReleaseAsset, string, string) (string, string),
	companionPicker func([]ghReleaseAsset, string, string, string) (string, string),
	onProgress func(downloaded, total int64, phase string),
) (string, error) {
	release, err := fetchGitHubRelease(ctx, apiURL)
	if err != nil {
		return "", err
	}
	assetURL, assetName := picker(release.Assets, runtime.GOOS, runtime.GOARCH)
	if assetURL == "" {
		return "", fmt.Errorf("не найдена готовая сборка для %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return "", err
	}
	tmpExtract := destDir + ".tmp"
	_ = os.RemoveAll(tmpExtract)
	if err := os.MkdirAll(tmpExtract, 0o755); err != nil {
		return "", err
	}
	if err := downloadAndExtractAsset(ctx, assetURL, assetName, filepath.Dir(destDir), tmpExtract, onProgress); err != nil {
		_ = os.RemoveAll(tmpExtract)
		return "", err
	}
	if companionPicker != nil {
		if compURL, compName := companionPicker(release.Assets, runtime.GOOS, runtime.GOARCH, assetName); compURL != "" {
			if err := downloadAndExtractAsset(ctx, compURL, compName, filepath.Dir(destDir), tmpExtract, onProgress); err != nil {
				_ = os.RemoveAll(tmpExtract)
				return "", err
			}
		}
	}
	if p := searchBinaryInDir(tmpExtract, binNames); p == "" {
		_ = os.RemoveAll(tmpExtract)
		return "", errors.New("в архиве не найден исполняемый файл движка")
	} else if runtime.GOOS != "windows" {
		_ = os.Chmod(p, 0o755)
	}
	if release.TagName != "" {
		_ = os.WriteFile(filepath.Join(tmpExtract, "version.txt"), []byte(release.TagName+"\n"), 0o644)
	}

	_ = os.RemoveAll(destDir)
	if err := os.Rename(tmpExtract, destDir); err != nil {
		_ = os.RemoveAll(tmpExtract)
		return "", err
	}
	return release.TagName, nil
}

func pickLlamaAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns []string
	switch goos {
	case "darwin":
		if goarch == "arm64" {
			patterns = []string{"bin-macos-arm64.tar.gz", "bin-macos-arm64.zip"}
		} else {
			patterns = []string{"bin-macos-x64.tar.gz", "bin-macos-x64.zip"}
		}
	case "linux":
		if goarch == "arm64" {
			patterns = []string{"bin-ubuntu-arm64.tar.gz", "bin-ubuntu-arm64.zip"}
		} else {
			patterns = []string{"bin-ubuntu-x64.tar.gz", "bin-ubuntu-x64.zip"}
		}
	case "windows":
		if goarch == "arm64" {
			patterns = []string{"bin-win-vulkan-arm64.zip", "bin-win-cpu-arm64.zip"}
		} else {
			// Prefer CUDA builds for NVIDIA GPUs (e.g. RTX 4090), then Vulkan/CPU.
			for _, cuda := range []string{"-bin-win-cuda-12.", "-bin-win-cuda-13."} {
				for _, a := range assets {
					low := strings.ToLower(a.Name)
					if strings.HasPrefix(low, "llama-") && strings.Contains(low, cuda) && strings.HasSuffix(low, "-x64.zip") {
						return a.BrowserDownloadURL, a.Name
					}
				}
			}
			patterns = []string{"bin-win-vulkan-x64.zip", "bin-win-cpu-x64.zip"}
		}
	}
	for _, pat := range patterns {
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if strings.HasPrefix(low, "cudart-") {
				continue
			}
			if strings.HasSuffix(low, pat) {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

func pickLlamaCompanionAsset(assets []ghReleaseAsset, goos, goarch, primaryName string) (string, string) {
	if goos != "windows" {
		return "", ""
	}
	lowPrimary := strings.ToLower(primaryName)
	idx := strings.Index(lowPrimary, "-bin-win-cuda-")
	if idx < 0 {
		return "", ""
	}
	// e.g. llama-b13146-bin-win-cuda-12.4-x64.zip -> cudart-llama-bin-win-cuda-12.4-x64.zip
	wantSuffix := lowPrimary[idx:] // "-bin-win-cuda-12.4-x64.zip"
	for _, a := range assets {
		low := strings.ToLower(a.Name)
		if strings.HasPrefix(low, "cudart-llama") && strings.HasSuffix(low, wantSuffix) {
			return a.BrowserDownloadURL, a.Name
		}
	}
	return "", ""
}

func pickQwen4FastAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns [][]string
	switch goos {
	case "windows":
		patterns = [][]string{
			{"windows-x64", "cuda12.9-13.4", ".7z"},
			{"windows-x64", "cuda12", ".7z"},
			{"windows-x64", "cuda13", ".7z"},
			{"windows", ".zip"},
			{"win", ".7z"},
			{"win", ".zip"},
		}
	case "linux":
		patterns = [][]string{
			{"linux-x64", "cuda12.9-13.4", ".tar.gz"},
			{"linux-x64", "cuda12", ".tar.gz"},
			{"linux-x64", "cuda13", ".tar.gz"},
			{"linux", ".tar.gz"},
			{"linux", ".tgz"},
			{"linux", ".zip"},
		}
	}
	for _, parts := range patterns {
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if strings.HasPrefix(low, "sha256") || strings.HasSuffix(low, ".txt") || strings.HasSuffix(low, ".sig") {
				continue
			}
			ok := true
			for _, p := range parts {
				if !strings.Contains(low, p) {
					ok = false
					break
				}
			}
			if ok {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

func pickStrataAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns [][]string
	switch goos {
	case "darwin":
		if goarch == "arm64" {
			patterns = [][]string{{"strata-control", "macos-arm64"}}
		}
	case "windows":
		patterns = [][]string{{"strata-control", "windows-x86_64"}}
	case "linux":
		if goarch == "arm64" {
			patterns = [][]string{{"strata-control", "linux-aarch64"}}
		} else {
			patterns = [][]string{{"strata-control", "linux-x86_64"}}
		}
	}
	for _, parts := range patterns {
		var bestURL, bestName string
		for _, a := range assets {
			low := strings.ToLower(a.Name)
			if !strings.HasSuffix(low, ".zip") && !strings.HasSuffix(low, ".tar.gz") && !strings.HasSuffix(low, ".tgz") {
				continue
			}
			ok := true
			for _, p := range parts {
				if !strings.Contains(low, p) {
					ok = false
					break
				}
			}
			// Pick lexicographically highest version (e.g. strata-control-0.1.78 over 0.1.77).
			if ok && (bestName == "" || a.Name > bestName) {
				bestURL = a.BrowserDownloadURL
				bestName = a.Name
			}
		}
		if bestURL != "" {
			return bestURL, bestName
		}
	}
	return "", ""
}

func pickOllamaAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns []string
	switch goos {
	case "darwin":
		patterns = []string{"ollama-darwin.tgz"}
	case "windows":
		if goarch == "arm64" {
			patterns = []string{"ollama-windows-arm64.zip", "ollama-windows-amd64.zip"}
		} else {
			patterns = []string{"ollama-windows-amd64.zip"}
		}
	case "linux":
		if goarch == "arm64" {
			patterns = []string{"ollama-linux-arm64.tgz", "ollama-linux-arm64.tar.zst"}
		} else {
			patterns = []string{"ollama-linux-amd64.tgz", "ollama-linux-amd64.tar.zst"}
		}
	}
	for _, pat := range patterns {
		for _, a := range assets {
			if strings.EqualFold(a.Name, pat) {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

func extractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, filepath.Clean(hdr.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			_ = os.Symlink(hdr.Linkname, target)
		}
	}
	return nil
}

func extractZip(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range r.File {
		target := filepath.Join(destDir, filepath.Clean(f.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			continue
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		mode := f.Mode() & 0o777
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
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
func (s *Supervisor) prepareManagedLocalTask(ctx context.Context, taskID string) (string, error) {
	if s.store == nil || taskID == "" {
		return "", nil
	}
	snap, ok, err := s.store.TaskLocalSnapshot(taskID)
	if err != nil || !ok || snap.Endpoint.ID == "" {
		return "", nil
	}
	ep := snap.Endpoint
	if liveEP, found, lErr := s.store.LocalEndpoint(snap.Endpoint.ID); lErr == nil && found {
		ep = liveEP
	}
	mode := ep.Mode
	if mode == "" && ep.ModelPath != "" {
		mode = localagent.EndpointModeManaged
	}
	if mode != localagent.EndpointModeManaged {
		return "", nil
	}

	rt := s.LocalModelRuntime(ep)
	if rt.State == "loading" {
		deadline := time.Now().Add(90 * time.Second)
		for rt.State == "loading" && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
			rt = s.LocalModelRuntime(ep)
		}
	}
	if rt.State != "loaded" || rt.BaseURL == "" {
		if ep.AutoLoadBlocked {
			return "", errors.New(unloadedManagedModelMsg)
		}
		loadCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
		_, loadErr := s.LoadLocalModel(loadCtx, ep.ID)
		cancel()
		if loadErr != nil {
			return "", fmt.Errorf("%s (%v)", unloadedManagedModelMsg, loadErr)
		}
		rt = s.LocalModelRuntime(ep)
		if rt.State != "loaded" || rt.BaseURL == "" {
			return "", errors.New(unloadedManagedModelMsg)
		}
	}
	if snap.Endpoint.BaseURL != rt.BaseURL {
		_ = s.store.UpdateTaskLocalSnapshotEndpointURL(taskID, rt.BaseURL)
	}
	return rt.BaseURL, nil
}

// LoadLocalModel starts the local inference engine process for a managed model
// file, waits for /health to become ready, and clears AutoLoadBlocked.
func (s *Supervisor) LoadLocalModel(ctx context.Context, endpointID string) (any, error) {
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
	if _, err := os.Stat(ep.ModelPath); err != nil {
		return nil, fmt.Errorf("файл модели не найден: %s", ep.ModelPath)
	}

	binPath := strings.TrimSpace(ep.EnginePath)
	if binPath == "" {
		for _, eng := range s.DiscoverLocalEngines() {
			if eng.ID == ep.Engine && eng.State == "installed" && eng.Path != "" {
				binPath = eng.Path
				break
			}
		}
	}
	if binPath == "" {
		return nil, fmt.Errorf("движок %s не установлен — установите его в блоке «Движки»", ep.Engine)
	}

	// If already loaded, return current state.
	s.localRT.mu.Lock()
	if cur := s.localRT.procs[endpointID]; cur != nil && (cur.state == "loaded" || cur.state == "loading") {
		s.localRT.mu.Unlock()
		return s.LocalAgentsState()
	}
	port, err := pickFreeLocalPort()
	if err != nil {
		s.localRT.mu.Unlock()
		return nil, fmt.Errorf("не удалось выбрать свободный порт: %w", err)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	args := buildEngineArgs(ep, port)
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
		endpointID: endpointID,
		engine:     ep.Engine,
		binPath:    binPath,
		modelPath:  ep.ModelPath,
		baseURL:    baseURL,
		cmd:        cmd,
		pid:        pid,
		pgid:       pid,
		state:      "loading",
		done:       make(chan struct{}),
		stderrTail: tail,
	}
	if s.localRT.procs == nil {
		s.localRT.procs = map[string]*managedEngineProc{}
	}
	s.localRT.procs[endpointID] = proc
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
	if s.localRT.procs[endpointID] == proc {
		proc.state = "loaded"
		proc.errMsg = ""
	}
	s.localRT.mu.Unlock()

	ep.BaseURL = baseURL
	ep.AutoLoadBlocked = false
	if ep.Model == "" {
		ep.Model = strings.TrimSuffix(filepath.Base(ep.ModelPath), filepath.Ext(ep.ModelPath))
	}
	_ = s.store.SaveLocalEndpoint(ep)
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
	ctxLen := ep.ContextWindow
	if ctxLen <= 0 {
		ctxLen = 32768
	}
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
	if extra := splitExtraArgs(ep.ExtraArgs); len(extra) > 0 {
		args = append(args, extra...)
	}
	return args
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
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 2 * time.Second}
	healthPath := "/health"
	if engine == localagent.EngineOllama {
		healthPath = "/api/tags"
	}
	healthURL := strings.TrimRight(baseURL, "/") + healthPath
	for {
		select {
		case <-proc.done:
			if engine == localagent.EngineStrata && proc.exitErr == nil {
				// Strata launch --no-tui exits 0 once its background server is ready.
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
				if resp, err := client.Do(req); err == nil {
					_ = resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						return nil
					}
				}
			} else {
				return errors.New("процесс движка завершился до готовности")
			}
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if time.Now().After(deadline) {
			return errors.New("превышено время ожидания запуска модели")
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
