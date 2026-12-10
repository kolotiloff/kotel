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
	UpdateAvailable bool   `json:"update_available,omitempty"`
	Managed         bool   `json:"managed,omitempty"`
	CanInstall      bool   `json:"can_install,omitempty"`
	DownloadURL     string `json:"download_url,omitempty"`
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
	modelPath  string
	baseURL    string
	cmd        *exec.Cmd
	pid        int
	pgid       int
	state      string
	errMsg     string
	done       chan struct{}
	stderrTail *cappedBuffer
}

type localEngineManager struct {
	mu             sync.Mutex
	procs          map[string]*managedEngineProc
	downloading    map[string]bool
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
	llamaReleaseAPIURL     = "https://api.github.com/repos/ggml-org/llama.cpp/releases/latest"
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
			binNames:    exeNames("ninfer-server", "ninfer", "llama-server", "qwen4_fast"),
			canInstall:  true,
			downloadURL: "https://github.com/iamwavecut/ninfer-all/releases",
		},
		{
			id:          localagent.EngineStrata,
			name:        "Strata",
			desc:        "Крупные MoE-модели с гибридным VRAM и RAM",
			dirName:     "strata",
			binNames:    exeNames("strata-q4-lite", "strata-server", "strata", "llama-server"),
			canInstall:  true,
			downloadURL: "https://github.com/Niko1221/Strata/releases",
		},
		{
			id:          localagent.EngineOllama,
			name:        "Ollama",
			desc:        "Локальный сервер моделей",
			dirName:     "ollama",
			binNames:    exeNames("ollama"),
			canInstall:  true,
			downloadURL: "https://github.com/ollama/ollama/releases",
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
			if info.LatestVersion != "" && info.Version != "" && info.LatestVersion != info.Version {
				info.UpdateAvailable = true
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

func findEngineBinary(enginesRoot, dirName string, binNames []string) (string, bool) {
	// 1. Kotel-managed engines directory (<root>/engines/<dirName>).
	managedDir := filepath.Join(enginesRoot, dirName)
	if p := searchBinaryInDir(managedDir, binNames); p != "" {
		return p, true
	}
	// 2. Acceptance test directory (~/AgentMessengerTest/local-models/<dirName>).
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		testDir := filepath.Join(home, "AgentMessengerTest", "local-models", dirName)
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
	checks := []struct {
		id  string
		url string
	}{
		{localagent.EngineLlamaCpp, llamaReleaseAPIURL},
		{localagent.EngineQwen4Fast, qwen4FastReleaseAPIURL},
		{localagent.EngineStrata, strataReleaseAPIURL},
		{localagent.EngineOllama, ollamaReleaseAPIURL},
	}
	found := map[string]string{}
	for _, c := range checks {
		if rel, err := fetchGitHubRelease(ctx, c.url); err == nil && rel.TagName != "" {
			found[c.id] = rel.TagName
		}
	}
	s.localRT.mu.Lock()
	if s.localRT.latestVersions == nil {
		s.localRT.latestVersions = map[string]string{}
	}
	for k, v := range found {
		s.localRT.latestVersions[k] = v
	}
	s.localRT.mu.Unlock()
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
	if s.localRT.engineErrs == nil {
		s.localRT.engineErrs = map[string]string{}
	}
	if s.localRT.downloading[engineID] {
		s.localRT.mu.Unlock()
		return s.LocalAgentsState()
	}
	s.localRT.downloading[engineID] = true
	delete(s.localRT.engineErrs, engineID)
	s.localRT.mu.Unlock()

	var tag string
	var err error
	switch engineID {
	case localagent.EngineLlamaCpp:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "llama-cpp"), llamaReleaseAPIURL, exeNames("llama-server"), pickLlamaAsset)
	case localagent.EngineQwen4Fast:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "qwen4-fast"), qwen4FastReleaseAPIURL, exeNames("ninfer-server", "ninfer", "llama-server", "qwen4_fast"), pickQwen4FastAsset)
	case localagent.EngineStrata:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "strata"), strataReleaseAPIURL, exeNames("strata-q4-lite", "strata-server", "strata", "llama-server"), pickStrataAsset)
	case localagent.EngineOllama:
		tag, err = installGitHubEngine(ctx, filepath.Join(s.root, "engines", "ollama"), ollamaReleaseAPIURL, exeNames("ollama"), pickOllamaAsset)
	}

	s.localRT.mu.Lock()
	delete(s.localRT.downloading, engineID)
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
	var release ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return ghRelease{}, fmt.Errorf("некорректный ответ GitHub API: %w", err)
	}
	return release, nil
}

