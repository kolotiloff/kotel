package supervisor

import (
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
	return s.updateHardRefusal()
}

func (s *Supervisor) updateProgram(id string) string {
	if core.IsPackageUpdate(id) {
		if updateOS == "darwin" {
			return "Sparkle"
		}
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
	return ok && core.IsPackageUpdate(job.ID) && installedPackage(job)
}

func (s *Supervisor) startInstallation(program string, job RemoteUpdate) error {
	if updateOS != "darwin" || !core.IsPackageUpdate(job.ID) {
		return s.startUpdate(program, job)
	}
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
func (s *Supervisor) macPackageFailed(job RemoteUpdate) bool {
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(c.Directory, "paired-failed"))
	return err == nil && string(raw) == job.ID
}
