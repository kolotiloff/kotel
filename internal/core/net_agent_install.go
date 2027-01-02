package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/buildinfo"
)

// Agent CLI install requests share the My Network mailbox. Claim an inbound
// request before running the official installer, so an interrupted installation
// is never retried automatically.
const netAgentInstallsSchema = `
CREATE TABLE IF NOT EXISTS net_agent_installs (
 id TEXT PRIMARY KEY,
 broker TEXT NOT NULL,
 peer TEXT NOT NULL,
 agent TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'waiting',
 version TEXT NOT NULL DEFAULT '',
 reason TEXT NOT NULL DEFAULT '',
 checked_at TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS net_agent_install_requests (
 broker TEXT NOT NULL,
 peer TEXT NOT NULL,
 id TEXT NOT NULL,
 agent TEXT NOT NULL,
 claimed INTEGER NOT NULL DEFAULT 0,
 created_at TEXT NOT NULL,
 PRIMARY KEY (broker, peer, id)
);`

type AgentInstall struct {
	Update          bool     `json:"update,omitempty"`
	PreviousVersion string   `json:"previous_version,omitempty"`
	AgentName       string   `json:"agent_name"`
	ID              string   `json:"request_id,omitempty"`
	Computer        string   `json:"computer"`
	Agent           string   `json:"agent"`
	State           string   `json:"state"`
	Stage           string   `json:"stage,omitempty"`
	Version         string   `json:"version,omitempty"`
	CLIRegistered   bool     `json:"cli_registered,omitempty"`
	Reason          string   `json:"reason,omitempty"`
	SignInSteps     []string `json:"sign_in_steps,omitempty"`
	CheckedAt       string   `json:"checked_at,omitempty"`
}

type AgentInstallRequest struct {
	Broker, Peer, ID, Agent string
	Update                  bool
	PreviousVersion         string
}

// AgentSignInSteps is the local fallback for install-only requests.
func AgentSignInSteps(agent, computer string) []string {
	title := adapters.ProviderTitle(agent)
	where := "that computer"
	if strings.TrimSpace(computer) != "" {
		where = fmt.Sprintf("computer %q", computer)
	}
	var cliCmd string
	switch agent {
	case "claude":
		cliCmd = "claude login"
	case "codex":
		cliCmd = "codex login"
	case "cursor":
		cliCmd = "cursor-agent login"
	case "antigravity":
		cliCmd = "agy acp --login"
	default:
		cliCmd = agent + " login"
	}
	return []string{
		fmt.Sprintf("On %s, open Kotel -> Agents -> %s and click Sign in, or run `%s` in a local terminal.", where, title, cliCmd),
		"Complete the interactive sign-in / OAuth flow locally (the coordinator cannot sign in on your behalf).",
		fmt.Sprintf("Open the project folder in %s if prompted to confirm folder trust, then verify readiness in Kotel.", title),
	}
}

func (s *Store) RequestAgentInstall(computer, agent string) (string, error) {
	return s.requestAgentCLI(computer, agent, false)
}

func (s *Store) RequestAgentUpdate(computer, agent string) (string, error) {
	return s.requestAgentCLI(computer, agent, true)
}

func IsAgentCLI(agent string) bool {
	switch agent {
	case "codex", "claude", "cursor", "antigravity":
		return true
	}
	return false
}

func installQueueStage(update bool) string {
	if update {
		return ""
	}
	return "queued"
}

