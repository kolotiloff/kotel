package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/updatefeed"
)

const (
	packageOffer = "package_offer"
	packagePull  = "package_pull"
	packagePart  = "package_part"
	incomingKey  = "paired_update_in"
)

var packageID = regexp.MustCompile("^upd-p[0-9a-f]{16}$")

func IsPackageUpdate(id string) bool { return packageID.MatchString(id) }

type updatePacket struct {
	versions map[string]string
	Replaces string           `json:"replaces,omitempty"`
	Offer    updatefeed.Offer `json:"offer,omitempty"`
	Digest   string           `json:"digest,omitempty"`
	Offset   int64            `json:"offset,omitempty"`
	Part     []byte           `json:"part,omitempty"`
}
type outgoingPackage struct {
	ID       string
	Digests  []string
	Versions map[string]string
	Offset   int64
}
type incomingPackage struct {
	Broker, Peer, ID, Project, Created, Digest string
	Transfer                                   updatefeed.Transfer
	Ready                                      bool
}

func savePackage(tx *sql.Tx, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return setMeta(tx, key, string(raw))
}
func rememberOffer(tx *sql.Tx, peer, id string, versions map[string]string) error {
	// Keep the existing digest list for transfers across upgrades.
	digests := make([]string, 0, len(versions))
	for digest := range versions {
		digests = append(digests, digest)
	}
	return savePackage(tx, "paired_update_out:"+peer, outgoingPackage{ID: id, Digests: digests, Versions: versions})
}
func (s *Store) RequestPackageUpdate(computer, project string) (string, error) {
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return "", err
	}
	return s.requestPackage(computer, project, c)
}
func (s *Store) requestPackage(computer, project string, c updatefeed.Channel) (string, error) {
	o := c.Offer()
	if len(o) == 0 {
		return "", fmt.Errorf("%w: нет подписанного пакета для отправки", ErrRejected)
	}
	raw, err := json.Marshal(o)
	if err != nil || len(raw) > 240<<10 {
		return "", fmt.Errorf("%w: описание пакетов слишком большое", ErrRejected)
	}
	return s.requestUpdate(computer, project, &updatePacket{Offer: o, versions: o.Versions(c.PublicKey)})
}

// ApplyPackageFrame participates in the same inbox cursor and replay guard
// as task messages. Older clients ignore these kinds. They must never
// interpret a package as a request to download a different version.
func (s *Store) ApplyPackageFrame(broker string, m NetIncoming) (bool, error) {
	if !strings.HasPrefix(m.OpID, "pkg.") && !strings.HasPrefix(m.OpID, "update.upd-p") {
		return false, nil
	}
	b, ok := decodeNetIncoming(m)
	if !ok || !IsPackageUpdate(b.Task) || b.Package == nil || (b.Kind != packageOffer && b.Kind != packagePull && b.Kind != packagePart) {
		return false, nil
	}
	c, err := updatefeed.LocalChannel()
	if err != nil {
		return true, err
	}
	return true, s.applyPackage(broker, m, b, c, buildinfo.Current().Build)
}
func (s *Store) applyPackage(broker string, m NetIncoming, b netBody, c updatefeed.Channel, build int) error {
	return s.tx(func(tx *sql.Tx) error {
		if err := advanceNetCursor(tx, broker, m.Seq); err != nil {
			return err
		}
		apply, err := claimNetDelivery(tx, broker, m)
		if err != nil || !apply {
			return err
		}
		from := netLink{broker: broker, peer: m.From, task: b.Task}
		if b.Kind == packagePull {
			return sendPackageWindow(tx, from, b.Package, c)
		}
		return receivePackage(tx, from, b, c, build)
	})
}

func sendPackageWindow(tx *sql.Tx, from netLink, p *updatePacket, c updatefeed.Channel) error {
	var created string
	err := tx.QueryRow("SELECT created_at FROM net_updates WHERE broker=? AND peer=? AND id=? AND state='waiting'", from.broker, from.peer, from.task).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	key := "paired_update_out:" + from.peer
	raw, err := metaValue(tx, key)
	if err != nil {
		return err
	}
	var out outgoingPackage
	if json.Unmarshal([]byte(raw), &out) != nil || out.ID != from.task || out.Offset != p.Offset || !slices.Contains(out.Digests, p.Digest) || updateStale(created) {
		return nil
	}
	window, err := c.Window(p.Digest, p.Offset)
	if err != nil {
		return applyUpdateReply(tx, from, netBody{State: UpdateFailed, Text: "Пакет недоступен. Подготовьте его заново."})
	}
	for _, part := range window {
		op := fmt.Sprintf("pkg.data.%s.%d", from.task, out.Offset)
		if err := enqueueNet(tx, from.broker, from.peer, op, from.task, netBody{Kind: packagePart, Task: from.task, Package: &updatePacket{Digest: p.Digest, Offset: out.Offset, Part: part}}); err != nil {
			return err
		}
		out.Offset += int64(len(part))
	}
	out.Digests = []string{p.Digest}
	return savePackage(tx, key, out)
}

