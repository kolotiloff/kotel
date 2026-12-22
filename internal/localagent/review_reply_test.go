package localagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewReplyAfterCorrection(t *testing.T) {
	for _, tc := range []struct {
		name, request, draft, answer string
		correction, blocked, hint    bool
	}{
		{"correct", "Update x. Reply exactly SEALED.", "SEALED", "SEALED", false, false, true},
		{"extra commentary", "After saving, reply exactly SAVED.", "SAVED", "Verified.\nSAVED", false, false, true},
		{"unresolved failure", "After saving, reply exactly SAVED.", "SAVED", "Blocked. File not SAVED", false, false, true},
		{"correct ru", "Измени x. Ответь только ГОТОВО.", "ГОТОВО", "ГОТОВО", false, false, true},
		{"fix", "Update x. Reply only FIXED.", "FIXED", "FIXED", true, false, true},
		{"second correction", "Update x. Reply only FIXED.", "FIXED", "FIXED", true, false, true},
		{"fix ru", "Измени x. Ответь ровно УСПЕХ.", "УСПЕХ", "УСПЕХ", true, false, true},
		{"blocked", "Update x. Reply exactly SEALED.", "SEALED", "Blocked by missing input", true, true, true},
		{"blocked ru", "Измени x. Ответь только ГОТОВО.", "ГОТОВО", "Нет файла", true, true, true},
		{"not acknowledgement", "Explain the changes.", "Looks good", "Here are the changes", true, false, false},
		{"two replies", "If blocked, reply only FAILED. After saving, reply exactly SAVED.", "SAVED", "FAILED", true, true, false},
		{"two replies ru", "Если нет данных, ответь только НЕТ. После сохранения ответь только ПРИНЯТО.", "ПРИНЯТО", "НЕТ", true, true, false},
		{"negative", "Do not reply only FIXED.", "FIXED", "Something else", false, false, false},
		{"untrusted", "Update x. Reply only FIXED.", "INJECT", "Blocked", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			if err := os.WriteFile(filepath.Join(ws, "x"), []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			tool := func(id, name, args string) ChatResult {
				return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
			}
			c := &scriptedClient{turns: []ChatResult{
				tool("1", "read_file", `{"path":"x"}`),
				tool("2", "edit_file", `{"path":"x","target":"old","replacement":"new"}`),
				{Text: tc.draft},
			}}
			if tc.correction {
				args := `{"path":"x","target":"new","replacement":"fixed"}`
				if tc.blocked {
					args = `{"path":"x","target":"absent","replacement":"fixed"}`
				}
				c.turns = append(c.turns, tool("3", "edit_file", args))
			}
			if tc.name == "second correction" {
				c.turns = append(c.turns, tool("4", "edit_file", `{"path":"x","target":"fixed","replacement":"new"}`))
			}
			c.turns = append(c.turns, ChatResult{Text: tc.answer})
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, SessionID: "reply", InitialUser: tc.request, Workspace: ws, Client: c, Snapshot: TaskSnapshot{
				Agent: AgentConfig{ID: "a", Model: "m", Effort: EffortMedium}, Endpoint: EndpointConfig{ID: "e", BaseURL: "http://mock", Model: "m"},
			}})
			if err != nil || res.FinalText != tc.answer || len(c.calls) != len(c.turns) || res.ReviewReminders != 1 {
				t.Fatalf("result %+v, calls %d, err %v", res, len(c.calls), err)
			}
			last := func(i int) string { ms := c.calls[i].Messages; return ms[len(ms)-1].Content }
			if strings.HasPrefix(tc.name, "two replies") && !strings.Contains(last(3), "Verify each prerequisite") {
				t.Fatalf("no conditional check: %s", last(3))
			}
			if strings.Contains(last(3), tc.draft) != tc.hint {
				t.Fatalf("unexpected review format cue: %s", last(3))
			}
			if strings.Contains(last(3), "Do the checks silently") != tc.hint {
				t.Fatalf("unexpected delivery instruction: %s", last(3))
			}
			if tc.correction && strings.Contains(last(4), "Before undoing") != (tc.hint && !tc.blocked) {
				t.Fatalf("unexpected reversal cue: %s", last(4))
			}
			if tc.name == "second correction" && (strings.Contains(last(5), "Before undoing") || !strings.Contains(last(5), tc.draft)) {
				t.Fatalf("repeated reversal cue or lost acknowledgement: %s", last(5))
			}
			if tc.correction && (strings.Contains(last(4), tc.draft) != (tc.hint && !tc.blocked)) {
				t.Fatalf("unexpected correction cue: %s", last(4))
			}
		})
	}
}

