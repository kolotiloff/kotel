package localagent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
)

func TestReportAnswerOnlyForCoordinatorWorker(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		owner, benchmark, messenger bool
	}{{name: "worker"}, {name: "owner", owner: true}, {name: "benchmark", benchmark: true}, {name: "messenger", messenger: true}} {
		t.Run(tc.name, func(t *testing.T) {
			worker := !tc.owner && !tc.benchmark && !tc.messenger
			name := "report"
			if worker {
				name = "report_answer"
			}
			root := t.TempDir()
			sink := &countingReportSink{}
			client := &scriptedClient{turns: []ChatResult{{ToolCalls: []ToolCall{{ID: "r", Type: "function", Function: ToolFunction{Name: name, Arguments: `{"text":"{\"ok\":true}"}`}}}}}}
			res, err := Run(context.Background(), RunOptions{
				Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
				OwnerChat: tc.owner, Benchmark: tc.benchmark, Messenger: tc.messenger,
				Workspace: root, JournalPath: root + "/journal", SkillRoots: []string{root},
				InitialUser: "Only the result", Sink: sink, Client: client,
			})
			if err != nil || !res.Completed || len(client.calls) != 1 || sink.deliveries != 1 || sink.reported != `{"ok":true}` || res.FinalText != sink.reported || sink.tests != "" || sink.changes != "" || len(sink.files)+len(sink.images) != 0 {
				t.Fatalf("run=%+v error=%v sink=%+v", res, err, sink)
			}
			req := client.calls[0]
			found := false
			for _, def := range req.Tools {
				if def.Function.Name != "report_answer" {
					continue
				}
				found = true
				var schema struct {
					Properties           map[string]json.RawMessage
					Required             []string
					AdditionalProperties bool
				}
				if err := json.Unmarshal(def.Function.Parameters, &schema); err != nil {
					t.Fatal(err)
				}
				if len(schema.Required) != 1 || schema.Required[0] != "text" || len(schema.Properties) != 1 || schema.Properties["text"] == nil || schema.AdditionalProperties {
					t.Fatalf("wrong schema %s", def.Function.Parameters)
				}
			}
			prompt := req.Messages[0].Content
			if worker {
				if strings.Contains(prompt, "3-5 key facts") || strings.Contains(prompt, "finish via report or ask") {
					t.Fatal("default CLI summary conflicts with the text-only report")
				}
				for _, rule := range []string{adapters.WorkerProjectRules, "verified exact-format", "up to 4 attached images", "Disclose unresolved failures"} {
					if !strings.Contains(prompt, rule) {
						t.Fatalf("missing reporting or project rule %q", rule)
					}
				}
			}
			if found != worker || strings.Contains(prompt, "report_answer") != worker {
				t.Fatalf("wrong prompt or tools for %s", tc.name)
			}
		})
	}
}

func TestReportAnswerRejectsExtraFields(t *testing.T) {
	sink := &countingReportSink{}
	box := Toolbox{Sink: sink, allowReportAnswer: true}
	for _, raw := range []string{`{}`, `{"text":""}`, `{"text":42}`, `{"text":"ok","images":["a.png"]}`, `{"text":"ok","tests":"ok"}`, `{"text":"ok","files":[]}`, `{"text":"ok","unknown":true}`} {
		call := ToolCall{Function: ToolFunction{Name: "report_answer", Arguments: raw}}
		if out := box.Execute(context.Background(), call); !out.IsError || out.Terminal || sink.deliveries != 0 {
			t.Fatalf("bad draft reached delivery: %+v", out)
		}
	}
}

func TestReportAnswerPreservesReviewAndHistory(t *testing.T) {
	root := t.TempDir()
	sink := &countingReportSink{}
	turn := func(id, name, raw string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: raw}}}}
	}
	client := &scriptedClient{turns: []ChatResult{
		turn("write", "write_file", `{"path":"app.txt","content":"new"}`),
		turn("draft", "report_answer", `{"text":"premature"}`),
		turn("finish", "report", `{"text":"partial","tests":"No project checks available"}`),
	}}
	res, err := Run(context.Background(), RunOptions{
		Snapshot:  TaskSnapshot{Agent: AgentConfig{Effort: EffortMedium}, Endpoint: EndpointConfig{Model: "mock-model"}},
		Workspace: root, JournalPath: root + "/journal", SkillRoots: []string{root},
		InitialUser: "Write app.txt", Sink: sink, Client: client,
	})
	if err != nil || !res.Completed || res.ReviewReminders != 1 || len(client.calls) != 3 || sink.deliveries != 1 || sink.reported != "partial" || sink.tests != "No project checks available" {
		t.Fatalf("run=%+v err=%v sink=%+v", res, err, sink)
	}
	messages := client.calls[2].Messages
	last := messages[len(messages)-1]
	if last.Name != "report_answer" || last.ToolCallID != "draft" || !strings.Contains(last.Content, "Self-review") || !strings.Contains(last.Content, "disclose unresolved failures") {
		t.Fatalf("lost review: %+v", last)
	}
}

func TestReportAnswerDoesNotRemindAfterUncertainDelivery(t *testing.T) {
	root := t.TempDir()
	sink := &uncertainReportSink{}
	client := &scriptedClient{turns: []ChatResult{
		{ToolCalls: []ToolCall{{ID: "first", Type: "function", Function: ToolFunction{Name: "report_answer", Arguments: `{"text":"value"}`}}}},
		{Text: "Delivery status unknown"},
	}}
	_, err := Run(context.Background(), RunOptions{
		Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
		Workspace: root, JournalPath: root + "/journal", SkillRoots: []string{root},
		InitialUser: "Only the value", Sink: sink, Client: client,
	})
	if err != nil || len(client.calls) != 2 || sink.deliveries != 1 {
		t.Fatalf("calls=%d attempts=%d error=%v", len(client.calls), sink.deliveries, err)
	}
}