func (s *Store) requestAgentCLI(computer, agent string, update bool) (string, error) {
	if !IsAgentCLI(agent) {
		return "", fmt.Errorf("%w: unsupported agent", ErrRejected)
	}
	self, err := s.ComputerID()
	if err != nil {
		return "", err
	}
	local := computer == "" || computer == self
	var id string
	err = s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM net_agent_installs WHERE created_at<?`, versionRequestCutoff(24*time.Hour)); err != nil {
			return err
		}
		var err error
		id, err = randomID()
		if err != nil {
			return err
		}
		kind := "agent_install_request"
		if update {
			kind = "agent_update_request"
			id = "cli-update-" + id
		} else {
			id = "install-" + id
		}
		// Redelivery or a second click must not launch a second installer.
		requestPeer := computer
		if local {
			requestPeer = "local"
		}
		var pending string
		err = tx.QueryRow(`SELECT id FROM net_agent_installs WHERE is_update=? AND peer=? AND agent=?
 AND broker=CASE WHEN ? THEN '' ELSE (SELECT value FROM meta WHERE key='net_broker') END
 AND state IN ('waiting','running') AND created_at>=? LIMIT 1`, update, requestPeer, agent, local, versionRequestCutoff(10*time.Minute)).Scan(&pending)
		if err == nil {
			id = pending
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		ts := now()
		if local {
			if _, err := tx.Exec(`INSERT INTO net_agent_installs(id,broker,peer,agent,state,created_at,is_update,stage) VALUES (?,'','local',?,'waiting',?,?,?)`, id, agent, ts, update, installQueueStage(update)); err != nil {
				return err
			}
			_, err = tx.Exec(`INSERT INTO net_agent_install_requests(broker,peer,id,agent,created_at,is_update) VALUES ('','local',?,?,?,?)`, id, agent, ts, update)
			return err
		}
		broker, err := metaValue(tx, "net_broker")
		if err != nil {
			return err
		}
		peer, ok, err := netPeer(tx, computer)
		if err != nil {
			return err
		}
		if broker == "" || !ok {
			return fmt.Errorf("%w: select a computer id from list_agents", ErrRejected)
		}
		if peer.Age < 0 || peer.Age > PeerFresh {
			return fmt.Errorf("%w: the other computer is offline", ErrRejected)
		}
		if update && buildinfo.Older(peer.Version, "1.0.38") {
			return fmt.Errorf("%w: update Kotel on this computer first", ErrRejected)
		}
		if _, err := tx.Exec(`INSERT INTO net_agent_installs(id,broker,peer,agent,state,created_at,is_update,stage) VALUES (?,?,?,?,'waiting',?,?,?)`, id, broker, computer, agent, ts, update, installQueueStage(update)); err != nil {
			return err
		}
		body := netBody{Kind: kind, Task: id, Agent: agent, CheckedAt: ts}
		return enqueueNet(tx, broker, computer, id, id, body)
	})
	return id, err
}

func (s *Store) AgentInstallStatus(id string) (AgentInstall, error) {
	var out AgentInstall
	var peer, created string
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT id,peer,agent,state,version,reason,checked_at,is_update,previous_version,created_at,stage FROM net_agent_installs WHERE id=?`, id).
			Scan(&out.ID, &peer, &out.Agent, &out.State, &out.Version, &out.Reason, &out.CheckedAt, &out.Update, &out.PreviousVersion, &created, &out.Stage)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: unknown install request", ErrRejected)
		}
		if err != nil {
			return err
		}
		if peer == "local" {
			out.Computer, _ = metaValue(tx, "computer_name")
		} else {
			out.Computer = peerName(tx, peer)
		}
		out.AgentName = adapters.ProviderTitle(out.Agent)
		return nil
	})
	if err != nil {
		return AgentInstall{}, err
	}
	if !out.Update && out.State == "running" {
		out.Stage = "running"
	}
	if (out.State == "waiting" || out.State == "running") && created < versionRequestCutoff(10*time.Minute) {
		out.State, out.Reason = "unknown", "no_reply"
	}
	if !verifiedCLIResult(out.State, out.PreviousVersion, out.Version) {
		out.State, out.Reason = "unknown", "unverified_update"
	}
	if out.State == "installed" || out.State == "already_installed" {
		if !agentVersionValue.MatchString(out.Version) {
			out.State, out.Reason = "unknown", "version_unavailable"
			return out, nil
		}
		out.CLIRegistered = true
		out.SignInSteps = AgentSignInSteps(out.Agent, out.Computer)
	}
	return out, nil
}