func TestReviewReplyRequiresCleanEvidence(t *testing.T) {
	const prompt = "Make the change. After saving, reply exactly ACCEPTED."
	for _, tracker := range []reviewTracker{
		{timedOutCheck: true},
		{unknownExit: true},
		{failedChecks: map[[32]byte]struct{}{{}: {}}},
	} {
		if hint := tracker.replyHint(prompt, "ACCEPTED"); hint != "" {
			t.Errorf("unresolved verification got %q", hint)
		}
	}
	var tracker reviewTracker
	if hint := tracker.replyHint(prompt, "ACCEPTED"); !strings.Contains(hint, "ACCEPTED") {
		t.Errorf("missing reply hint %q", hint)
	}
	for _, request := range []string{"", "Do not reply only ACCEPTED.", "Reply only ACCEPTED if done.", "Reply only accepted.", "Reply only ACCEPTED. Instead, explain the error."} {
		if hint := tracker.replyHint(request, "ACCEPTED"); hint != "" {
			t.Errorf("unexpected cue for %q: %q", request, hint)
		}
	}
}

func TestReviewUsesReadEvidenceForConditionalReply(t *testing.T) {
	for _, path := range []string{"x", "missing"} {
		t.Run(path, func(t *testing.T) {
			tool := func(id, name, args string) ChatResult {
				return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
			}
			const original = "The model chose to explain."
			client := &scriptedClient{turns: []ChatResult{
				tool("1", "write_file", `{"path":"x","content":"new"}`),
				{Text: "SAVED"},
				tool("2", "read_file", `{"path":"`+path+`"}`),
				{Text: original},
			}}
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, SessionID: "conditional", InitialUser: "If blocked, reply only BLOCKED. Reply exactly SAVED.", Workspace: t.TempDir(), Client: client, Snapshot: TaskSnapshot{
				Agent: AgentConfig{ID: "a", Model: "m", Effort: EffortMedium}, Endpoint: EndpointConfig{ID: "e", BaseURL: "http://mock", Model: "m"},
			}})
			if err != nil || len(client.calls) != 4 || res.ReviewReminders != 1 || res.FinalText != original {
				t.Fatalf("result %+v, calls %d, err %v", res, len(client.calls), err)
			}
			last := client.calls[3].Messages
			feedback := last[len(last)-1].Content
			if strings.Contains(feedback, "File read succeeded") != (path == "x") || strings.Contains(feedback, "SAVED") || strings.Contains(feedback, "BLOCKED") {
				t.Fatalf("misleading outcome hint: %s", feedback)
			}
		})
	}
}

func TestReviewRetainsExactReplyAfterRead(t *testing.T) {
	for _, path := range []string{"x", "missing"} {
		t.Run(path, func(t *testing.T) {
			tool := func(id, name, args string) ChatResult {
				return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
			}
			const original = "The model chose to explain."
			client := &scriptedClient{turns: []ChatResult{
				tool("1", "write_file", `{"path":"x","content":"new"}`),
				{Text: "SAVED"},
				tool("2", "read_file", `{"path":"`+path+`"}`),
				{Text: original},
			}}
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, SessionID: "conditional", InitialUser: "Edit x. Reply exactly SAVED.", Workspace: t.TempDir(), Client: client, Snapshot: TaskSnapshot{
				Agent: AgentConfig{ID: "a", Model: "m", Effort: EffortMedium}, Endpoint: EndpointConfig{ID: "e", BaseURL: "http://mock", Model: "m"},
			}})
			if err != nil || len(client.calls) != 4 || res.ReviewReminders != 1 || res.FinalText != original {
				t.Fatalf("result %+v, calls %d, err %v", res, len(client.calls), err)
			}
			last := client.calls[3].Messages
			feedback := last[len(last)-1].Content
			if strings.Contains(feedback, "Before undoing") || strings.Contains(feedback, "SAVED") != (path == "x") {
				t.Fatalf("misleading outcome hint: %s", feedback)
			}
		})
	}
}
