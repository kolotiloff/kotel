package localagent

import (
	"strings"
	"testing"
)

func TestReviewRespectsRestrictionsWithoutSkippingReview(t *testing.T) {
	for _, tc := range []struct {
		name, request, effort string
		owner, benchmark      bool
	}{
		{"owner", "Write the file without running commands. Reply only with the value.", EffortHigh, true, false},
		{"worker", "Write the file and run the project's tests.", EffortMedium, false, false},
		{"ordinary", "Write the file.", EffortHigh, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			client := &scriptedClient{turns: []ChatResult{
				{ToolCalls: []ToolCall{{ID: "write", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"value.txt","content":"37"}`}}}},
				{Text: "draft"},
				{Text: "37"},
			}}
			result, err := Run(t.Context(), RunOptions{
				Workspace: root, SkillRoots: []string{root}, Client: client,
				Snapshot:    NewTaskSnapshot(AgentConfig{Effort: tc.effort}, EndpointConfig{Model: "mock-model"}),
				InitialUser: tc.request, OwnerChat: tc.owner, Benchmark: tc.benchmark,
			})
			if err != nil || !result.Completed || result.FinalText != "37" || result.ReviewReminders != 1 || len(client.calls) != 3 {
				t.Fatalf("result=%+v calls=%d error=%v", result, len(client.calls), err)
			}
			system := client.calls[0].Messages[0].Content
			messages := client.calls[2].Messages
			review := messages[len(messages)-1].Content
			for _, phrase := range []string{"Task restrictions take precedence", "project tests when permitted and available", "silently review"} {
				if !strings.Contains(system, phrase) {
					t.Errorf("missing %q in %q", phrase, system)
				}
			}
			for _, phrase := range []string{
				"Where allowed and available", "project tests", "silently review",
				"trace a supplied example", "expected result from the request",
				"Trace the edited code as written", "values that stay unchanged",
				"progress toward termination", "partial work is accounted for exactly once",
				"concrete mismatch", "Check the proposed fix on the same case",
				"leave it alone", "boundary cases", "allowed tools",
				"Never claim unperformed checks passed", "exactly the requested answer", "unresolved failure",
			} {
				if !strings.Contains(review, phrase) {
					t.Errorf("missing %q in %q", phrase, review)
				}
			}
			wantDiff := tc.effort == EffortHigh
			if strings.Contains(system, "git diff") != wantDiff || strings.Contains(review, "git diff") != wantDiff {
				t.Errorf("wrong diff advice: %q / %q", system, review)
			}
		})
	}
}

func TestReviewDistinguishesMissingFromUnresolvedChecks(t *testing.T) {
	for _, tc := range []struct{ detail, evidence string }{
		{"local:exec:1", "failed verification"},
		{"local:command_timeout:30", "timed out"},
		{"local:exec:-1", "no confirmed exit code"},
	} {
		t.Run(tc.detail, func(t *testing.T) {
			r := newReviewTracker(RunOptions{}, ProfileForEffort(EffortHigh, 0, 0))
			r.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{})
			if msg, ok := r.NeedsVerification(); !ok || !strings.Contains(msg, "silently review") {
				t.Fatal(msg)
			}
			r.ObserveTool("run_command", `{"command":"go test ./..."}`, ToolOutcome{IsError: true, Detail: tc.detail})
			r.ObserveTool("run_command", `{"command":"go build ./..."}`, ToolOutcome{Detail: "local:exec:0"})
			msg, ok := r.NeedsVerification()
			if !ok || !strings.Contains(msg, tc.evidence) || !strings.Contains(msg, "with evidence") || !strings.Contains(msg, "git diff") ||
				strings.Contains(msg, "silently review") || strings.Contains(msg, "exactly the requested answer") {
				t.Fatalf("wrong guidance for unresolved check: %q", msg)
			}
			for _, rule := range []string{"stop now without further tool calls", "requested failure format and length", "repeat it verbatim", "without a review summary or a success claim"} {
				if !strings.Contains(msg, rule) {
					t.Errorf("missing %q in %q", rule, msg)
				}
			}
			r.ObserveTool("edit_file", `{"path":"app.go"}`, ToolOutcome{})
			if _, ok := r.NeedsVerification(); ok {
				t.Fatal("new edit exceeded the review budget")
			}
		})
	}
}

func TestReadBeforeDesigningEdits(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts RunOptions
		want bool
	}{
		{"owner", RunOptions{OwnerChat: true}, true},
		{"worker", RunOptions{}, true},
		{"read-only", RunOptions{OwnerChat: true, Snapshot: NewTaskSnapshot(AgentConfig{ReadOnly: true}, EndpointConfig{})}, false},
		{"messenger", RunOptions{Messenger: true}, false},
		{"benchmark", RunOptions{Benchmark: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prompt := buildSystemPrompt(tc.opts, ProfileForEffort(EffortMedium, 0, 0), "")
			if strings.Contains(prompt, "first read the relevant section when permitted, unless you already have it") != tc.want {
				t.Fatalf("unexpected file guidance: %s", prompt)
			}
		})
	}
}
