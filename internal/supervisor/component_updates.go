package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

type componentVersion struct {
	downloadProgress
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	Latest  string `json:"latest_version,omitempty"`
	State   string `json:"state"`
}

var cursorVersionTag = regexp.MustCompile(`^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[a-f0-9]{7,40}$`)
var cursorRelease = regexp.MustCompile(`https://downloads\.cursor\.com/[a-z]+/([0-9]{4}\.[0-9]{2}\.[0-9]{2}-[a-f0-9]{7,40})/`)
var llamaBuild = regexp.MustCompile(`^b([0-9]{1,9})$`)

func releaseState(current, latest string) string {
	if current == "" || latest == "" {
		return "unknown"
	}
	if current == latest {
		return "current"
	}
	order, known := buildinfo.CompareVersions(current, latest)
	if !known {
		a, b := llamaBuild.FindStringSubmatch(current), llamaBuild.FindStringSubmatch(latest)
		if a != nil && b != nil {
			x, _ := strconv.Atoi(a[1])
			y, _ := strconv.Atoi(b[1])
			order = x - y
		} else if cursorVersionTag.MatchString(current) && cursorVersionTag.MatchString(latest) {
			order = strings.Compare(current[:10], latest[:10])
			if order == 0 {
				return "unknown"
			}
		} else {
			return "unknown"
		}
	}
	if order < 0 {
		return "available"
	}
	if order > 0 {
		return "newer"
	}
	return "current"
}

func latestComponent(ctx context.Context, id string) string {
	if id == "antigravity" {
		rel, err := fetchGitHubRelease(ctx, "https://api.github.com/repos/google-antigravity/antigravity-cli/releases/latest")
		if err == nil && buildinfo.IsStable(strings.TrimPrefix(rel.TagName, "v")) {
			return strings.TrimPrefix(rel.TagName, "v")
		}
		return ""
	}
	url := ""
	switch id {
	case "codex":
		url = "https://registry.npmjs.org/@openai%2fcodex/latest"
	case "claude":
		url = "https://registry.npmjs.org/@anthropic-ai%2fclaude-code/latest"
	case "cursor":
		url = "https://cursor.com/install"
	default:
		h, ok := localagent.HarnessPackages[id]
		if !ok {
			return ""
		}
		url = "https://registry.npmjs.org/" + strings.ReplaceAll(h.Pkg, "/", "%2f") + "/latest"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	data := io.LimitReader(resp.Body, 1<<20)
	if id == "cursor" {
		// Read release metadata only. Never execute the downloaded installer.
		raw, err := io.ReadAll(data)
		if match := cursorRelease.FindSubmatch(raw); err == nil && match != nil {
			return string(match[1])
		}
		return ""
	}
	var body struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(data).Decode(&body) != nil || !buildinfo.IsStable(body.Version) {
		return ""
	}
	return body.Version
}

func (s *Supervisor) checkCLIUpdates(ctx context.Context) []componentVersion {
	list := []componentVersion{{ID: "codex"}, {ID: "claude"}, {ID: "cursor"}, {ID: "antigravity"}}
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		go func(v *componentVersion) {
			defer wg.Done()
			v.State = "unknown"
			path, err := s.installedCLI(v.ID)
			if err != nil {
				return
			}
			if path == "" {
				v.State = "not_installed"
				return
			}
			v.Version = cliVersion(ctx, v.ID, path)
			v.Latest = latestComponent(ctx, v.ID)
			v.State = releaseState(v.Version, v.Latest)
		}(&list[i])
	}
	wg.Wait()
	return list
}

func (s *Supervisor) ComponentAction(ctx context.Context, cmd string, payload json.RawMessage) (any, error) {
	var in struct {
		ID         string `json:"id"`
		Wait       bool   `json:"wait"`
		DownloadID string `json:"download_id"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	switch cmd {
	case "component-cancel":
		return s.localRT.cancelDownload(in.ID, in.DownloadID), nil
	case "cli-check-updates":
		return s.checkCLIUpdates(checkCtx), nil
	case "cli-update":
		id, err := s.store.RequestAgentUpdate("", in.ID)
		if err != nil {
			return nil, err
		}
		s.wakeCLI()
		status, err := s.store.AgentInstallStatus(id)
		// Older clients ignore the wait parameter. Advertise it once so a newer
		// window never spins on immediate replies from an older supervisor.
		return struct {
			core.AgentInstall
			SupportsWait bool `json:"supports_wait"`
		}{status, true}, err
	case "cli-update-status":
		changed := s.windowChangesSignal()
		status, err := s.store.AgentInstallStatus(in.ID)
		if in.Wait && err == nil && status.Update && (status.State == "waiting" || status.State == "running") {
			timer := time.NewTimer(3 * time.Second)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-changed:
			case <-timer.C:
			}
			status, err = s.store.AgentInstallStatus(in.ID)
		}
		if err == nil && status.Update {
			return status, nil
		}
	case "harness-check-updates":
		return s.harnesses(checkCtx), nil
	case "harness-install":
		return s.installHarness(ctx, in.ID)
	}
	return nil, errors.New("неизвестный запрос обновления")
}
