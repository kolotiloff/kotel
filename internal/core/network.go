package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	brokerapi "github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
	"github.com/kolotiloff/agent-messenger/internal/datasize"
)

// Tasks between computers (T-037, D-041). The computer whose coordinator
// starts a task (the origin) keeps a remote task: it has no runs of its own,
// only the state the executing computer reports. The executing computer
// keeps an ordinary task of its own (a mirror) that runs exactly like a local
// one. Messages travel through the broker's mailbox:
//
//	origin → executor   start, answer, cancel
//	executor → origin   accepted, refused, event, answer_refused
//
// Every message is written to net_outbox in the same transaction as the
// change it reports, so a change and its message are never separated. The
// supervisor sends the outbox in order; sending the same message again after
// a lost answer is a delivery retry, deduplicated by the broker and by the
// receiver (net_applied). It never starts, answers or cancels anything a
// second time. A message the broker refuses because the other computer left
// the network fails a start (it certainly never ran there) and blocks a task
// whose answer or cancel was not delivered (what happens there is unknown).
//
// The executing computer runs another computer's task only if its owner
// turned this on (Q-014, off by default), the project exists there with a
// folder, and the agent is set up.
const networkSchema = `
CREATE TABLE IF NOT EXISTS net_outbox (
 seq INTEGER PRIMARY KEY AUTOINCREMENT,
 broker TEXT NOT NULL,
 recipient TEXT NOT NULL,
 op_id TEXT NOT NULL UNIQUE,
 kind TEXT NOT NULL,
 task_id TEXT NOT NULL,
 body TEXT NOT NULL,
 created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS net_applied (
 broker TEXT NOT NULL,
 sender TEXT NOT NULL,
 op_id TEXT NOT NULL,
 applied_at TEXT NOT NULL,
 PRIMARY KEY (broker, sender, op_id)
);
CREATE INDEX IF NOT EXISTS net_applied_op ON net_applied(op_id);
CREATE TABLE IF NOT EXISTS net_peers (
 peer TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 host INTEGER NOT NULL,
 age INTEGER NOT NULL,
 agents TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
`

// PeerFresh is how old, in seconds, a computer's last report may be for it
// to count as online.
const PeerFresh = 45

// NetAgent is one agent of another computer, as it reported it.
type NetAgent struct {
	Agent          string      `json:"agent"`
	Running        int         `json:"running"`
	Waiting        int         `json:"waiting_owner"`
	Models         []string    `json:"models,omitempty"`
	Limit          *AgentLimit `json:"limit,omitempty"`
	SplitWorkspace bool        `json:"split_workspace,omitempty"`
	Authenticated  bool        `json:"authenticated,omitempty"`
}

// NetPeer is another computer of this computer's network.
type NetPeer struct {
	ID   string
	Name string
	Host bool
	Age  int // seconds since its last report; -1 if it never reported
	// ContactAge is seconds since authenticated server contact, when known.
	ContactAge *int
	Agents     []NetAgent
	// Ready is what the computer reported about taking tasks (T-070); nil
	// when it did not (an older version).
	Ready *NetReady
	// Usage is what the tasks that ran on it spent, by day and agent
	// (T-076); nil when it did not report it (an older version).
	Usage []UsageDayAgent
	// Reconnecting: the computer was in the network a moment ago and has
	// not reported since this computer or the server restarted (T-092). A
	// task for it waits in the server's mailbox until it is back.
	Reconnecting bool
	// Version is the program version the computer reported (T-078); empty
	// for an older version.
	Version string
	// UpdatePending: the computer is waiting to install a Messenger update
	// and takes no new tasks (T-155). False when it did not say.
	UpdatePending   bool
	UpdateRequestID string
	// Computer is the computer's own lasting id (T-132): it stays the same
	// when the computer joins another network, where its peer id is new.
	// Empty for a computer before 0.61.
	Computer string
	// Outbox is what it had not sent at its last report (T-150); nil for a
	// computer before 0.67.
	Outbox *NetOutbox
	// Workers is what it ran for other computers (T-149); nil for a
	// computer before 0.67.
	Workers *NetWorkers
}

