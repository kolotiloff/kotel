package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kolotiloff/agent-messenger/internal/broker"
)

// InboxWakes selects queues to check after a durable inbox commit.
// The claim still validates each request and prevents a second execution.
type InboxWakes struct{ Steer, CLI, Version, TaskList, Storage bool }

func CommittedInboxWakes(raw []byte) InboxWakes {
	var body struct {
		Kind     string `json:"kind"`
		SteerNow bool   `json:"steer_now"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return InboxWakes{}
	}
	return InboxWakes{
		Storage:  body.Kind == broker.StorageRefreshWake,
		Steer:    body.Kind == steerNoteRequest || body.Kind == "note" && body.SteerNow,
		CLI:      body.Kind == "agent_install_request" || body.Kind == "agent_update_request",
		Version:  body.Kind == "agent_version_request",
		TaskList: body.Kind == taskEditRequestKind || body.Kind == taskEditResultKind,
	}
}

// NetCursor is the last message applied from the network's broker.
func (s *Store) NetCursor(broker string) (int64, error) {
	var c int64
	err := s.db.QueryRow(`SELECT CAST(value AS INTEGER) FROM meta WHERE key=?`, "net_cursor:"+broker).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return c, err
}

// ApplyNet applies one message in one transaction, together with the cursor
// and the record that it was applied, so a message read twice changes
// nothing the second time. A message that cannot be read or does not fit a
// task of this computer is recorded and ignored.
func (s *Store) ApplyNet(broker string, m NetIncoming) error {
	if s.split != nil {
		return s.applySplitNet(broker, m)
	}
	return s.tx(func(tx *sql.Tx) error {
		if err := advanceNetCursor(tx, broker, m.Seq); err != nil {
			return err
		}
		b, valid := decodeNetIncoming(m)
		from := netLink{broker: broker, peer: m.From, task: b.Task}
		if valid && (b.Kind == taskEditRequestKind || b.Kind == taskEditResultKind) {
			return applyTaskEditDelivery(tx, s, broker, m, b)
		}
		if valid && taskMetadataUpdate(b.Kind) {
			// Match the already bound origin. Its revision guards retries
			// without letting another peer claim its operation ID or route.
			return applyTaskMetadata(tx, from, b)
		}
		apply, err := claimNetDelivery(tx, broker, m)
		if err != nil || !apply {
			return err
		}
		if !valid {
			return nil
		}
		if c := validComputer(b.Computer); c != "" {
			if err := rebindComputer(tx, c, broker, m.From); err != nil {
				return err
			}
		}
		if isProjectResponse(b.Kind) {
			return applyProjectResponseTx(tx, tx, from, b, peerName(tx, m.From))
		}
		if isProjectRequest(b.Kind) {
			return applyProjectRequestTx(tx, tx, from, m, b, s.gone)
		}
		switch b.Kind {
		case "start", chatCoordinatorStartKind:
			if err := applyStart(tx, from, b); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE tasks SET origin_computer=? WHERE origin_broker=? AND origin_peer=? AND origin_task=? AND origin_computer=''`, validComputer(b.Computer), from.broker, from.peer, from.task)
			return err
		case "log_request":
			return applyLogRequest(tx, from, b)
		case "log":
			return applyLogReply(tx, from, b)
		case "agent_version_request":
			return applyAgentVersionRequest(tx, from, b)
		case "agent_version":
			return applyAgentVersionReply(tx, from, b)
		case "agent_install_request", "agent_update_request":
			return applyAgentInstallRequest(tx, from, b)
		case "agent_install", "agent_update":
			return applyAgentInstallReply(tx, from, b)
		case "update_request":
			return applyUpdateRequest(tx, from, b)
		case "update":
			return applyUpdateReply(tx, from, b)
		case "update_cancel_request":
			return applyUpdateCancellation(tx, from, b)
		case "update_cancel_result":
			return applyUpdateCancellationResult(tx, from, b)
		}
		return nil
	})
}

func (s *Store) applySplitNet(broker string, m NetIncoming) error {
	ctx := context.Background()
	body, valid := decodeNetIncoming(m)
	switch {
	case valid && (body.Kind == "start" || body.Kind == chatCoordinatorStartKind):
		return applySplitRemoteStart(ctx, s.db, s.split.open, broker, m)
	case valid && (isProjectRequest(body.Kind) || isProjectResponse(body.Kind)):
		return applySplitProjectMessage(ctx, s.db, s.split.open, broker, m, body, s.gone)
	}
	return s.tx(func(tx *sql.Tx) error {
		if valid && (body.Kind == taskEditRequestKind || body.Kind == taskEditResultKind) {
			if err := applyTaskEditDelivery(tx, s, broker, m, body); err != nil {
				return err
			}
			return advanceNetCursor(tx, broker, m.Seq)
		}
		apply, err := claimNetDelivery(tx, broker, m)
		if err != nil {
			return err
		}
		if apply && valid {
			from := netLink{broker: broker, peer: m.From, task: body.Task}
			switch body.Kind {
			case "log_request":
				err = applyLogRequest(tx, from, body)
			case "log":
				err = applyLogReply(tx, from, body)
			case "agent_version_request":
				err = applyAgentVersionRequest(tx, from, body)
			case "agent_version":
				err = applyAgentVersionReply(tx, from, body)
			case "agent_install_request", "agent_update_request":
				err = applyAgentInstallRequest(tx, from, body)
			case "agent_install", "agent_update":
				err = applyAgentInstallReply(tx, from, body)
			case "update_request":
				err = applyUpdateRequest(tx, from, body)
			case "update":
				err = applyUpdateReply(tx, from, body)
			case "update_cancel_request":
				err = applyUpdateCancellation(tx, from, body)
			case "update_cancel_result":
				err = applyUpdateCancellationResult(tx, from, body)
			}
			if err != nil {
				return err
			}
		}
		return advanceNetCursor(tx, broker, m.Seq)
	})
}

