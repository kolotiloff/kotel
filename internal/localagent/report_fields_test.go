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