// reconnectGrace is how long a computer that left the server's list stays
// listed as reconnecting.
const reconnectGrace = 15 * time.Minute

// NetReady says whether a computer runs tasks from other computers and for
// which projects it has a folder.
type NetReady struct {
	OpenAI           *brokerapi.OpenAIGrant         `json:"openai,omitempty"`
	APIHarnesses     []string                       `json:"api_harnesses,omitempty"`
	Sand3D           bool                           `json:"sand3d,omitempty"`
	DustSelectors    []string                       `json:"dust_selectors,omitempty"`
	SharedModels     []brokerapi.PresenceLocalModel `json:"shared_models,omitempty"`
	NativeTools      bool                           `json:"native_tools,omitempty"`
	WorkspaceTools   bool                           `json:"workspace_tools,omitempty"`
	Accept           bool                           `json:"accept"`
	Projects         []string                       `json:"projects"`
	LauncherDisabled bool                           `json:"launcher_disabled,omitempty"`
	SharedHistory    bool                           `json:"shared_history,omitempty"`
	SharedReports    bool                           `json:"shared_reports,omitempty"`
}

// NetOutgoing is one message waiting to be sent.
type NetOutgoing struct {
	Seq  int64
	To   string
	OpID string
	Body []byte
	kind string
	task string
	file string
}

// NetIncoming is one message from another computer.
type NetIncoming struct {
	Seq  int64
	From string
	OpID string
	Body []byte
}

// netLink is the other side of a task.
type netLink struct{ broker, peer, task string }

type taskLinks struct {
	remote  *netLink // this computer started it; it runs on remote.peer
	origin  *netLink // another computer started it; it runs here
	byOwner bool
}

func taskLink(tx *sql.Tx, task string) (taskLinks, error) {
	var l taskLinks
	var rb, rp, rt, ob, op, ot sql.NullString
	err := tx.QueryRow(`SELECT remote_broker,remote_peer,remote_task,origin_broker,origin_peer,origin_task,COALESCE(sender_agent,'')=? FROM tasks WHERE id=?`, AudienceOwner, task).Scan(&rb, &rp, &rt, &ob, &op, &ot, &l.byOwner)
	if errors.Is(err, sql.ErrNoRows) {
		return l, fmt.Errorf("%w: unknown task", ErrRejected)
	}
	if err != nil {
		return l, err
	}
	if rp.Valid {
		l.remote = &netLink{rb.String, rp.String, rt.String}
	}
	if op.Valid {
		l.origin = &netLink{ob.String, op.String, ot.String}
	}
	return l, nil
}