// advanceNetCursor acknowledges a broker sequence after the caller has
// accepted responsibility for applying it. It never moves backwards.
func advanceNetCursor(tx *sql.Tx, broker string, seq int64) error {
	key := "net_cursor:" + broker
	old, err := metaValue(tx, key)
	if err != nil {
		return err
	}
	return setMeta(tx, key, fmt.Sprint(max(seq, atoi64(old))))
}

// claimNetDelivery is committed together with the change this message
// causes. The global operation ID also covers a resend after a peer or
// broker changes (T-132).
func claimNetDelivery(tx *sql.Tx, broker string, m NetIncoming) (bool, error) {
	var seen bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM net_applied WHERE op_id=?)`, m.OpID).Scan(&seen); err != nil {
		return false, err
	}
	res, err := tx.Exec(`INSERT INTO net_applied(broker,sender,op_id,applied_at) VALUES (?,?,?,?) ON CONFLICT DO NOTHING`, broker, m.From, m.OpID, now())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n != 0 && !seen, err
}

// Incompatible executors must not reinterpret the task after a downgrade.
const peerAPIStartKind = "start_peer_openai_api"
const openAIStartKind = "start_openai_api"
const sand3DStartKind = "start_sand3d"

func decodeNetIncoming(m NetIncoming) (netBody, bool) {
	var b netBody
	// Claim and acknowledge retired usage frames without applying a task change.
	// Ignore IDs that cannot travel back in a reply.
	valid := json.Unmarshal(m.Body, &b) == nil && b.Kind != "run_usage" && netRef.MatchString(b.Task) &&
		(b.Question == "" || netRef.MatchString(b.Question))
	if (b.Kind == peerAPIStartKind) != (b.APIComputer != "") || b.APIComputer != "" && !netRef.MatchString(b.APIComputer) {
		return b, false
	}
	if b.Kind == openAIStartKind || b.Kind == peerAPIStartKind {
		valid = valid && b.Agent == "codex" && b.AgentComputer == "" && len(b.APIRoute) == 32 && ValidTaskAccess(b.Access) && !isChatCoordinatorRequest(b.Text)
		b.Kind = "start"
	} else if b.APIRoute != "" || b.APIHarness != "" {
		valid = false
	} else if b.Kind == workspaceStartKind {
		valid = valid && netRef.MatchString(b.AgentComputer) && IsAgentCLI(b.Agent) && ValidTaskAccess(b.Access)
		b.Kind = "start"
	} else if b.AgentComputer != "" {
		valid = false
	} else if b.Kind == sand3DStartKind {
		valid = valid && b.Agent == "local" && b.Model != "" && ValidTaskAccess(b.Access) && !isChatCoordinatorRequest(b.Text)
		b.Kind, b.sand3D = "start", true
	} else if b.Kind == "start_with_attachments" {
		valid = valid && len(b.Attachments) > 0 && ValidTaskAccess(b.Access)
		b.Kind = "start"
	} else if len(b.Attachments) > 0 && b.Kind != "note" && b.Kind != "answer" && b.Kind != "continue" && b.Kind != continueWithSettingsKind && b.Kind != chatCoordinatorStartKind {
		valid = false
	}
	if b.Kind == "start_with_access" {
		valid = valid && b.Access != "" && ValidTaskAccess(b.Access)
		b.Kind = "start"
	}
	return b, valid
}

func atoi64(s string) int64 {
	var n int64
	fmt.Sscan(s, &n)
	return n
}

// savepoint runs fn so that a refusal undoes only fn's own writes.
func savepoint(tx *sql.Tx, fn func() error) error {
	if _, err := tx.Exec(`SAVEPOINT net`); err != nil {
		return err
	}
	if err := fn(); err != nil {
		if _, rerr := tx.Exec(`ROLLBACK TO net`); rerr != nil {
			return rerr
		}
		_, _ = tx.Exec(`RELEASE net`)
		return err
	}
	_, err := tx.Exec(`RELEASE net`)
	return err
}