// Older receivers can report the public release as current even though
// their queued private package was never installed.
func packageReplyMatches(tx *sql.Tx, from netLink, version string) (bool, error) {
	raw, err := metaValue(tx, "paired_update_out:"+from.peer)
	if err != nil {
		return false, err
	}
	var out outgoingPackage
	if json.Unmarshal([]byte(raw), &out) != nil || out.ID != from.task || out.Offset == 0 || len(out.Digests) != 1 {
		return false, nil
	}
	expected := out.Versions[out.Digests[0]]
	return expected != "" && expected == version, nil
}

func receivePackage(tx *sql.Tx, from netLink, b netBody, c updatefeed.Channel, build int) error {
	raw, err := metaValue(tx, incomingKey)
	if err != nil {
		return err
	}
	var in incomingPackage
	_ = json.Unmarshal([]byte(raw), &in)
	send := func(state, text string) error {
		return enqueueNet(tx, from.broker, from.peer, updateReplyOp("update-reply", from.task, state, ""), from.task, netBody{Kind: "update", Task: from.task, State: state, Text: text})
	}
	if b.Kind == packageOffer {
		var busy bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pending_updates UNION ALL SELECT 1 FROM net_update_requests)").Scan(&busy); err != nil {
			return err
		}
		replaces := in.ID != "" && in.ID == b.Package.Replaces && in.ID != from.task && in.Peer == from.peer && in.Broker == from.broker
		if busy || in.ID != "" && !in.Ready && !updateStale(in.Created) && !replaces {
			return send(UpdateRefused, "На компьютере уже идёт обновление")
		}
		t, err := c.Select(b.Package.Offer, build)
		if err != nil {
			return send(UpdateRefused, err.Error())
		}
		in = incomingPackage{Broker: from.broker, Peer: from.peer, ID: from.task, Project: b.Project, Created: now(), Digest: t.Digest(c), Transfer: t}
	} else {
		p := b.Package
		if in.Broker != from.broker || in.Peer != from.peer || in.ID != from.task || in.Ready || in.Digest != p.Digest || in.Transfer.Offset != p.Offset {
			return nil
		}
		if updateStale(in.Created) {
			return send(UpdateFailed, "Истекло время передачи пакета")
		}
		done, err := in.Transfer.Write(c, p.Part)
		if err != nil {
			if err := setMeta(tx, incomingKey, ""); err != nil {
				return err
			}
			return send(UpdateFailed, "Не удалось проверить или сохранить пакет обновления")
		}
		in.Ready = done
	}
	if err := savePackage(tx, incomingKey, in); err != nil {
		return err
	}
	if in.Ready {
		return storeUpdateRequest(tx, from, netBody{Project: in.Project})
	}
	off := in.Transfer.Offset
	if off%(updatefeed.ChunkSize*updatefeed.WindowParts) != 0 {
		return nil
	}
	return enqueueNet(tx, from.broker, from.peer, fmt.Sprintf("pkg.get.%s.%d", from.task, off), from.task, netBody{Kind: packagePull, Task: from.task, Package: &updatePacket{Digest: in.Digest, Offset: off}})
}

// A ready package is pinned to the request across queueing and restarts.
func (s *Store) PackageDigest(r NetUpdateRequest) (string, error) {
	raw, err := metaValue(s.db, incomingKey)
	if err != nil {
		return "", err
	}
	var in incomingPackage
	if json.Unmarshal([]byte(raw), &in) != nil || !in.Ready || in.Peer != r.Peer || in.Broker != r.Broker || in.ID != r.ID || in.Digest == "" {
		return "", errors.New("не найден подтверждённый пакет от этого компьютера")
	}
	return in.Digest, nil
}
