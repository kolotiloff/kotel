package localagent

import (
	"bufio"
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

// Load reads existing append-only messages and checks whether any mutating
// tool intent was left unresolved by a previous interrupted run.
func (j *SessionJournal) Load() ([]Message, *UnresolvedIntent, error) {
	if j == nil || j.path == "" {
		return nil, nil, nil
	}
	f, err := os.Open(j.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	defer f.Close()

	var msgs []Message
	pending := map[string]*UnresolvedIntent{}
	var pendingOrder []string

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry JournalEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return msgs, nil, fmt.Errorf("corrupt session journal: %w", err)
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
		case "compaction":
			if len(entry.Messages) > 0 {
				msgs = append([]Message(nil), entry.Messages...)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return msgs, nil, err
	}
	for _, id := range pendingOrder {
		if u, ok := pending[id]; ok {
			return msgs, u, nil
		}
	}
	return msgs, nil, nil
}

// AppendMessage records one chat message durably.
func (j *SessionJournal) AppendMessage(msg Message) error {
	return j.append(JournalEntry{
		Kind:      "message",
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Message:   &msg,
	})
}

// RecordIntent durably records intent to execute a mutating tool BEFORE it runs.
func (j *SessionJournal) RecordIntent(callID, tool, args string) error {
	return j.append(JournalEntry{
		Kind:      "intent",
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		CallID:    callID,
		Tool:      tool,
		Args:      args,
	})
}

// RecordResult durably closes a previously recorded tool intent.
func (j *SessionJournal) RecordResult(callID, tool, output, errText string) error {
	return j.append(JournalEntry{
		Kind:      "tool_result",
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		CallID:    callID,
		Tool:      tool,
		Output:    output,
		Err:       errText,
	})
}

// RecordCompaction durably records a compacted message history snapshot so a
// resumed run continues from the compacted prefix instead of overflowing context.
func (j *SessionJournal) RecordCompaction(messages []Message) error {
	copied := append([]Message(nil), messages...)
	return j.append(JournalEntry{
		Kind:      "compaction",
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Messages:  copied,
	})
}

// RecordStepTelemetry durably records one step's telemetry so resumed turns in
// the same session accumulate step history instead of resetting to #1.
func (j *SessionJournal) RecordStepTelemetry(st StepTelemetry) error {
	cp := st
	return j.append(JournalEntry{
		Kind:          "step_telemetry",
		Timestamp:     time.Now().UTC().Format(time.RFC3339Nano),
		StepTelemetry: &cp,
	})
}

// LoadStepTelemetry returns all step telemetry entries recorded by previous
// turns in this session journal.
func (j *SessionJournal) LoadStepTelemetry() ([]StepTelemetry, error) {
	if j == nil || j.path == "" {
		return nil, nil
	}
	f, err := os.Open(j.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []StepTelemetry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry JournalEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.Kind == "step_telemetry" && entry.StepTelemetry != nil {
			out = append(out, *entry.StepTelemetry)
		}
	}
	return out, scanner.Err()
}

func (j *SessionJournal) append(entry JournalEntry) error {
	if j == nil || j.path == "" {
		return nil
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
