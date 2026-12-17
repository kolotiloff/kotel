package localagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandLoopWarning(t *testing.T) {
	for _, name := range []string{"chat", "benchmark"} {
		t.Run(name, func(t *testing.T) {
			benchmark := name == "benchmark"
			work := t.TempDir()
			log := filepath.Join(t.TempDir(), "journal")
			call := func(id, code string) ToolCall {
				// Different inputs can produce identical errors. Avoid exercising
				// the separate duplicate-arguments guard.
				args, _ := json.Marshal(commandInput{Command: "exit " + code, Stdin: id})
				return ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: "run_command", Arguments: string(args)}}
			}
			client := &scriptedClient{turns: []ChatResult{
				{ToolCalls: []ToolCall{call("a", "6")}},
				{ToolCalls: []ToolCall{call("b", "7"), call("c", "7")}},
				{ToolCalls: []ToolCall{call("d", "7")}},
				{ToolCalls: []ToolCall{call("e", "7")}},
			}}
			result, err := Run(context.Background(), RunOptions{
				Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
				Workspace: work, OwnerChat: true, Benchmark: benchmark, FullAccess: true,
				Client: client, JournalPath: log, InitialUser: "Verify", SkillRoots: []string{work},
			})
			if err == nil || result.Failure != "loop_detected" || result.Steps != 4 || len(client.calls) != 4 {
				t.Fatalf("failure=%s steps=%d calls=%d err=%v", result.Failure, result.Steps, len(client.calls), err)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				var e JournalEntry
				if err := json.Unmarshal([]byte(line), &e); err != nil {
					t.Fatal(err)
				}
				if e.Kind == "tool_result" {
					count++
					if e.Err == "" || e.Err != e.Output || strings.Contains(e.Output, "[Kotel:") {
						t.Fatalf("changed raw failure: %+v", e)
					}
				}
			}
			if count != 5 {
				t.Fatalf("got %d tool outcomes", count)
			}
			messages := client.calls[3].Messages
			seen := 0
			for _, m := range messages {
				if m.Role != "tool" {
					continue
				}
				seen++
				if strings.Contains(m.Content, "Another identical error") != (!benchmark && m.ToolCallID == "d") {
					t.Fatalf("unexpected loop warning: %+v", m)
				}
				if strings.Contains(m.Content, "Two consecutive turns") != (!benchmark && m.ToolCallID == "b") {
					t.Fatalf("unexpected recovery suggestion: %+v", m)
				}
			}
			if seen != 4 {
				t.Fatalf("got %d feedback messages", seen)
			}
		})
	}
}
