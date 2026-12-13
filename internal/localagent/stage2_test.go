package localagent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type scriptedClient struct {
	mu    sync.Mutex
	calls []ChatRequest
	turns []ChatResult
}

func (c *scriptedClient) ListModels(ctx context.Context) ([]string, error) {
	return []string{"mock-model"}, nil
}

func (c *scriptedClient) StreamChat(ctx context.Context, req ChatRequest, cb StreamCallbacks) (ChatResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	copied := make([]Message, len(req.Messages))
	copy(copied, req.Messages)
	req.Messages = copied
	c.calls = append(c.calls, req)
	idx := len(c.calls) - 1
	if idx >= len(c.turns) {
		return ChatResult{Text: "DONE", Usage: UsageMetrics{PromptTokens: 100, CompletionTokens: 10}}, nil
	}
	res := c.turns[idx]
	if res.Text != "" && cb.OnTextDelta != nil {
		cb.OnTextDelta(res.Text)
	}
	return res, nil
}

func TestCompactionPreservesPrefixAndPersistsInJournal(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "session.jsonl")
	j, err := OpenJournal(journalPath)
	if err != nil {
		t.Fatalf("OpenJournal: %v", err)
	}

	history := []Message{
		{Role: "system", Content: "fixed system prompt"},
		{Role: "user", Content: "initial task"},
	}
	for i := 0; i < 6; i++ {
		callID := "call_" + string(rune('a'+i))
		history = append(history,
			Message{
				Role: "assistant",
				ToolCalls: []ToolCall{{
					ID:       callID,
					Type:     "function",
					Function: ToolFunction{Name: "read_file", Arguments: `{"path":"main.go"}`},
				}},
			},
			Message{
				Role:       "tool",
				ToolCallID: callID,
				Name:       "read_file",
				Content:    strings.Repeat("line of code\n", 40),
			},
		)
	}
	for _, m := range history {
		if err := j.AppendMessage(m); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}

	if !ShouldCompact(history, 26000, 32768) {
		t.Fatal("expected ShouldCompact to trigger at 26000/32768")
	}

	mock := &scriptedClient{
		turns: []ChatResult{
			{Text: "- Read main.go multiple times\n- Ready to edit"},
		},
	}
	compacted, summary, ok := CompactHistory(context.Background(), mock, "mock-model", history, 4)
	if !ok {
		t.Fatal("expected CompactHistory to compact")
	}
	if !strings.Contains(summary, "Read main.go") {
		t.Fatalf("unexpected summary: %q", summary)
	}
	if compacted[0].Role != "system" || compacted[0].Content != "fixed system prompt" {
		t.Fatalf("system prefix mutated: %+v", compacted[0])
	}
	if compacted[1].Role != "user" || compacted[1].Content != "initial task" {
		t.Fatalf("initial user mutated: %+v", compacted[1])
	}
	if !strings.Contains(compacted[2].Content, "<compacted_history>") {
		t.Fatalf("expected compacted_history block at index 2, got %+v", compacted[2])
	}
	// Ensure no tool message starts the tail without its assistant tool_calls parent.
	if compacted[3].Role == "tool" {
		t.Fatalf("tail split a tool_calls/tool pair: %+v", compacted[3])
	}

	if err := j.RecordCompaction(compacted); err != nil {
		t.Fatalf("RecordCompaction: %v", err)
	}
	if err := j.AppendMessage(Message{Role: "assistant", Content: "after compaction"}); err != nil {
		t.Fatalf("AppendMessage after compaction: %v", err)
	}

	reloaded, unresolved, err := j.Load()
	if err != nil || unresolved != nil {
		t.Fatalf("Load after compaction: err=%v unresolved=%v", err, unresolved)
	}
	if len(reloaded) != len(compacted)+1 {
		t.Fatalf("expected %d reloaded messages, got %d", len(compacted)+1, len(reloaded))
	}
	if reloaded[len(reloaded)-1].Content != "after compaction" {
		t.Fatalf("unexpected trailing message: %+v", reloaded[len(reloaded)-1])
	}
}

