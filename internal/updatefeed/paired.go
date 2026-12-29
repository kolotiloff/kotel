package updatefeed

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// Test distributions have their own compiled key and never write the release feed.
func LocalChannel() (Channel, error) {
	home, err := platform.DefaultRoot()
	if err != nil {
		return Channel{}, err
	}
	folder := "updates"
	if buildinfo.LocalDesktopPreview == "1" {
		folder = "preview-updates"
	}
	return Channel{Directory: filepath.Join(home, folder), PublicKey: buildinfo.UpdatePublicKey}, nil
}

var targets = []string{"darwin-arm64", "darwin-amd64", "windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64"}

func (c Channel) shelf(target string) Channel {
	c.Directory = filepath.Join(c.Directory, "share", target)
	return c
}

// CacheTarget verifies a release for another platform without changing the
// active feed. An empty source downloads the signed assets once on this host.
func (c Channel) CacheTarget(ctx context.Context, target, source string) (SyncResult, error) {
	for _, t := range targets {
		if t != target {
			continue
		}
		goos, arch, _ := strings.Cut(t, "-")
		dest := c.shelf(t)
		if source == "" {
			return dest.syncTarget(ctx, 0, updateHTTPClient(), true, goos, arch)
		}
		name := filepath.Join(source, "update-"+t+".json")
		raw, err := regularRead(name, 32768)
		if err != nil {
			return SyncResult{}, err
		}
		sig, err := regularRead(name+".sig", 256)
		if err != nil {
			return SyncResult{}, err
		}
		m, err := verifyFor(c.PublicKey, raw, sig, goos, arch)
		if err != nil {
			return SyncResult{}, err
		}
		data, err := regularRead(filepath.Join(source, m.SHA256+".zip"), m.Length)
		if err != nil {
			return SyncResult{}, err
		}
		if err = dest.accept(m, signedEnvelope{raw, sig}, data); err != nil {
			return SyncResult{}, err
		}
		return SyncResult{Updated: true, Version: m.Version, Build: m.Build, State: "cached"}, nil
	}
	return SyncResult{}, errors.New("unsupported update target")
}

func (c Channel) accept(m Manifest, e signedEnvelope, data []byte) error {
	sum := sha256.Sum256(data)
	key, err := base64.StdEncoding.DecodeString(c.PublicKey)
	sig, sigErr := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil || sigErr != nil || len(key) != ed25519.PublicKeySize || int64(len(data)) != m.Length || hex.EncodeToString(sum[:]) != m.SHA256 || !ed25519.Verify(key, data, sig) {
		return errors.New("пакет повреждён или подпись неверна")
	}
	if err := os.MkdirAll(c.Directory, 0700); err != nil {
		return err
	}
	lock, err := platform.Acquire(filepath.Join(c.Directory, "download.lock"))
	if err != nil {
		return ErrDownloadBusy
	}
	defer lock.Release()
	cur, err := c.loadFor(m.OS, m.Arch)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if cur.Build > m.Build || cur.Build == m.Build && cur.SHA256 != m.SHA256 {
		return errors.New("уже сохранена более новая или другая сборка")
	}
	return c.publishDownloaded(m, cur.SHA256, e.Manifest, e.Signature, data)
}

// Offer contains signed metadata only. A receiver always selects its own
// platform and verifies both signatures with its own compiled key.
type Offer map[string]signedEnvelope

func (c Channel) candidates(t string) []Channel {
	cells := []Channel{c.shelf(t)}
	if t == runtime.GOOS+"-"+runtime.GOARCH {
		cells = append(cells, c)
	}
	return cells
}

func (c Channel) Offer() Offer {
	offer := Offer{}
	for _, t := range targets {
		goos, arch, _ := strings.Cut(t, "-")
		best := 0
		for _, cell := range c.candidates(t) {
			raw, err := regularRead(filepath.Join(cell.Directory, "current.json"), 46000)
			var e signedEnvelope
			if err != nil || json.Unmarshal(raw, &e) != nil {
				continue
			}
			m, err := verifyFor(c.PublicKey, e.Manifest, e.Signature, goos, arch)
			if err != nil || m.Build <= best {
				continue
			}
			f, err := openRegular(filepath.Join(cell.Directory, m.SHA256+".zip"), m.Length)
			if err != nil {
				continue
			}
			fi, statErr := f.Stat()
			f.Close()
			if statErr == nil && fi.Size() == m.Length {
				offer[t] = e
				best = m.Build
			}
		}
	}
	return offer
}

type Transfer struct {
	Envelope signedEnvelope
	Offset   int64
}

