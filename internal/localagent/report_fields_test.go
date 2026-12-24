package localagent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestReportFieldsBeforeDelivery(t *testing.T) {
	sink := &fakeSink{}
	box := Toolbox{Sink: sink}
	for _, fields := range []map[string]any{
		{"tests": strings.Repeat("я", 529)},
		{"changes": "one\ntwo"},
		{"files": []string{" "}},
		{"files": []string{strings.Repeat("a", 301)}},
		{"files": make([]string, 21)},
	} {
		fields["text"] = "done"
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		got := box.execReport(string(raw))
		if !got.IsError || got.Terminal || sink.reported != "" {
			t.Fatalf("invalid report reached delivery: %+v", got)
		}
	}
	tests := strings.Repeat("я", 500)
	raw, _ := json.Marshal(map[string]string{"text": "done", "tests": tests})
	if got := box.execReport(string(raw)); got.IsError || !got.Terminal || sink.tests != tests || sink.reported != "done" {
		t.Fatalf("valid report: %+v", got)
	}
}

type countingReportSink struct {
	fakeSink
	deliveries int
}

func (s *countingReportSink) Report(text, changes, tests string, files, images []string) error {
	s.deliveries++
	return s.fakeSink.Report(text, changes, tests, files, images)
}

func TestCorrectDraftBeforeFirstReport(t *testing.T) {
	sink := &countingReportSink{}
	report := func(id, tests string) ChatResult {
		raw, err := json.Marshal(map[string]string{"text": "done", "tests": tests})
		if err != nil {
			t.Fatal(err)
		}
		fn := ToolFunction{Name: "report", Arguments: string(raw)}
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: fn}}}
	}
	client := &scriptedClient{turns: []ChatResult{report("draft", strings.Repeat("x", 529)), report("final", "checked")}}
	root := t.TempDir()
	res, err := Run(context.Background(), RunOptions{
		Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
		Workspace: root, JournalPath: root + "/journal", InitialUser: "Report the checks", Client: client, Sink: sink, SkillRoots: []string{root},
	})
	if err != nil || !res.Completed || len(client.calls) != 2 || sink.deliveries != 1 || sink.tests != "checked" {
		t.Fatalf("run=%+v err=%v calls=%d deliveries=%d", res, err, len(client.calls), sink.deliveries)
	}
	msgs := client.calls[1].Messages
	if last := msgs[len(msgs)-1]; last.ToolCallID != "draft" || !strings.Contains(last.Content, "tests is one line of up to 500 characters") {
		t.Fatalf("bad feedback: %+v", last)
	}
}

func TestWorkerReplyNeedsExplicitDelivery(t *testing.T) {
	report := ChatResult{ToolCalls: []ToolCall{{ID: "send", Type: "function", Function: ToolFunction{
		Name: "report", Arguments: `{"text":"delivered","tests":"passed","files":["main.go"]}`,
	}}}}
	text := ChatResult{Text: "draft"}
	for _, tc := range []struct {
		name                        string
		turns                       []ChatResult
		owner, benchmark, messenger bool
		limit, calls, deliveries    int
	}{
		{name: "worker", turns: []ChatResult{text, report}, calls: 2, deliveries: 1},
		{name: "only once", turns: []ChatResult{text, text, report}, calls: 2},
		{name: "last step", turns: []ChatResult{text, report}, limit: 1, calls: 1},
		{name: "owner", turns: []ChatResult{text, report}, owner: true, calls: 1},
		{name: "benchmark", turns: []ChatResult{text, report}, benchmark: true, calls: 1},
		{name: "messenger", turns: []ChatResult{text, report}, messenger: true, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &scriptedClient{turns: tc.turns}
			sink := &countingReportSink{}
			work := t.TempDir()
			_, err := Run(context.Background(), RunOptions{
				Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}, Agent: AgentConfig{MaxSteps: tc.limit}},
				Workspace: work, JournalPath: work + "/journal", InitialUser: "Verify", Sink: sink, Client: client,
				OwnerChat: tc.owner, Benchmark: tc.benchmark, Messenger: tc.messenger, SkillRoots: []string{work},
			})
			if err != nil || len(client.calls) != tc.calls || sink.deliveries != tc.deliveries {
				t.Fatalf("calls=%d reports=%d err=%v", len(client.calls), sink.deliveries, err)
			}
			if tc.deliveries > 0 && (sink.reported != "delivered" || sink.tests != "passed" || len(sink.files) != 1 || sink.files[0] != "main.go") {
				t.Fatalf("unexpected report: %+v", sink)
			}
		})
	}
}

type uncertainReportSink struct {
	countingReportSink
}

func (s *uncertainReportSink) Report(string, string, string, []string, []string) error {
	s.deliveries++
	return context.DeadlineExceeded
}

func TestNoDeliveryReminderAfterUncertainReport(t *testing.T) {
	sink := &uncertainReportSink{}
	client := &scriptedClient{turns: []ChatResult{
		{ToolCalls: []ToolCall{{ID: "first", Type: "function", Function: ToolFunction{Name: "report", Arguments: `{"text":"answer"}`}}}},
		{Text: "Delivery status unknown"},
	}}
	work := t.TempDir()
	_, err := Run(context.Background(), RunOptions{
		Snapshot:  TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}},
		Workspace: work, JournalPath: work + "/journal", InitialUser: "Summarize", Sink: sink, Client: client, SkillRoots: []string{work},
	})
	if err != nil || len(client.calls) != 2 || sink.deliveries != 1 {
		t.Fatalf("calls=%d reports=%d err=%v", len(client.calls), sink.deliveries, err)
	}
}

func TestLargeReportAndRejectedDraftRecovery(t *testing.T) {
	var files []string
	for range 35 {
		files = append(files, "src/path.go")
	}
	raw, _ := json.Marshal(map[string]any{"text": "verified", "files": files})
	sink := &countingReportSink{}
	report := func(id, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: "report", Arguments: args}}}}
	}
	client := &scriptedClient{turns: []ChatResult{report("invalid", `{"text":"draft","files":[""]}`), {Text: "rejected"}, report("correct", string(raw))}}
	dir := t.TempDir()
	res, err := Run(t.Context(), RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Model: "mock-model"}}, Client: client, Workspace: dir, Sink: sink, InitialUser: "Report", SkillRoots: []string{dir}, JournalPath: dir + "/journal"})
	if err != nil || !res.Completed || sink.deliveries != 1 || len(sink.files) != len(files) {
		t.Fatal(res, err, sink.deliveries)
	}
}