// netBody is the content of a message. Task is always the origin's task ID.
type netBody struct {
	APIHarness      string             `json:"api_harness,omitempty"`
	APIComputer     string             `json:"api_computer,omitempty"`
	APIRoute        string             `json:"api_route,omitempty"`
	sand3D          bool               // Derived only from the wire kind, never from a JSON flag.
	AgentComputer   string             `json:"agent_computer,omitempty"`
	Package         *updatePacket      `json:"package,omitempty"`
	SteerNow        bool               `json:"steer_now,omitempty"`
	LocalSteer      bool               `json:"local_steer,omitempty"`
	PreviousVersion string             `json:"previous_version,omitempty"`
	FileChanges     []ReportFileChange `json:"file_changes,omitempty"`

	Attachments      []TaskAttachment `json:"attachments,omitempty"`
	Access           string           `json:"access,omitempty"`
	Kind             string           `json:"kind"`
	Task             string           `json:"task"`
	Project          string           `json:"project,omitempty"`
	Agent            string           `json:"agent,omitempty"`
	NoteComputer     string           `json:"note_computer,omitempty"`
	SenderAgent      string           `json:"sender_agent,omitempty"`
	SenderModel      string           `json:"sender_model,omitempty"`
	Title            string           `json:"title,omitempty"`
	TitleVersion     int64            `json:"title_version,omitempty"`
	ArchiveVersion   int64            `json:"archive_version,omitempty"`
	FinishedAt       string           `json:"finished_at,omitempty"`
	Description      string           `json:"description,omitempty"`
	Text             string           `json:"text,omitempty"`
	Model            string           `json:"model,omitempty"`
	CoordinatorModel bool             `json:"coordinator_model,omitempty"`
	ByOwner          bool             `json:"by_owner,omitempty"`
	Folder           string           `json:"folder,omitempty"`
	Mirror           string           `json:"mirror,omitempty"`
	Reason           string           `json:"reason,omitempty"`
	State            string           `json:"state,omitempty"`
	Detail           string           `json:"detail,omitempty"`
	Audience         string           `json:"audience,omitempty"`
	Event            string           `json:"event,omitempty"`
	Question         string           `json:"question,omitempty"`
	OpID             string           `json:"op_id,omitempty"`
	By               string           `json:"by,omitempty"`
	Failure          string           `json:"failure_reason,omitempty"`
	Reset            string           `json:"failure_reset,omitempty"`
	// Rules are the starting computer's worker rules (T-050). A computer
	// before preview.38 ignores them.
	Rules string `json:"rules,omitempty"`
	// Usage is the running computer's total for the task (T-058). A
	// computer before it ignores the field.
	Usage *TaskUsage `json:"usage,omitempty"`
	// LiveTokens is a cumulative observation for one attempt, never final usage.
	LiveTokens      *int64          `json:"live_tokens,omitempty"`
	RunOrdinal      int             `json:"run_ordinal,omitempty"`
	ContextSnapshot json.RawMessage `json:"context_snapshot,omitempty"`
	// DurationMS comes from the executing computer's own clock.
	DurationMS *int64 `json:"duration_ms,omitempty"`
	// ActiveDurationMS excludes time between runs. Older peers send only DurationMS.
	ActiveDurationMS *int64 `json:"active_duration_ms,omitempty"`
	RunDurationMS    *int64 `json:"run_duration_ms,omitempty"`
	// Computer is the sender's lasting id (T-132), set on every message, so
	// the receiver finds the tasks it shares with that computer after the
	// network changed. A computer before 0.61 ignores it.
	Computer string `json:"computer,omitempty"`
	// Lock is the task's resource lock (T-072). A computer before it
	// ignores it.
	Lock          string `json:"lock,omitempty"`
	LaunchPending bool   `json:"launch_pending,omitempty"`
	// Lines is how many log lines a log request asks for (T-057).
	Lines     int    `json:"lines,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
}

// netOpID is the broker's rule for an operation id. An id built from
// another computer's task or question id may break it; such an id is
// replaced by a stable hash so one message can never stop the outbox.
var netOpID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,159}$`)

