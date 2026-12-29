package localagent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// JournalEntry is one append-only record in a local agent session journal.
// Mutating tool calls always write an "intent" entry before execution and a
// "tool_result" entry after execution so a crash mid-command leaves an
// explicit unresolved intent instead of silently re-running side effects.
type JournalEntry struct {
	Kind          string         `json:"kind"` // "message", "intent", "tool_result", "compaction", "step_telemetry"
	Timestamp     string         `json:"ts"`
	Message       *Message       `json:"message,omitempty"`
	Messages      []Message      `json:"messages,omitempty"`
	CallID        string         `json:"call_id,omitempty"`
	Tool          string         `json:"tool,omitempty"`
	Args          string         `json:"args,omitempty"`
	Output        string         `json:"output,omitempty"`
	Err           string         `json:"err,omitempty"`
	StepTelemetry *StepTelemetry `json:"step_telemetry,omitempty"`
}

// UnresolvedIntent describes a mutating tool call that was recorded before
// execution but has no matching completion record (e.g. crash or hard kill).
type UnresolvedIntent struct {
	CallID string
	Tool   string
	Args   string
}

func (u *UnresolvedIntent) Error() string {
	return fmt.Sprintf("previous run stopped mid-execution of %s (call %s); outcome is uncertain and will not be retried automatically", u.Tool, u.CallID)
}

// SessionJournal persists append-only messages and tool execution intents.
type SessionJournal struct {
	path string
}

// OpenJournal creates parent directories if needed and returns a journal bound
// to path. If path is empty, operations are in-memory no-ops (useful in tests).
func OpenJournal(path string) (*SessionJournal, error) {
	if strings.TrimSpace(path) == "" {
		return &SessionJournal{}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return &SessionJournal{path: path}, nil
}

// Keep temporary build logs in the private session directory when the
// worker has one. An in-memory journal uses the OS temporary directory.
func (j *SessionJournal) spillDirectory() string {
	if j == nil || j.path == "" {
		return ""
	}
	return filepath.Dir(j.path)
}

// Load reads existing append-only messages and checks whether any mutating
// tool intent was left unresolved by a previous interrupted run.
func (j *SessionJournal) Load() ([]Message, *UnresolvedIntent, error) {
	msgs, _, pending, err := j.restore()
	return msgs, pending, err
}

const maxJournalRecord = 8 << 20

// Replay the journal once. Compaction replaces messages only. Pending
// mutations and usage from earlier turns still belong to the session.
func (j *SessionJournal) restore() ([]Message, []StepTelemetry, *UnresolvedIntent, error) {
	if j == nil || j.path == "" {
		return nil, nil, nil, nil
	}
	f, err := os.Open(j.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, nil, nil
		}
		return nil, nil, nil, err
	}
	defer f.Close()

	var msgs []Message
	var steps []StepTelemetry
	pending := map[string]*UnresolvedIntent{}
	var pendingOrder []string

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), maxJournalRecord)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var entry JournalEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return msgs, steps, nil, fmt.Errorf("corrupt session journal: %w", err)
		}
		switch entry.Kind {
		case "message":
			if entry.Message != nil {
				msgs = append(msgs, *entry.Message)
			}
		case "intent":
			if entry.CallID != "" {
				pending[entry.CallID] = &UnresolvedIntent{
					CallID: entry.CallID,
					Tool:   entry.Tool,
					Args:   entry.Args,
				}
				pendingOrder = append(pendingOrder, entry.CallID)
			}
		case "tool_result":
			delete(pending, entry.CallID)
		case "step_telemetry":
			if entry.StepTelemetry != nil {
				steps = append(steps, *entry.StepTelemetry)
			}
		case "compaction":
			if len(entry.Messages) > 0 {
				msgs = entry.Messages
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return msgs, steps, nil, err
	}
	for _, id := range pendingOrder {
		if u, ok := pending[id]; ok {
			return msgs, steps, u, nil
		}
	}
	return msgs, steps, nil, nil
}

// AppendMessage records one chat message durably.
func (j *SessionJournal) AppendMessage(msg Message) error {
	return j.append(JournalEntry{
		Kind:    "message",
		Message: &msg,
	})
}

// RecordIntent durably records intent to execute a mutating tool BEFORE it runs.
func (j *SessionJournal) RecordIntent(callID, tool, args string) error {
	return j.append(JournalEntry{
		Kind:   "intent",
		CallID: callID,
		Tool:   tool,
		Args:   args,
	})
}

// RecordResult durably closes a previously recorded tool intent.
func (j *SessionJournal) RecordResult(callID, tool, output, errText string) error {
	return j.append(JournalEntry{
		Kind:   "tool_result",
		CallID: callID,
		Tool:   tool,
		Output: output,
		Err:    errText,
	})
}

// RecordCompaction durably records a compacted message history snapshot so a
// resumed run continues from the compacted prefix instead of overflowing context.
func (j *SessionJournal) RecordCompaction(messages []Message) error {
	return j.append(JournalEntry{Kind: "compaction", Messages: messages})
}

// Adjacent records from a completed inference can share a single sync.
// Tool intents still have a separate durable write before any side effect.
func (j *SessionJournal) append(entries ...JournalEntry) error {
	if j == nil || j.path == "" {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	for _, entry := range entries {
		start := buf.Len()
		entry.Timestamp = ts
		if err := enc.Encode(entry); err != nil {
			return err
		}
		if buf.Len()-start > maxJournalRecord {
			return errors.New("session journal record exceeds the replay limit")
		}
	}
	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
