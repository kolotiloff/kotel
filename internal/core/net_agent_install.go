package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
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
	AgentName     string   `json:"agent_name"`
	ID            string   `json:"request_id,omitempty"`
	Computer      string   `json:"computer"`
	Agent         string   `json:"agent"`
	State         string   `json:"state"`
	Version       string   `json:"version,omitempty"`
	CLIRegistered bool     `json:"cli_registered,omitempty"`
	Reason        string   `json:"reason,omitempty"`
	SignInSteps   []string `json:"sign_in_steps,omitempty"`
	CheckedAt     string   `json:"checked_at,omitempty"`
}

type AgentInstallRequest struct {
	Broker, Peer, ID, Agent string
}

// AgentSignInSteps returns the explicit local sign-in steps the human owner
// must perform on the target computer after an agent CLI is installed.
// Kotel never automates OAuth, API key entry, or folder trust prompts.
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
	if !TaskProviders[agent] {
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
		id = "install-" + id
		ts := now()
		if local {
			if _, err := tx.Exec(`INSERT INTO net_agent_installs(id,broker,peer,agent,state,created_at) VALUES (?,'','local',?,'waiting',?)`, id, agent, ts); err != nil {
				return err
			}
			_, err = tx.Exec(`INSERT INTO net_agent_install_requests(broker,peer,id,agent,created_at) VALUES ('','local',?,?,?)`, id, agent, ts)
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
		if _, err := tx.Exec(`INSERT INTO net_agent_installs(id,broker,peer,agent,state,created_at) VALUES (?,?,?,?,'waiting',?)`, id, broker, computer, agent, ts); err != nil {
			return err
		}
		return enqueueNet(tx, broker, computer, id, id, netBody{Kind: "agent_install_request", Task: id, Agent: agent})
	})
	return id, err
}

func (s *Store) AgentInstallStatus(id string) (AgentInstall, error) {
	var out AgentInstall
	var peer string
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT id,peer,agent,state,version,reason,checked_at FROM net_agent_installs WHERE id=?`, id).
			Scan(&out.ID, &peer, &out.Agent, &out.State, &out.Version, &out.Reason, &out.CheckedAt)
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
	if out.State == "installed" || out.State == "already_installed" {
		out.CLIRegistered = true
		out.SignInSteps = AgentSignInSteps(out.Agent, out.Computer)
	}
	return out, nil
}

func (s *Store) ClaimAgentInstallRequest(broker string) (AgentInstallRequest, error) {
	var r AgentInstallRequest
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT broker,peer,id,agent FROM net_agent_install_requests
 WHERE (broker='' OR broker=?) AND claimed=0 AND created_at>=? ORDER BY created_at,id LIMIT 1`, broker, versionRequestCutoff(5*time.Minute)).
			Scan(&r.Broker, &r.Peer, &r.ID, &r.Agent)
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
	ts := now()
	return s.tx(func(tx *sql.Tx) error {
		if r.Broker == "" && r.Peer == "local" {
			_, err := tx.Exec(`UPDATE net_agent_installs SET state=?,version=?,reason=?,checked_at=? WHERE id=?`,
				state, version, reason, ts, r.ID)
			return err
		}
		opID := "reply." + r.ID + "." + state
		return enqueueNet(tx, r.Broker, r.Peer, opID, r.ID,
			netBody{Kind: "agent_install", Task: r.ID, Agent: r.Agent, State: state, Text: version, Reason: reason, CheckedAt: ts})
	})
}

func applyAgentInstallRequest(tx *sql.Tx, from netLink, b netBody) error {
	if !TaskProviders[b.Agent] {
		return nil
	}
	if _, err := tx.Exec(`DELETE FROM net_agent_install_requests WHERE created_at<?`, versionRequestCutoff(24*time.Hour)); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO net_agent_install_requests(broker,peer,id,agent,created_at) VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING`,
		from.broker, from.peer, from.task, b.Agent, now())
	return err
}

func applyAgentInstallReply(tx *sql.Tx, from netLink, b netBody) error {
	state := b.State
	switch state {
	case "running", "installed", "already_installed", "failed", "unknown":
	default:
		return nil
	}
	version := b.Text
	if version != "" && !agentVersionValue.MatchString(version) {
		version = ""
	}
	reason := b.Reason
	switch reason {
	case "", "download_failed", "installer_failed", "not_found_after_install", "registration_failed",
		"timeout_or_cancelled", "unsupported_os", "computer_unreachable", "install_in_progress":
	default:
		reason = "installer_failed"
	}
	at, err := time.Parse(time.RFC3339Nano, b.CheckedAt)
	if err != nil || at.IsZero() {
		b.CheckedAt = ""
	}
	// Do not overwrite a terminal state with a late 'running' message.
	if state == "running" {
		_, err = tx.Exec(`UPDATE net_agent_installs SET state='running',checked_at=?
 WHERE broker=? AND peer=? AND id=? AND agent=? AND state='waiting'`,
			b.CheckedAt, from.broker, from.peer, from.task, b.Agent)
		return err
	}
	_, err = tx.Exec(`UPDATE net_agent_installs SET state=?,version=?,reason=?,checked_at=?
 WHERE broker=? AND peer=? AND id=? AND agent=? AND state IN ('waiting','running')`,
		state, version, reason, b.CheckedAt, from.broker, from.peer, from.task, b.Agent)
	return err
}

func agentInstallUndeliverable(tx *sql.Tx, kind, id string) error {
	if kind != "agent_install_request" {
		return nil
	}
	_, err := tx.Exec(`UPDATE net_agent_installs SET state='failed',reason='computer_unreachable' WHERE id=? AND state IN ('waiting','running')`, id)
	return err
}
