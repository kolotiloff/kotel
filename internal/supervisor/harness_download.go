package supervisor

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
)

type harnessRelease struct {
	Name     string            `json:"name"`
	Version  string            `json:"version"`
	Optional map[string]string `json:"optionalDependencies"`
	Dist     struct {
		Integrity string `json:"integrity"`
	} `json:"dist"`
}

func registryGet(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://registry.npmjs.org/"+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("npm HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func getHarnessRelease(ctx context.Context, pkg, version string) (harnessRelease, error) {
	var rel harnessRelease
	resp, err := registryGet(ctx, strings.ReplaceAll(pkg, "/", "%2f")+"/"+version)
	if err != nil {
		return rel, err
	}
	defer resp.Body.Close()
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel) != nil || rel.Name != pkg || !buildinfo.IsStable(rel.Version) || (version != "latest" && version != rel.Version) || !strings.HasPrefix(rel.Dist.Integrity, "sha512-") {
		return rel, errors.New("не удалось проверить описание пакета npm")
	}
	return rel, nil
}

// Stage the wrapper and its matching native archive, when present. Only fetch
// fixed registry paths. npm handles other dependencies during installation.
func downloadHarness(ctx context.Context, dir string, rel harnessRelease, report func(int64, int64, string)) ([]string, error) {
	releases := []harnessRelease{rel}
	if rel.Name == "opencode-ai" {
		arch := runtime.GOARCH
		if arch == "amd64" {
			arch = "x64"
		}
		pkg := "opencode-" + runtime.GOOS + "-" + arch
		if v := rel.Optional[pkg]; buildinfo.IsStable(v) {
			native, err := getHarnessRelease(ctx, pkg, v)
			if err != nil {
				return nil, err
			}
			releases = append(releases, native)
		}
	}
	const maxSize = int64(1 << 30)
	var total, offset int64
	known := true
	var streams []*http.Response
	for _, r := range releases {
		path := r.Name + "/-/" + filepath.Base(r.Name) + "-" + r.Version + ".tgz"
		resp, err := registryGet(ctx, path)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		streams = append(streams, resp)
		if resp.ContentLength > maxSize {
			return nil, errors.New("слишком большой архив harness")
		}
		if resp.ContentLength <= 0 {
			known = false
		}
		total += resp.ContentLength
	}
	if !known {
		total = 0
	}
	report(0, total, "downloading")
	var paths []string
	for i, resp := range streams {
		path := filepath.Join(dir, fmt.Sprintf("package-%d.tgz", i))
		f, err := os.Create(path)
		if err != nil {
			return nil, err
		}
		hash := sha512.New()
		reader := &progressReader{r: io.LimitReader(resp.Body, maxSize+1), total: total, onUpdate: func(n, total int64) { report(offset+n, total, "downloading") }}
		n, err := io.Copy(io.MultiWriter(f, hash), reader)
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
		offset += n
		report(offset, total, "downloading")
		if n > maxSize || (resp.ContentLength > 0 && n != resp.ContentLength) || "sha512-"+base64.StdEncoding.EncodeToString(hash.Sum(nil)) != releases[i].Dist.Integrity {
			return nil, errors.New("архив harness не прошёл проверку целостности")
		}
		paths = append(paths, path)
	}
	return paths, nil
}
