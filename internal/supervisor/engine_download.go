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
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

type ghReleaseAsset struct {
	Size               int64  `json:"size"`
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
	assets := []ghReleaseAsset{{Name: assetName, BrowserDownloadURL: assetURL}}
	if companionPicker != nil {
		if u, n := companionPicker(release.Assets, runtime.GOOS, runtime.GOARCH, assetName); u != "" {
			assets = append(assets, ghReleaseAsset{Name: n, BrowserDownloadURL: u})
		}
	}
	var sum, offset int64
	for i := range assets {
		for _, a := range release.Assets {
			if a.BrowserDownloadURL == assets[i].BrowserDownloadURL {
				assets[i].Size = a.Size
				break
			}
		}
		if assets[i].Size <= 0 {
			sum = 0
			break
		}
		sum += assets[i].Size
	}
	for _, asset := range assets {
		var received int64
		report := func(n, total int64, phase string) {
			received = n
			if len(assets) > 1 || total <= 0 {
				total = sum
			}
			if onProgress != nil {
				onProgress(offset+n, total, phase)
			}
		}
		if err := downloadAndExtractAsset(ctx, asset.BrowserDownloadURL, asset.Name, filepath.Dir(destDir), tmpExtract, report); err != nil {
			_ = os.RemoveAll(tmpExtract)
			return "", err
		}
		offset += received
	}
	if onProgress != nil {
		onProgress(offset, sum, "verifying")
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

	if onProgress != nil {
		onProgress(offset, sum, "publishing")
	}
	if err := ctx.Err(); err != nil {
		_ = os.RemoveAll(tmpExtract)
		return "", err
	}
	_ = os.RemoveAll(destDir)
	if err := os.Rename(tmpExtract, destDir); err != nil {
		_ = os.RemoveAll(tmpExtract)
		return "", err
	}
	return release.TagName, nil
}

func extractTarGz(archivePath, destDir string) error {
	return extractTarGzFiles(archivePath, destDir, nil)
}

func extractTarGzFiles(archivePath, destDir string, include func(string) bool) error {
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
		if include != nil && (hdr.Typeflag != tar.TypeReg || !include(hdr.Name)) {
			continue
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
	return extractZipFiles(archivePath, destDir, nil)
}

func extractZipFiles(archivePath, destDir string, include func(string) bool) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range r.File {
		if include != nil && (!f.Mode().IsRegular() || !include(f.Name)) {
			continue
		}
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