func installGitHubEngine(
	ctx context.Context,
	destDir string,
	apiURL string,
	binNames []string,
	picker func([]ghReleaseAsset, string, string) (string, string),
) (string, error) {
	release, err := fetchGitHubRelease(ctx, apiURL)
	if err != nil {
		return "", err
	}
	assetURL, assetName := picker(release.Assets, runtime.GOOS, runtime.GOARCH)
	if assetURL == "" {
		return "", fmt.Errorf("не найдена готовая сборка для %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return "", err
	}
	dlReq.Header.Set("User-Agent", "Kotel")
	dlClient := &http.Client{Timeout: 10 * time.Minute}
	dlResp, err := dlClient.Do(dlReq)
	if err != nil {
		return "", fmt.Errorf("не удалось скачать %s: %w", assetName, err)
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ошибка скачивания %s: статус %d", assetName, dlResp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return "", err
	}
	tmpArchive, err := os.CreateTemp(filepath.Dir(destDir), "engine-dl-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmpArchive.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmpArchive, dlResp.Body); err != nil {
		tmpArchive.Close()
		return "", fmt.Errorf("ошибка записи архива: %w", err)
	}
	if err := tmpArchive.Close(); err != nil {
		return "", err
	}

	tmpExtract := destDir + ".tmp"
	_ = os.RemoveAll(tmpExtract)
	if err := os.MkdirAll(tmpExtract, 0o755); err != nil {
		return "", err
	}
	if strings.HasSuffix(strings.ToLower(assetName), ".zip") {
		err = extractZip(tmpPath, tmpExtract)
	} else {
		err = extractTarGz(tmpPath, tmpExtract)
	}
	if err != nil {
		_ = os.RemoveAll(tmpExtract)
		return "", fmt.Errorf("не удалось распаковать %s: %w", assetName, err)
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
		patterns = []string{"bin-win-vulkan-x64.zip", "bin-win-cpu-x64.zip"}
	}
	for _, pat := range patterns {
		for _, a := range assets {
			if strings.HasSuffix(strings.ToLower(a.Name), pat) {
				return a.BrowserDownloadURL, a.Name
			}
		}
	}
	return "", ""
}

func pickQwen4FastAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	for _, a := range assets {
		low := strings.ToLower(a.Name)
		if !strings.HasSuffix(low, ".zip") && !strings.HasSuffix(low, ".tar.gz") && !strings.HasSuffix(low, ".tgz") {
			continue
		}
		if goos == "windows" && (strings.Contains(low, "win") || strings.Contains(low, "windows")) {
			return a.BrowserDownloadURL, a.Name
		}
		if goos == "linux" && (strings.Contains(low, "linux") || strings.Contains(low, "ubuntu")) {
			return a.BrowserDownloadURL, a.Name
		}
	}
	return "", ""
}

func pickStrataAsset(assets []ghReleaseAsset, goos, goarch string) (string, string) {
	var patterns [][]string
	switch goos {
	case "darwin":
		if goarch == "arm64" {
			patterns = [][]string{{"strata-q4-lite", "macos-arm64"}, {"strata-control", "macos-arm64"}}
		}
	case "windows":
		patterns = [][]string{
			{"strata-q4-lite", "windows-x86_64", "cuda12"},
			{"strata-q4-lite", "windows-x86_64", "cuda13"},
			{"strata-q4-lite", "windows-x86_64", "sycl"},
			{"strata-q4-lite", "windows"},
		}
	case "linux":
		if goarch == "arm64" {
			patterns = [][]string{{"strata-q4-lite", "linux-aarch64"}}
		} else {
			patterns = [][]string{
				{"strata-q4-lite", "linux-x86_64", "cuda12"},
				{"strata-q4-lite", "linux-x86_64", "cuda13"},
				{"strata-q4-lite", "linux-x86_64", "sycl"},
				{"strata-q4-lite", "linux-x86_64"},
			}
		}
	}
	for _, parts := range patterns {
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
			if ok {
				return a.BrowserDownloadURL, a.Name
			}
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
	cmd := exec.Command(binPath, args...)
	cmd.Dir = filepath.Dir(binPath)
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
	}()

	if err := waitForEngineHealth(ctx, baseURL, proc.done); err != nil {
		_ = stopManagedProc(proc)
		detail := tail.String()
		if detail != "" && len(detail) > 240 {
			detail = detail[len(detail)-240:]
		}
		if detail != "" {
			return nil, fmt.Errorf("модель не запустилась: %w (%s)", err, detail)
		}
		return nil, fmt.Errorf("модель не запустилась: %w", err)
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
	}
	if err := s.store.SetLocalEndpointAutoLoadBlocked(ep.ID, true); err != nil {
		return nil, err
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
	if proc == nil || proc.cmd == nil || proc.cmd.Process == nil {
		return nil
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

func buildEngineArgs(ep localagent.EndpointConfig, port int) []string {
	ctxLen := ep.ContextWindow
	if ctxLen <= 0 {
		ctxLen = 32768
	}
	ngl := "99"
	if ep.MemoryMode == "vram+ram" {
		ngl = "24"
	}
	return []string{
		"-m", ep.ModelPath,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"-c", strconv.Itoa(ctxLen),
		"-ngl", ngl,
		"--jinja",
	}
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

func waitForEngineHealth(ctx context.Context, baseURL string, done <-chan struct{}) error {
	deadline := time.Now().Add(90 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	healthURL := strings.TrimRight(baseURL, "/") + "/health"
	for {
		select {
		case <-done:
			return errors.New("процесс движка завершился до готовности")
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
		case <-done:
			return errors.New("процесс движка завершился до готовности")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
