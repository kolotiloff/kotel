package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/updatefeed"
)

func (s *Supervisor) requestRefusal(id string) string {
	if core.IsPackageUpdate(id) && updateOS == "darwin" && buildinfo.UpdatePublicKey != "" {
		return ""
	}
	if buildinfo.LocalDesktopPreview == "1" && !core.IsPackageUpdate(id) {
		return updateRefusedUnsupported
	}
	// A GitHub request needs a signed distribution with the app bridge.
	// Preview clients stay on their separate paired-package channel.
	if updateOS == "darwin" && buildinfo.UpdatePublicKey != "" && buildinfo.Current().Build > 0 {
		return ""
	}
	return s.updateHardRefusal()
}

func (s *Supervisor) updateProgram(id string) string {
	if updateOS == "darwin" {
		return "Sparkle"
	}
	if core.IsPackageUpdate(id) {
		if buildinfo.LocalDesktopPreview == "1" {
			home, err := platform.DefaultRoot()
			if err != nil || updateOS != "windows" {
				return ""
			}
			p := filepath.Join(filepath.Dir(home), "KotelTest", "Paired", "kotel.exe")
			if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
				return p
			}
			return ""
		}
	}
	return ProgramPath(s.root)
}

func (s *Supervisor) preparePackage(r core.NetUpdateRequest, job *RemoteUpdate) error {
	digest, err := s.store.PackageDigest(r)
	if err != nil {
		return err
	}
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return err
	}
	m, err := c.Activate(digest, buildinfo.Current().Build)
	if err != nil {
		return err
	}
	job.Version, job.Build, job.Digest, job.Revision = m.Version, m.Build, digest, m.Revision
	return nil
}

// A paired update can only install the version bound to its local marker.
func PackageJob(root string, key RemoteUpdate) (RemoteUpdate, error) {
	job, ok := readUpdateFile(filepath.Join(root, remoteUpdateMarker))
	if !ok || job.Broker == "" || job.Broker != key.Broker || job.Peer != key.Peer || job.ID != key.ID || job.Digest == "" {
		return RemoteUpdate{}, errors.New("нет подтверждения пакета для этого запроса")
	}
	return job, nil
}

func installedPackage(job RemoteUpdate) bool {
	info := buildinfo.Current()
	return job.Build > 0 && job.Build == info.Build && job.Version == info.Version && job.Revision == info.Revision
}

// A new app may find the previous background client after Sparkle relaunches.
// A normal app launch or opening an arbitrary preview never triggers a restart.
func RelaunchedPackage(root string) bool {
	job, ok := readUpdateFile(filepath.Join(root, remoteUpdateMarker))
	return ok && job.Digest != "" && installedPackage(job)
}

func (s *Supervisor) startInstallation(program string, job RemoteUpdate) error {
	if updateOS != "darwin" {
		return s.startUpdate(program, job)
	}
	if !core.IsPackageUpdate(job.ID) {
		return s.beginMacDownload(job)
	}
	return signalMacInstall(job)
}

func signalMacInstall(job RemoteUpdate) error {
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return err
	}
	// A local signal names only the archive to select in the verified feed.
	// No peer address or local file path reaches the app.
	raw, err := json.Marshal(struct {
		ID     string `json:"id"`
		Digest string `json:"digest"`
		Until  int64  `json:"until"`
	}{job.ID, job.Digest, time.Now().Add(90 * time.Second).Unix()})
	if err != nil {
		return err
	}
	return writePrivate(filepath.Join(c.Directory, "paired-install.json"), raw)
}

// Download on the target without blocking broker traffic. Only the network
// loop can replace the request marker and hand the verified digest to the app.
func (s *Supervisor) beginMacDownload(job RemoteUpdate) error {
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return err
	}
	info := buildinfo.Current()
	ready := make(chan RemoteUpdate, 1)
	s.macDownload = ready
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(s.ctx, time.Hour)
		defer cancel()
		ready <- downloadMacRelease(ctx, c, info, job)
		select {
		case s.networkWake <- struct{}{}:
		default:
		}
	}()
	return nil
}

func downloadMacRelease(ctx context.Context, c updatefeed.Channel, info buildinfo.Info, job RemoteUpdate) RemoteUpdate {
	result, err := c.SyncGitHub(ctx, info.Build)
	if err != nil {
		job.State, job.Text = core.UpdateFailed, "Не удалось скачать или проверить подписанное обновление с GitHub на этом Mac."
		var limit updatefeed.RateLimitError
		if errors.As(err, &limit) {
			job.Text = "GitHub временно ограничил проверки обновлений. Попробуйте позже."
		} else if errors.Is(err, updatefeed.ErrDownloadBusy) {
			job.Text = "На этом Mac уже загружается обновление. Дождитесь окончания загрузки."
		}
		return job
	}
	if result.State == "no_release" {
		job.State, job.Text = core.UpdateFailed, "На GitHub нет подходящего выпуска для этого Mac."
		return job
	}
	if result.Build <= info.Build {
		job.State, job.Version, job.Text = core.UpdateDone, info.Version, "Установлена последняя версия."
		return job
	}
	m, err := c.Load()
	if err != nil || m.Build != result.Build || m.Version != result.Version {
		job.State, job.Text = core.UpdateFailed, "Не удалось подтвердить версию загруженного обновления."
		return job
	}
	job.Version, job.Build, job.Revision, job.Digest = m.Version, m.Build, m.Revision, m.SHA256
	return job
}

func (s *Supervisor) finishMacDownload(marker string, job RemoteUpdate) string {
	if s.macDownload == nil {
		job.State, job.Text = core.UpdateFailed, "Загрузка на Mac прервалась. Запросите обновление ещё раз."
	} else {
		select {
		case result := <-s.macDownload:
			s.macDownload = nil
			if result.ID != job.ID || result.Broker != job.Broker || result.Peer != job.Peer {
				job.State, job.Text = core.UpdateFailed, "Запрос обновления изменился."
			} else {
				job = result
			}
		default:
			return ""
		}
	}
	if job.State == "" {
		raw, _ := json.Marshal(job)
		if err := writePrivate(marker, raw); err != nil {
			return err.Error()
		}
		if err := signalMacInstall(job); err == nil {
			return ""
		}
		job.State, job.Version, job.Text = core.UpdateFailed, "", "Не удалось передать обновление приложению на Mac."
	}
	if err := FinishRemoteUpdate(s.root, job); err != nil {
		return err.Error()
	}
	return s.sendUpdateResult()
}

func (s *Supervisor) macPackageFailed(job RemoteUpdate) bool {
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(c.Directory, "paired-failed"))
	return err == nil && string(raw) == job.ID
}