func (s *Store) ClaimAgentInstallRequest(broker string) (AgentInstallRequest, error) {
	var r AgentInstallRequest
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT broker,peer,id,agent,is_update FROM net_agent_install_requests
 WHERE (broker='' OR broker=?) AND claimed=0 AND created_at>=? ORDER BY created_at,id LIMIT 1`, broker, versionRequestCutoff(5*time.Minute)).
			Scan(&r.Broker, &r.Peer, &r.ID, &r.Agent, &r.Update)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE net_agent_install_requests SET claimed=1 WHERE broker=? AND peer=? AND id=?`, r.Broker, r.Peer, r.ID)
		return err
	})
	return r, err
}

func (s *Store) ReplyAgentInstall(r AgentInstallRequest, state, version, reason string) error {
	if (state == "installed" || state == "already_installed") && !agentVersionValue.MatchString(version) {
		state, version, reason = "unknown", "", "version_unavailable"
	}
	ts := now()
	return s.tx(func(tx *sql.Tx) error {
		if r.Broker == "" && r.Peer == "local" {
			_, err := tx.Exec(`UPDATE net_agent_installs SET state=?,version=?,reason=?,checked_at=?,previous_version=?,
 stage=CASE WHEN NOT is_update AND ?='running' THEN 'running' WHEN stage='queued' THEN '' ELSE stage END
 WHERE id=? AND state IN ('waiting','running')`, state, version, reason, ts, r.PreviousVersion, state, r.ID)
			return err
		}
		if !r.Update && (state == "installed" || state == "already_installed") {
			if _, err := tx.Exec("UPDATE net_agent_install_requests SET claimed=2 WHERE broker=? AND peer=? AND id=? AND agent=? AND claimed=1", r.Broker, r.Peer, r.ID, r.Agent); err != nil {
				return err
			}
		}
		kind := "agent_install"
		if r.Update {
			kind = "agent_update"
		}
		return enqueueAgentCLIReply(tx, r.Broker, r.Peer,
			netBody{Kind: kind, PreviousVersion: r.PreviousVersion, Task: r.ID, Agent: r.Agent, State: state, Text: version, Reason: reason, CheckedAt: ts})
	})
}

// Only a successful, recent install for this exact peer can start a login.
// claimed progresses from queued (0) to installing (1), installed (2) and
// consumed (3). No challenge or sign-in data is stored in either queue.
func (s *Store) ClaimInstallLogin(broker, peer, id, agent string) bool {
	r, err := s.db.Exec("UPDATE net_agent_install_requests SET claimed=3 WHERE broker=? AND peer=? AND id=? AND agent=? AND is_update=0 AND claimed=2 AND created_at>=?", broker, peer, id, agent, versionRequestCutoff(10*time.Minute))
	if err != nil {
		return false
	}
	n, err := r.RowsAffected()
	return err == nil && n == 1
}

func enqueueAgentCLIReply(tx *sql.Tx, broker, peer string, body netBody) error {
	return enqueueNet(tx, broker, peer, "reply."+body.Task+"."+body.State, body.Task, body)
}

