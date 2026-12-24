package localagent

import (
	"context"
	"encoding/json"
	"fmt"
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

func TestDuplicateNotePreservesCommandEvidence(t *testing.T) {
	for _, command := range []string{"echo stable", "exit 7"} {
		t.Run(command, func(t *testing.T) {
			work := t.TempDir()
			log := filepath.Join(t.TempDir(), "journal")
			client := &scriptedClient{}
			// The second call repeats the arguments. The third has different
			// input but the same output, so only the result guard applies.
			for _, id := range []string{"one", "two", "three"} {
				input := "a"
				if id == "three" {
					input = "b"
				}
				args, _ := json.Marshal(commandInput{Command: command, Stdin: input})
				call := ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: "run_command", Arguments: string(args)}}
				client.turns = append(client.turns, ChatResult{ToolCalls: []ToolCall{call}})
			}
			res, err := Run(context.Background(), RunOptions{
				Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
				Workspace: work, OwnerChat: true, FullAccess: true,
				Client: client, JournalPath: log, InitialUser: "Verify", SkillRoots: []string{work},
			})
			failed := command == "exit 7"
			if failed {
				if err == nil || res.Failure != "loop_detected" || len(client.calls) != 3 {
					t.Errorf("loop detection: calls=%d failure=%s err=%v", len(client.calls), res.Failure, err)
				}
			} else if err != nil || !res.Completed || len(client.calls) != 4 {
				t.Fatalf("completion: calls=%d err=%v", len(client.calls), err)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			const note = "already ran this exact tool call"
			var raw string
			n, feedback := 0, 0
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				var e JournalEntry
				if err := json.Unmarshal([]byte(line), &e); err != nil {
					t.Fatal(err)
				}
				if e.Kind == "tool_result" {
					if n == 0 {
						raw = e.Output
					}
					n++
					if raw == "" || raw != e.Output || strings.Contains(e.Output, note) || (e.Err != "") != failed || (failed && e.Err != raw) {
						t.Errorf("unexpected raw command result: %+v", e)
					}
				}
				if m := e.Message; m != nil && m.Role == "tool" {
					feedback++
					if strings.Contains(m.Content, note) != (m.ToolCallID == "two") || strings.Contains(m.Content, "same output") != (!failed && m.ToolCallID == "three") {
						t.Errorf("unexpected model feedback: %+v", m)
					}
				}
			}
			if n != 3 || feedback != 3 {
				t.Fatalf("outcomes=%d feedback=%d", n, feedback)
			}
		})
	}
}

func TestWorkerProgressBetweenDuplicates(t *testing.T) {
	dir := t.TempDir()
	client := &scriptedClient{}
	sink := &countingReportSink{}
	call := func(name, arguments string) ToolCall {
		return ToolCall{ID: fmt.Sprint(len(client.turns), name), Type: "function", Function: ToolFunction{Name: name, Arguments: arguments}}
	}
	turn := func(calls ...ToolCall) { client.turns = append(client.turns, ChatResult{ToolCalls: calls}) }
	for i := range 5 {
		turn(call("read_task", "{}"))
		turn(call("run_command", fmt.Sprintf(`{"command":"echo %d"}`, i)))
	}
	for range 3 {
		turn(call("run_command", `{"command":"echo check"}`))
	}
	turn(call("run_command", `{"command":"echo progress"}`))
	turn(call("run_command", `{"command":"echo check"}`))
	turn(call("run_command", `{"command":"echo check"}`), call("report", `{"text":"verified"}`))
	res, err := Run(t.Context(), RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}}, FullAccess: true, Workspace: dir, JournalPath: filepath.Join(dir, "journal"), Sink: sink, Client: client, InitialUser: "Check", SkillRoots: []string{dir}})
	if err != nil || !res.Completed || sink.deliveries != 1 || sink.reported != "verified" {
		t.Fatalf("result %+v %v", res, err)
	}
	for _, m := range client.calls[len(client.calls)-1].Messages {
		if m.Name == "read_task" && strings.Contains(m.Content, "Duplicate") {
			t.Fatal("blocked a task refresh after progress")
		}
	}
}

func TestOldCommandLeavesDuplicateWindow(t *testing.T) {
	var calls recentCalls
	if calls.add("test") != 1 || calls.add("test") != 2 {
		t.Fatal("missing duplicates")
	}
	for i := range len(calls.keys) {
		calls.add(fmt.Sprint(i))
	}
	if calls.add("test") != 1 {
		t.Fatal("counted stale test")
	}
}
