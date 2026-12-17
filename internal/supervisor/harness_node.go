package supervisor

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Pinned from https://nodejs.org/dist/v24.24.0/SHASUMS256.txt.
// Update these together with localagent.HarnessNodeVersion.
var nodeDigests = map[string]string{
	"darwin-arm64": "a729e07b7a04780eaf657544ab0a6d6c25a64a06f835cbc4caf50d9fe4126e14",
	"darwin-x64":   "584e8ea7a28ae61bd74d550c23883026b6febf7c0def35588a0ff62128875272",
	"linux-arm64":  "b6f6681e3560e4d61ffbcd6686e25640624276f4b6b28015647bbeee0fb9a5a8",
	"linux-x64":    "dde10a3a9dc4b3a942ecd0aef322dd9ed3ad869eebe7988cfba8101efd6ea937",
	"win-arm64":    "e182bd1026a6811c5ef22d8380dcc0bbb78006f752ee911f830f9b418e0da22f",
	"win-x64":      "97cde0e6f2bfc44422cdb37ea507ca06f257b8bd70852ee532d44684e46561fc",
}

// Honor each adapter's Node requirement. Use the verified private runtime
// when the system version is older or cannot be identified.
func compatibleHarnessNode(ctx context.Context, id, node, root string) bool {
	minimum := localagent.HarnessPackages[id].MinimumNode
	if minimum == "" {
		return true
	}
	probe := cliprobe.RunWithTimeout(ctx, node, root, []string{"SystemRoot=" + os.Getenv("SystemRoot")}, []string{"--version"}, 5*time.Second)
	order, known := buildinfo.CompareVersions(strings.TrimSpace(string(probe.Stdout)), minimum)
	return probe.Failure == "" && probe.Exit == 0 && known && order >= 0
}

func harnessNodeTools(ctx context.Context, root, id string, report func(int64, int64, string)) (string, string, error) {
	if node, npm := localagent.PrivateNodeTools(root); node != "" {
		return node, npm, nil
	}
	if node, npm := localagent.NodeTool("node"), localagent.NodeTool("npm"); node != "" && npm != "" && compatibleHarnessNode(ctx, id, node, root) {
		return node, npm, nil
	}
	target := strings.Replace(runtime.GOOS+"-"+runtime.GOARCH, "amd64", "x64", 1)
	target = strings.Replace(target, "windows-", "win-", 1)
	digest := nodeDigests[target]
	if digest == "" {
		return "", "", errors.New("для этой платформы установите Node.js и npm вручную")
	}
	dist := "node-v" + localagent.HarnessNodeVersion + "-" + target
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	url := "https://nodejs.org/dist/v" + localagent.HarnessNodeVersion + "/" + dist + ext
	report(0, 0, "node")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("не удалось загрузить Node.js: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("сервер Node.js вернул HTTP %d", resp.StatusCode)
	}
	reader := &progressReader{r: resp.Body, total: resp.ContentLength, onUpdate: func(n, total int64) { report(n, total, "node") }}
	return stageNodeTools(ctx, root, dist, digest, reader)
}

// Only a complete, verified bundle may become visible to workers. No system
// installer, package lifecycle script or administrator privilege is needed.
func stageNodeTools(ctx context.Context, root, dist, digest string, src io.Reader) (string, string, error) {
	stage, err := os.MkdirTemp(root, ".node-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "archive")
	f, err := os.OpenFile(archive, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", "", err
	}
	sum := sha256.New()
	const maxBytes = 128 << 20
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(src, maxBytes+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return "", "", err
	}
	if n > maxBytes || fmt.Sprintf("%x", sum.Sum(nil)) != digest {
		return "", "", errors.New("архив Node.js не прошёл проверку целостности")
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	include := func(name string) bool {
		rel, ok := strings.CutPrefix(name, dist+"/")
		if !ok || !fs.ValidPath(rel) || strings.ContainsAny(rel, "\\:") {
			return false
		}
		if runtime.GOOS == "windows" {
			return rel == "node.exe" || strings.HasPrefix(rel, "node_modules/npm/")
		}
		return rel == "bin/node" || strings.HasPrefix(rel, "lib/node_modules/npm/")
	}
	extract := extractTarGzFiles
	if runtime.GOOS == "windows" {
		extract = extractZipFiles
	}
	if err := extract(archive, stage, include); err != nil {
		return "", "", fmt.Errorf("не удалось распаковать Node.js: %w", err)
	}
	dest := filepath.Join(root, "node-"+localagent.HarnessNodeVersion+"-"+runtime.GOOS+"-"+runtime.GOARCH)
	bundle := filepath.Join(stage, filepath.Base(dest))
	if err := os.Rename(filepath.Join(stage, dist), bundle); err != nil {
		return "", "", err
	}
	if node, _ := localagent.PrivateNodeTools(stage); node == "" {
		return "", "", errors.New("в архиве нет Node.js или npm")
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if err := os.Rename(bundle, dest); err != nil {
		return "", "", err
	}
	node, npm := localagent.PrivateNodeTools(root)
	return node, npm, nil
}