func TestSelfReviewGateMediumAndLow(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "app.txt"), []byte("v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Medium effort: reads and edits file, tries to finish without running a check ->
	// harness sends 1 self-review reminder -> agent runs a check -> finishes.
	mockMed := &scriptedClient{
		turns: []ChatResult{
			{
				ToolCalls: []ToolCall{{
					ID:       "c0",
					Type:     "function",
					Function: ToolFunction{Name: "read_file", Arguments: `{"path":"app.txt"}`},
				}},
			},
			{
				ToolCalls: []ToolCall{{
					ID:       "c1",
					Type:     "function",
					Function: ToolFunction{Name: "edit_file", Arguments: `{"path":"app.txt","target":"v1","replacement":"v2"}`},
				}},
			},
			{Text: "Edited app.txt, all done."}, // triggers self-review gate!
			{
				ToolCalls: []ToolCall{{
					ID:       "c2",
					Type:     "function",
					Function: ToolFunction{Name: "run_command", Arguments: `{"command":"cat app.txt"}`},
				}},
			},
			{Text: "Verified app.txt contains v2."},
		},
	}

	res, err := Run(context.Background(), RunOptions{
		SessionID: "rev-med",
		Snapshot: TaskSnapshot{
			Agent:    AgentConfig{ID: "a1", Name: "Dev", Model: "mock-model", Effort: EffortMedium},
			Endpoint: EndpointConfig{ID: "e1", BaseURL: "http://mock", Model: "mock-model"},
		},
		Workspace:   ws,
		InitialUser: "Update app.txt",
		Client:      mockMed,
	})
	if err != nil {
		t.Fatalf("medium run failed: %v", err)
	}
	if !res.Completed {
		t.Fatal("expected medium run to complete")
	}
	if res.ReviewReminders != 1 {
		t.Fatalf("expected 1 self-review reminder in medium mode, got %d", res.ReviewReminders)
	}

	// Low effort: edits file and finishes immediately without a self-review gate.
	mockLow := &scriptedClient{
		turns: []ChatResult{
			{
				ToolCalls: []ToolCall{{
					ID:       "c0",
					Type:     "function",
					Function: ToolFunction{Name: "read_file", Arguments: `{"path":"app.txt"}`},
				}},
			},
			{
				ToolCalls: []ToolCall{{
					ID:       "c1",
					Type:     "function",
					Function: ToolFunction{Name: "edit_file", Arguments: `{"path":"app.txt","target":"v2","replacement":"v3"}`},
				}},
			},
			{Text: "Updated to v3."},
		},
	}
	resLow, err := Run(context.Background(), RunOptions{
		SessionID: "rev-low",
		Snapshot: TaskSnapshot{
			Agent:    AgentConfig{ID: "a2", Name: "Fast", Model: "mock-model", Effort: EffortLow},
			Endpoint: EndpointConfig{ID: "e1", BaseURL: "http://mock", Model: "mock-model"},
		},
		Workspace:   ws,
		InitialUser: "Update app.txt",
		Client:      mockLow,
	})
	if err != nil {
		t.Fatalf("low run failed: %v", err)
	}
	if resLow.ReviewReminders != 0 {
		t.Fatalf("expected 0 self-review reminders in low mode, got %d", resLow.ReviewReminders)
	}
}

func TestBenchmarkEndpointWithMockClient(t *testing.T) {
	mock := &scriptedClient{
		turns: []ChatResult{
			{
				ToolCalls: []ToolCall{{
					ID:       "b1",
					Type:     "function",
					Function: ToolFunction{Name: "read_file", Arguments: `{"path":"sample.txt"}`},
				}},
				Usage: UsageMetrics{PromptTokens: 400, CompletionTokens: 20, TTFTMs: 250, TokensPerSec: 80},
			},
			{
				ToolCalls: []ToolCall{{
					ID:       "b2",
					Type:     "function",
					Function: ToolFunction{Name: "edit_file", Arguments: `{"path":"sample.txt","target":"status=draft","replacement":"status=ready"}`},
				}},
				Usage: UsageMetrics{PromptTokens: 500, CachedTokens: 400, CompletionTokens: 30, TTFTMs: 90, TokensPerSec: 95},
			},
			{
				Text:  "DONE",
				Usage: UsageMetrics{PromptTokens: 550, CachedTokens: 500, CompletionTokens: 5, TTFTMs: 85, TokensPerSec: 92},
			},
		},
	}

	res := BenchmarkEndpoint(context.Background(), EndpointConfig{
		ID:     "e1",
		Engine: EngineLlamaCpp,
		Model:  "mock-model",
	}, mock)
	if !res.OK || !res.TaskPassed || !res.ToolCallingOK {
		t.Fatalf("expected passing benchmark, got %+v", res)
	}
	if res.TTFTMs != 250 || res.WarmTTFTMs != 90 {
		t.Fatalf("unexpected TTFT metrics: %+v", res)
	}
	if res.TokensPerSec != 95 {
		t.Fatalf("expected best tok/s 95, got %.1f", res.TokensPerSec)
	}
	if res.CacheHitPercent < 80 {
		t.Fatalf("expected >80%% cache hit, got %.1f%%", res.CacheHitPercent)
	}
}

func TestBatchErrorsGiveModelATurnToRecover(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls []ToolCall
	for _, s := range []string{"a", "b", "c"} {
		calls = append(calls, ToolCall{ID: s, Type: "function", Function: ToolFunction{Name: "edit_file", Arguments: `{"path":"x","old_string":"` + s + `","new_string":"y"}`}})
	}
	c := &scriptedClient{turns: []ChatResult{{ToolCalls: calls}, {Text: "recovered"}}}
	res, err := Run(context.Background(), RunOptions{Workspace: dir, InitialUser: "test", Client: c, FullAccess: true, Snapshot: TaskSnapshot{Agent: AgentConfig{ID: "a", Model: "mock-model", Effort: EffortHigh}, Endpoint: EndpointConfig{ID: "e", Model: "mock-model", BaseURL: "http://mock"}}})
	if err != nil || !res.Completed || res.FinalText != "recovered" || len(c.calls) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestMissingToolFieldsCannotEraseData(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "x")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	box := NewToolbox(dir, true, false, false, nil, 0)
	box.readFiles[file] = true
	if !box.execWriteFile(`{"path":"x"}`).IsError || !box.execEditFile(`{"path":"x","target":"data"}`).IsError {
		t.Fatal("missing content accepted")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "data" {
		t.Fatal(string(data), err)
	}
	if box.execWriteFile(`{"path":"x","content":""}`).IsError {
		t.Fatal("explicit empty string rejected")
	}
}

func TestBoundedCommandOutput(t *testing.T) {
	var b commandOutput
	data := strings.Repeat("a", maxCommandOutBytes/2) + strings.Repeat("b", 77777) + strings.Repeat("c", maxCommandOutBytes/2)
	for i := 0; i < len(data); i += 107 {
		b.Write([]byte(data[i:min(i+107, len(data))]))
	}
	if got := b.String(); got != strings.Repeat("a", maxCommandOutBytes/2)+"\n... (77777 bytes truncated) ...\n"+strings.Repeat("c", maxCommandOutBytes/2) {
		t.Fatal(len(got))
	}
}
