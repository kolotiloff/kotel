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
			var foundAnswer, foundReport bool
			for _, def := range req.Tools {
				if worker && def.Function.Name == "report" {
					foundReport = true
					var schema struct {
						Properties map[string]struct {
							Description string
							MaxItems    int
						}
					}
					if err := json.Unmarshal(def.Function.Parameters, &schema); err != nil {
						t.Fatal(err)
					}
					images := schema.Properties["images"]
					if images.MaxItems != 4 || !strings.Contains(images.Description, "project-relative paths") || !strings.Contains(images.Description, "No separate shell command") {
						t.Fatalf("missing worker report attachment guidance: %+v", images)
					}
				}
				if def.Function.Name != "report_answer" {
					continue
				}
				foundAnswer = true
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
				for _, rule := range []string{adapters.WorkerProjectRules, "verified exact-format", "even after editing", "Disclose unresolved failures"} {
					if !strings.Contains(prompt, rule) {
						t.Fatalf("missing reporting or project rule %q", rule)
					}
				}
			}
			if foundAnswer != worker || foundReport != worker || strings.Contains(prompt, "report_answer") != worker {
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

func TestWorkerDeliveryGuidanceAfterPlainReply(t *testing.T) {
	call := func(id, name, args string) ChatResult {
		fn := ToolFunction{Name: name, Arguments: args}
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: fn}}}
	}
	for _, tc := range []struct {
		name        string
		edit        bool
		final       ChatResult
		want, tests string
	}{
		{"plain", false, call("answer", "report_answer", `{"text":"42"}`), "42", ""},
		{"pending verification", true, call("summary", "report", `{"text":"partial","tests":"No tests available"}`), "partial", "No tests available"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			sink := &countingReportSink{}
			var turns []ChatResult
			if tc.edit {
				turns = append(turns, call("edit", "write_file", `{"path":"a.txt","content":"value"}`))
			}
			turns = append(turns, ChatResult{Text: "draft"}, tc.final)
			client := &scriptedClient{turns: turns}
			result, err := Run(context.Background(), RunOptions{
				Snapshot:  TaskSnapshot{Agent: AgentConfig{Effort: EffortMedium}, Endpoint: EndpointConfig{Model: "mock-model"}},
				Workspace: work, JournalPath: work + "/journal", SkillRoots: []string{work},
				InitialUser: "Check the result", Sink: sink, Client: client,
			})
			if err != nil || !result.Completed || len(client.calls) != len(turns) || sink.deliveries != 1 || sink.reported != tc.want || sink.tests != tc.tests {
				t.Fatalf("error %v, calls %d, sink %+v", err, len(client.calls), sink)
			}
			msgs := client.calls[len(client.calls)-1].Messages
			guidance := msgs[len(msgs)-1].Content
			if strings.Contains(guidance, "Self-review") != tc.edit || strings.Contains(guidance, "answer in report.text") {
				t.Fatalf("inconsistent worker guidance: %q", guidance)
			}
			for _, phrase := range []string{"report_answer", "verified", "unresolved failures"} {
				if !strings.Contains(guidance, phrase) {
					t.Fatalf("missing %q in %q", phrase, guidance)
				}
			}
		})
	}
}