func applyAgentInstallRequest(tx *sql.Tx, from netLink, b netBody) error {
	update := b.Kind == "agent_update_request"
	if !IsAgentCLI(b.Agent) || (update && !strings.HasPrefix(from.task, "cli-update-")) {
		return nil
	}
	created := now()
	// Older install requests have no timestamp. All new work ages in transit.
	if update || b.CheckedAt != "" {
		sent, err := time.Parse(time.RFC3339Nano, b.CheckedAt)
		if err != nil || time.Since(sent) > 5*time.Minute || time.Until(sent) > time.Minute {
			return nil
		}
		created = sent.UTC().Format(time.RFC3339Nano)
	}
	if _, err := tx.Exec(`DELETE FROM net_agent_install_requests WHERE created_at<?`, versionRequestCutoff(24*time.Hour)); err != nil {
		return err
	}
	res, err := tx.Exec(`INSERT INTO net_agent_install_requests(broker,peer,id,agent,created_at,is_update) VALUES (?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
		from.broker, from.peer, from.task, b.Agent, created, update)
	if err != nil || update {
		return err
	}
	inserted, err := res.RowsAffected()
	if err != nil || inserted == 0 {
		return err
	}
	return enqueueAgentCLIReply(tx, from.broker, from.peer,
		netBody{Kind: "agent_install", Task: from.task, Agent: b.Agent, State: "delivered", CheckedAt: now()})
}

// Apply the same evidence rules to new replies and records from older peers.
func verifiedCLIResult(state, before, after string) bool {
	if state != "updated" && state != "unchanged" {
		return true
	}
	if !agentVersionValue.MatchString(before) || !agentVersionValue.MatchString(after) {
		return false
	}
	if state == "unchanged" {
		return before == after
	}
	order, known := buildinfo.CompareComponentVersions(before, after)
	return known && order < 0
}

func applyAgentInstallReply(tx *sql.Tx, from netLink, b netBody) error {
	state := b.State
	if state == "delivered" {
		if b.Kind != "agent_install" {
			return nil
		}
		_, err := tx.Exec(`UPDATE net_agent_installs SET stage='delivered'
 WHERE NOT is_update AND broker=? AND peer=? AND id=? AND agent=? AND state='waiting' AND stage IN ('','queued','sent')`,
			from.broker, from.peer, from.task, b.Agent)
		return err
	}
	switch state {
	case "running", "failed", "unknown":
	case "updated", "unchanged", "busy", "not_installed":
		if b.Kind != "agent_update" {
			return nil
		}
	case "installed", "already_installed":
		if b.Kind == "agent_update" {
			return nil
		}
	default:
		return nil
	}
	version := b.Text
	if version != "" && !agentVersionValue.MatchString(version) {
		version = ""
	}
	if !agentVersionValue.MatchString(b.PreviousVersion) {
		b.PreviousVersion = ""
	}
	reason := b.Reason
	if !verifiedCLIResult(state, b.PreviousVersion, version) {
		state, reason = "unknown", "unverified_update"
	}
	if (state == "installed" || state == "already_installed") && version == "" {
		state, reason = "unknown", "version_unavailable"
	}
	switch reason {
	case "", "download_failed", "installer_failed", "not_found_after_install", "registration_failed",
		"timeout_or_cancelled", "unsupported_os", "computer_unreachable", "install_in_progress", "agent_busy", "update_failed", "version_unavailable", "unverified_update", "registry_unavailable", "unsupported_version", "no_change":
	default:
		reason = "installer_failed"
	}
	at, err := time.Parse(time.RFC3339Nano, b.CheckedAt)
	if err != nil || at.IsZero() {
		b.CheckedAt = ""
	}
	// Do not overwrite a terminal state with a late 'running' message.
	if state == "running" {
		_, err = tx.Exec(`UPDATE net_agent_installs SET state='running',checked_at=?,previous_version=?,
 stage=CASE WHEN is_update THEN stage ELSE 'running' END
 WHERE is_update=? AND broker=? AND peer=? AND id=? AND agent=? AND state='waiting'`,
			b.CheckedAt, b.PreviousVersion, b.Kind == "agent_update", from.broker, from.peer, from.task, b.Agent)
		return err
	}
	_, err = tx.Exec(`UPDATE net_agent_installs SET state=?,version=?,reason=?,checked_at=?,previous_version=?,
 stage=CASE WHEN NOT is_update AND stage IN ('','queued','sent') THEN 'delivered' ELSE stage END
 WHERE is_update=? AND broker=? AND peer=? AND id=? AND agent=? AND state IN ('waiting','running')`,
		state, version, reason, b.CheckedAt, b.PreviousVersion, b.Kind == "agent_update", from.broker, from.peer, from.task, b.Agent)
	return err
}

func agentInstallUndeliverable(tx *sql.Tx, kind, id string) error {
	if kind != "agent_install_request" && kind != "agent_update_request" {
		return nil
	}
	_, err := tx.Exec(`UPDATE net_agent_installs SET state='failed',reason='computer_unreachable' WHERE id=? AND state IN ('waiting','running')`, id)
	return err
}