func (c Channel) Select(offer Offer, running int) (Transfer, error) {
	e, ok := offer[runtime.GOOS+"-"+runtime.GOARCH]
	if !ok {
		return Transfer{}, errors.New("у отправителя нет пакета для этой системы")
	}
	t := Transfer{Envelope: e}
	m, err := t.manifest(c)
	if err != nil || running <= 0 {
		return Transfer{}, errors.New("подпись или версия пакета не подходит этому компьютеру")
	}
	if m.Build <= running {
		return Transfer{}, errors.New("на компьютере уже установлена эта или более новая сборка")
	}
	if cur, err := c.Load(); err == nil && (cur.Build > m.Build || cur.Build == m.Build && cur.SHA256 != m.SHA256) {
		return Transfer{}, errors.New("компьютер уже получил более новую или другую сборку")
	}
	return t, nil
}
func (t Transfer) manifest(c Channel) (Manifest, error) {
	return VerifyManifest(c.PublicKey, t.Envelope.Manifest, t.Envelope.Signature)
}

const ChunkSize = 176 << 10
const WindowParts = 12

func (t Transfer) Digest(c Channel) string {
	m, _ := t.manifest(c)
	return m.SHA256
}

// Read only a signed archive advertised by the sender. Never interpret a
// network-supplied string as a file name or address.
func (c Channel) Window(digest string, off int64) ([][]byte, error) {
	for t, e := range c.Offer() {
		goos, arch, _ := strings.Cut(t, "-")
		m, err := verifyFor(c.PublicKey, e.Manifest, e.Signature, goos, arch)
		if err != nil || m.SHA256 != digest || off < 0 || off >= m.Length || off%(WindowParts*ChunkSize) != 0 {
			continue
		}
		for _, cell := range c.candidates(t) {
			f, err := openRegular(filepath.Join(cell.Directory, m.SHA256+".zip"), m.Length)
			if err != nil {
				continue
			}
			defer f.Close()
			var parts [][]byte
			for off < m.Length && len(parts) < WindowParts {
				buf := make([]byte, min(int64(ChunkSize), m.Length-off))
				if _, err = f.ReadAt(buf, off); err != nil {
					return nil, err
				}
				parts = append(parts, buf)
				off += int64(len(buf))
			}
			return parts, nil
		}
	}
	return nil, errors.New("отправитель больше не хранит выбранный пакет")
}

// The inbox owns one partial archive. An interrupted transaction may write
// the same offset again. Activation is separate and only occurs when idle.
func (t *Transfer) Write(c Channel, data []byte) (bool, error) {
	m, err := t.manifest(c)
	if err != nil || t.Offset < 0 || t.Offset >= m.Length || int64(len(data)) != min(int64(ChunkSize), m.Length-t.Offset) {
		return false, errors.New("неверный фрагмент обновления")
	}
	if err = os.MkdirAll(c.Directory, 0700); err != nil {
		return false, err
	}
	path := filepath.Join(c.Directory, "paired.partial")
	flags := os.O_WRONLY
	if t.Offset == 0 {
		if err = os.Remove(path); err != nil && !os.IsNotExist(err) {
			return false, err
		}
		flags |= os.O_CREATE | os.O_EXCL
	} else if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() < t.Offset {
		return false, errors.New("передача пакета прервалась")
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return false, err
	}
	_, err = f.WriteAt(data, t.Offset)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return false, errors.New("не удалось записать пакет обновления")
	}
	t.Offset += int64(len(data))
	if t.Offset < m.Length {
		return false, nil
	}
	raw, err := regularRead(path, m.Length)
	if err != nil {
		return false, err
	}
	if err = c.shelf(m.OS+"-"+m.Arch).accept(m, t.Envelope, raw); err != nil {
		return false, err
	}
	return true, nil
}

// Activate copies the exact received package to the normal updater's feed.
// It never performs discovery or a fallback download.
func (c Channel) Activate(digest string, running int) (Manifest, error) {
	src := c.shelf(runtime.GOOS + "-" + runtime.GOARCH)
	raw, err := regularRead(filepath.Join(src.Directory, "current.json"), 46000)
	var e signedEnvelope
	if err != nil || json.Unmarshal(raw, &e) != nil {
		return Manifest{}, errors.New("полученный пакет недоступен")
	}
	m, err := VerifyManifest(c.PublicKey, e.Manifest, e.Signature)
	if err != nil || m.SHA256 != digest || m.Build <= running {
		return Manifest{}, errors.New("полученная сборка устарела или была заменена")
	}
	data, err := regularRead(filepath.Join(src.Directory, m.SHA256+".zip"), m.Length)
	if err != nil {
		return Manifest{}, err
	}
	return m, c.accept(m, e, data)
}

// Versions binds each verified archive digest to the version offered.
func (o Offer) Versions(key string) map[string]string {
	out := make(map[string]string)
	for _, target := range targets {
		if e, ok := o[target]; ok {
			goos, arch, _ := strings.Cut(target, "-")
			if m, err := verifyFor(key, e.Manifest, e.Signature, goos, arch); err == nil {
				out[m.SHA256] = m.Version
			}
		}
	}
	return out
}

// LatestPackageVersion returns the newest verified candidate. The receiving
// client selects its own platform and checks the signed build before transfer.
func LatestPackageVersion(versions map[string]string) string {
	var latest string
	for _, version := range versions {
		if latest == "" || buildinfo.Older(latest, version) {
			latest = version
		}
	}
	return latest
}