// netRef is what a task or question id from another computer may look like.
var netRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,79}$`)

// remoteEventKinds are the task events another computer may forward; any
// other kind is ignored (audit 2026-11-09).
var remoteEventKinds = map[string]bool{"report": true, "question": true, "failed": true, "blocked": true, "interrupted": true, "cancelled": true, "answered": true, "continued": true, "started": true, "accepted": true, "cancel_refused": true, TaskEventWorkerStillRunning: true, TaskEventWorkerQuiet: true}

func safeNetOp(opID string) string {
	if netOpID.MatchString(opID) {
		return opID
	}
	sum := sha256.Sum256([]byte(opID))
	return "h." + hex.EncodeToString(sum[:20])
}

func enqueueNet(tx *sql.Tx, broker, to, opID, task string, b netBody) error {
	self, err := localComputer(tx)
	if err != nil {
		return err
	}
	return enqueueNetFrom(tx, self, broker, to, opID, task, b)
}

func enqueueNetFrom(tx *sql.Tx, self, broker, to, opID, task string, b netBody) error {
	if strings.HasPrefix(broker, "team:") {
		switch b.Kind {
		case "progress", "image", "ran_model", "output":
			return nil
		}
		if _, ok := teamFrame(b); !ok {
			return fmt.Errorf("%w: эта операция недоступна для командной задачи", ErrRejected)
		}
	}
	opID = safeNetOp(opID)
	b.Computer = self
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if len(b.Attachments) > 0 && len(raw) > brokerapi.MaxMessageBody {
		return fmt.Errorf("%w: the network message exceeds %s", ErrRejected, datasize.MB(brokerapi.MaxMessageBody))
	}
	_, err = tx.Exec(`INSERT INTO net_outbox(broker,recipient,op_id,kind,task_id,body,created_at) VALUES (?,?,?,?,?,?,?) ON CONFLICT(op_id) DO NOTHING`,
		broker, to, opID, b.Kind, task, string(raw), now())
	return err
}

func metaValue(tx interface{ QueryRow(string, ...any) *sql.Row }, key string) (string, error) {
	var v string
	err := tx.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func setMeta(tx *sql.Tx, key, value string) error {
	_, err := tx.Exec(`INSERT INTO meta(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ---- the network and its computers ----

// SetNetwork records the current network and its other computers, so the
// coordinator (a separate process) can list them and start tasks there. An
// empty broker means this computer is in no network.
func (s *Store) SetNetwork(broker, self string, peers []NetPeer) error {
	return s.tx(func(tx *sql.Tx) error {
		// Shared task lists belong to one network (T-047).
		var was string
		if err := tx.QueryRow(`SELECT COALESCE((SELECT value FROM meta WHERE key='net_broker'),'')`).Scan(&was); err != nil {
			return err
		}
		oldSelf, err := metaValue(tx, "net_self")
		if err != nil {
			return err
		}
		if was != broker || broker == "" || oldSelf != self {
			if _, err := tx.Exec(`DELETE FROM meta WHERE key GLOB 'share_workspace_*' OR key GLOB 'share_models_*' OR key GLOB 'team_project_policy:*' OR key='team_inference'`); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM shared_chat_pages; DELETE FROM shared_chat_catalog; DELETE FROM shared_chat_readers`); err != nil {
				return err
			}
			if err := setMeta(tx, taskEditSharedKey, ""); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM net_tasks`); err != nil {
				return err
			}
		}
		if err := setMeta(tx, "net_broker", broker); err != nil {
			return err
		}
		if err := setMeta(tx, "net_self", self); err != nil {
			return err
		}
		// T-146: parked replies go again to computers listed now.
		if broker != "" {
			ids := make([]string, 0, len(peers))
			for _, p := range peers {
				if !p.Reconnecting {
					ids = append(ids, p.ID)
				}
			}
			if err := unparkFor(tx, broker, ids); err != nil {
				return err
			}
		}
		// T-092: a computer of the same network that is missing or has not
		// reported since a restart stays listed as reconnecting for a while,
		// with what it reported before.
		type oldPeer struct {
			p     NetPeer
			since string
		}
		old := map[string]oldPeer{}
		if was == broker && broker != "" {
			list, err := netPeers(tx)
			if err != nil {
				return err
			}
			for _, p := range list {
				var since string
				if err := tx.QueryRow(`SELECT missing_since FROM net_peers WHERE peer=?`, p.ID).Scan(&since); err != nil {
					return err
				}
				old[p.ID] = oldPeer{p, since}
			}
		}
		if _, err := tx.Exec(`DELETE FROM net_peers`); err != nil {
			return err
		}
		at := now()
		cutoff := time.Now().UTC().Add(-reconnectGrace).Format(time.RFC3339Nano)
		listed := map[string]bool{}
		for i := range peers {
			listed[peers[i].ID] = true
		}
		missing := map[string]string{}
		for id, o := range old {
			if listed[id] {
				continue
			}
			if o.since != "" && o.since < cutoff {
				continue
			}
			p := o.p
			p.Reconnecting, p.Age = true, -1
			p.ContactAge = nil
			peers = append(peers, p)
			if o.since == "" {
				missing[id] = at
			} else {
				missing[id] = o.since
			}
		}
		for i := range peers {
			p := &peers[i]
			o, known := old[p.ID]
			if listed[p.ID] && p.Age < 0 && len(p.Agents) == 0 && known && len(o.p.Agents) > 0 {
				if o.since != "" && o.since < cutoff {
					continue
				}
				p.Agents, p.Reconnecting = o.p.Agents, true
				if p.Ready == nil {
					p.Ready = o.p.Ready
				}
				if p.Usage == nil {
					p.Usage = o.p.Usage
				}
				missing[p.ID] = o.since
				if o.since == "" {
					missing[p.ID] = at
				}
			}
		}
		for _, p := range peers {
			if p.Agents == nil {
				p.Agents = []NetAgent{}
			}
			raw, _ := json.Marshal(p.Agents)
			ready := ""
			if p.Ready != nil {
				r, _ := json.Marshal(p.Ready)
				ready = string(r)
			}
			usage := ""
			if p.Usage != nil {
				u, _ := json.Marshal(p.Usage)
				usage = string(u)
			}
			outbox, workers := "", ""
			if p.Outbox != nil && !p.Reconnecting {
				o, _ := json.Marshal(p.Outbox)
				outbox = string(o)
			}
			if p.Workers != nil && !p.Reconnecting {
				w, _ := json.Marshal(p.Workers)
				workers = string(w)
			}
			request := ""
			if p.UpdatePending && netRef.MatchString(p.UpdateRequestID) {
				request = p.UpdateRequestID
				if previous, ok := old[p.ID]; ok && previous.p.UpdateRequestID == request && !previous.p.UpdatePending {
					// Presence may still contain the queued request that
					// this computer has already confirmed as cancelled.
					p.UpdatePending = false
				}
			}
			if _, err := tx.Exec(`INSERT INTO net_peers(peer,name,host,age,contact_age,agents,ready,usage,updated_at,missing_since,version,computer,outbox,workers,update_pending,update_request_id) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, p.ID, p.Name, boolInt(p.Host), p.Age, p.ContactAge, string(raw), ready, usage, at, missing[p.ID], clip(p.Version, 64), validComputer(p.Computer), outbox, workers, boolInt(p.UpdatePending), request); err != nil {
				return err
			}
		}
		// T-132: tasks shared with a computer follow it into this network.
		if s.split != nil {
			return s.refreshSplitPeers(tx, broker, peers)
		}
		if err := fillComputers(tx, broker, peers); err != nil {
			return err
		}
		for _, p := range peers {
			// Only a computer that reports now: an old entry of the same
			// computer (it joined again) must not take its tasks back.
			if p.Reconnecting || p.Age < 0 || p.Age > PeerFresh || validComputer(p.Computer) == "" {
				continue
			}
			if err := rebindComputer(tx, p.Computer, broker, p.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// NetPeers lists the other computers of the network, with ages counted to
// now.
func (s *Store) NetPeers() ([]NetPeer, error) {
	var out []NetPeer
	err := s.readTx(func(tx *sql.Tx) error {
		var err error
		out, err = netPeers(tx)
		return err
	})
	return out, err
}

func netPeers(tx *sql.Tx) ([]NetPeer, error) {
	return readNetPeers(tx, "ORDER BY host DESC, name, peer")
}

func readNetPeers(tx *sql.Tx, selection string, args ...any) ([]NetPeer, error) {
	rows, err := tx.Query(`SELECT peer,name,host,age,contact_age,agents,ready,usage,updated_at,missing_since!='',version,computer,outbox,workers,update_pending,update_request_id FROM net_peers `+selection, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NetPeer{}
	for rows.Next() {
		var p NetPeer
		var host, pending int
		var agents, ready, usage, at, outbox, workers string
		if err := rows.Scan(&p.ID, &p.Name, &host, &p.Age, &p.ContactAge, &agents, &ready, &usage, &at, &p.Reconnecting, &p.Version, &p.Computer, &outbox, &workers, &pending, &p.UpdateRequestID); err != nil {
			return nil, err
		}
		p.Host, p.UpdatePending = host != 0, pending != 0
		_ = json.Unmarshal([]byte(agents), &p.Agents)
		if ready != "" {
			var r NetReady
			if json.Unmarshal([]byte(ready), &r) == nil {
				p.Ready = &r
			}
		}
		if usage != "" {
			if json.Unmarshal([]byte(usage), &p.Usage) != nil || p.Usage == nil {
				p.Usage = []UsageDayAgent{}
			}
		}
		if outbox != "" {
			var o NetOutbox
			if json.Unmarshal([]byte(outbox), &o) == nil {
				p.Outbox = &o
			}
		}
		if workers != "" {
			var w NetWorkers
			if json.Unmarshal([]byte(workers), &w) == nil {
				p.Workers = &w
			}
		}
		if when, err := time.Parse(time.RFC3339Nano, at); err == nil {
			elapsed := max(0, int(time.Since(when)/time.Second))
			if p.Age >= 0 {
				p.Age += elapsed
			}
			if p.ContactAge != nil {
				*p.ContactAge += elapsed
			}
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := reconcilePeerUpdates(tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func reconcilePeerUpdates(tx *sql.Tx, peers []NetPeer) error {
	if len(peers) == 0 {
		return nil
	}
	updates, err := netUpdates(tx)
	if err != nil {
		return err
	}
	byPeer := make(map[string]NetUpdate, len(updates))
	for _, update := range updates {
		byPeer[update.Computer] = update
	}
	now := time.Now()
	for i := range peers {
		peer := &peers[i]
		pending := peer.UpdatePending
		peer.Version, peer.UpdatePending = byPeer[peer.ID].PeerUpdateState(peer.Version, peer.UpdatePending, peer.UpdateRequestID, peer.Age, now)
		if pending && !peer.UpdatePending {
			peer.UpdateRequestID = ""
		}
	}
	return nil
}

func netPeer(tx *sql.Tx, id string) (NetPeer, bool, error) {
	peers, err := readNetPeers(tx, "WHERE peer=?", id)
	if err != nil {
		return NetPeer{}, false, err
	}
	if len(peers) == 0 {
		return NetPeer{}, false, nil
	}
	return peers[0], true, nil
}

// peerName names another computer for the window; its ID if it is not in
// the current list.
func peerName(tx *sql.Tx, id string) string {
	var name string
	if err := tx.QueryRow(`SELECT name FROM net_peers WHERE peer=?`, id).Scan(&name); err != nil || name == "" {
		return id
	}
	return name
}

// formerComputer names the other computer of a task from an earlier
// network when its name was not kept.
const formerComputer = "компьютер прежней сети"

// currentBroker is the network this computer is in now, or "".
func currentBroker(q interface {
	QueryRow(string, ...any) *sql.Row
}) (string, error) {
	var broker string
	err := q.QueryRow(`SELECT COALESCE((SELECT value FROM meta WHERE key='net_broker'),'')`).Scan(&broker)
	return broker, err
}

// linkComputer gives the window's id and name of a task's other computer.
// A peer id means a computer only within its own network, and «host» names
// whichever computer runs the server, so a task bound to an earlier network
// gets no id and no name here: after the server moved, its old «host» is
// another computer now (owner, 2026-11-24).
func linkComputer(machine *sql.Tx, link netLink) (id, name string, err error) {
	if strings.HasPrefix(link.broker, "team:") {
		peer, err := teamContact(machine, link)
		if peer == nil {
			return link.peer, link.peer, err
		}
		return link.peer, peer.Network + " / " + peer.Name, nil
	}
	broker, err := currentBroker(machine)
	if err != nil || broker == "" || broker != link.broker {
		return "", "", err
	}
	return link.peer, peerName(machine, link.peer), nil
}

// NetAccept reports whether this computer runs tasks that other computers
// of its network start. Paired computers are trusted by default.
func (s *Store) NetAccept() (bool, error) {
	var on bool
	err := s.tx(func(tx *sql.Tx) error {
		v, err := metaValue(tx, "net_accept")
		// On unless the owner turned it off (D-056): every computer of the
		// network joined with the owner's invitation.
		on = v != "0"
		return err
	})
	return on, err
}

// SetNetAccept turns running other computers' tasks on or off. Turning it
// off refuses new tasks only; tasks already accepted continue.
func (s *Store) SetNetAccept(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.tx(func(tx *sql.Tx) error { return setMeta(tx, "net_accept", v) })
}

// NetFullAccess reports whether tasks of other computers may run with the
// agent's «Любые команды» (T-094). On unless the owner turned it off
// (D-109): a computer that has just joined the network works as it is.
func (s *Store) NetFullAccess() (bool, error) {
	var on bool
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		on, err = netFullAccess(tx)
		return err
	})
	return on, err
}

func netFullAccess(tx *sql.Tx) (bool, error) {
	v, err := metaValue(tx, "net_full_access")
	return v != "0", err
}

// SetNetFullAccess turns «Любые команды для задач других компьютеров» on or
// off. It applies to new runs; a run already started keeps what it had.
func (s *Store) SetNetFullAccess(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.tx(func(tx *sql.Tx) error { return setMeta(tx, "net_full_access", v) })
}

// ---- origin side ----

// netModelSettingsSince is the first build that reads a model selection with
// settings, such as claude-opus-5-5[effort=medium] (T-170, T-211).
const netModelSettingsSince = 72

func peerVersionText(version string) string {
	if version == "" {
		return "of an unknown older version"
	}
	return version
}

// usesCoordinatorModels marks the first release that accepts the model
// selected by the coordinator without consulting an executor-side list.
func usesCoordinatorModels(version string) bool {
	return version == "dev" || (buildinfo.IsRelease(version) && peerBuildAtLeast(version, 82))
}

// NetDescribe names a network message for the journal (T-142): its kind,
// event, task and state, never its text, title, rules or folder. A body
// that does not parse is named by its size.
func NetDescribe(body []byte) (desc string, progress bool) {
	var b netBody
	if json.Unmarshal(body, &b) != nil || b.Kind == "" {
		return "message of " + datasize.MB(int64(len(body))), false
	}
	parts := []string{b.Kind}
	if b.Event != "" {
		parts = append(parts, b.Event)
	}
	if netRef.MatchString(b.Task) {
		parts = append(parts, b.Task)
	}
	if b.State != "" {
		parts = append(parts, "state "+clip(b.State, 40))
	}
	if b.Agent != "" {
		parts = append(parts, "agent "+clip(b.Agent, 40))
	}
	if b.Kind == "agent_version" && b.DurationMS != nil && *b.DurationMS >= 0 && *b.DurationMS <= versionTimingLimit.Milliseconds() {
		parts = append(parts, fmt.Sprintf("peer processing %dms", *b.DurationMS))
	}
	if b.Failure != "" {
		parts = append(parts, "reason "+clip(b.Failure, 40))
	}
	// A refusal says why, so the journal of either computer explains it.
	if b.Reason != "" && strings.HasSuffix(b.Kind, "refused") {
		parts = append(parts, "because: "+clip(b.Reason, 300))
	}
	return strings.Join(parts, " "), b.Kind == "progress"
}

// parkedKinds are the replies of the computer that runs another computer's
// task. When their recipient is not in the network, they are parked, not
// dropped (T-146).
var parkedKinds = map[string]bool{"event": true, "accepted": true, "refused": true, "answer_refused": true, "continue_refused": true, "note_refused": true, noteStateResponse: true, sharedNoteStatusKind: true, "output": true, "ran_model": true, "run_usage": true, "rename_task": true, "archive_task": true}

// parkedPrefix marks the broker of a parked message, so it is not sent
// until its recipient is back.
const parkedPrefix = "parked:"

// unparkFor sends the parked messages for peers of broker again.
func unparkFor(tx *sql.Tx, broker string, peers []string) error {
	for _, p := range peers {
		if _, err := tx.Exec(`UPDATE net_outbox SET broker=? WHERE broker=? AND recipient=?`, broker, parkedPrefix+broker, p); err != nil {
			return err
		}
	}
	return nil
}
