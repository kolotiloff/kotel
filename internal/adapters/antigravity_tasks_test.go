package adapters

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAntigravityTaskResume(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	s := TaskRunSpec{
		Provider: "antigravity", CLI: "agy", Messenger: "messenger", DB: "test.db",
		RunID: "test-run", Receipt: "test-receipt", Profile: ProfileWorker,
		Model: "gemini-4-neon-high",
	}
	args, err := TaskArgs(s)
	if err != nil || slices.Contains(args, "--conversation") || !slices.Contains(args, "--sandbox") {
		t.Fatalf("new run argv = %q, error = %v", args, err)
	}
	if i := slices.Index(args, "--model"); i < 0 || i+1 >= len(args) || args[i+1] != "gemini-4-neon" {
		t.Fatalf("expected base --model gemini-4-neon, got %q", args)
	}
	if i := slices.Index(args, "--effort"); i < 0 || i+1 >= len(args) || args[i+1] != "high" {
		t.Fatalf("expected --effort high, got %q", args)
	}
	s.Resume = true
	if _, err := TaskArgs(s); err == nil {
		t.Fatal("a resumed task accepted a missing conversation")
	}
	s.Session = id
	args, err = TaskArgs(s)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(args, "--conversation")
	if i < 0 || i+1 >= len(args) || args[i+1] != id || slices.Contains(args, "--continue") {
		t.Fatalf("resume argv = %q", args)
	}
}

func TestAntigravityTaskStream(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	init := []byte(`{"event":"init","conversation_id":"` + id + `","init":{"model":"gemini-4-neon-high"}}`)
	delta := []byte(`{"event":"step_update","step_update":{"conversation_id":"` + id + `","step_type":"agent_response","text_delta":"Done"}}`)
	result := []byte(`{"event":"result","result":{"conversation_id":"` + id + `","status":"SUCCESS","response":"Done."}}`)
	var r TaskEventResult
	for _, line := range [][]byte{init, delta, result} {
		ParseTaskEvent("antigravity", line, &r)
	}
	if !r.Completed || r.Conflicting || r.Failure != "" || r.Session != id || r.FinalText != "Done." || r.ReplyText != "Done." || r.Model != "gemini-4-neon-high" {
		t.Fatalf("result = %+v", r)
	}
	feed := TaskFeedEntries("antigravity", delta)
	if len(feed) != 1 || feed[0].Kind != "text_delta" || feed[0].Text != "Done" {
		t.Fatalf("feed = %+v", feed)
	}
	var missingInit TaskEventResult
	ParseTaskEvent("antigravity", result, &missingInit)
	if missingInit.Completed || missingInit.Session != "" || missingInit.Failure == "" {
		t.Fatalf("unbound result = %+v", missingInit)
	}
	var wrongID TaskEventResult
	ParseTaskEvent("antigravity", init, &wrongID)
	ParseTaskEvent("antigravity", []byte(`{"event":"result","result":{"conversation_id":"10000000-0000-4000-8000-000000000002","status":"SUCCESS"}}`), &wrongID)
	if wrongID.Completed || !wrongID.Conflicting {
		t.Fatalf("mismatched result = %+v", wrongID)
	}
	var badModel TaskEventResult
	ParseTaskEvent("antigravity", []byte(`{"event":"result","result":{"conversation_id":"","status":"ERROR","error":"invalid model selection (--model \"gemini-4-hydrogen-low\" --effort \"\"): unknown model"}}`), &badModel)
	if badModel.Completed || badModel.Reason != ReasonModel || badModel.Failure == "" || badModel.ReplyText != "" {
		t.Fatalf("bad model result = %+v", badModel)
	}
}

func TestAntigravityModelEffortSplit(t *testing.T) {
	cases := []struct {
		in, model, effort string
	}{
		{"gemini-helium-low", "gemini-helium", "low"},
		{"gemini-helium-medium", "gemini-helium", "medium"},
		{"gemini-helium-high", "gemini-helium", "high"},
		{"gemini-helium-xhigh", "gemini-helium", "xhigh"},
		{"gemini-4-hydrogen-low", "gemini-4-hydrogen", "low"},
		{"gemini-4-hydrogen-xhigh", "gemini-4-hydrogen", "xhigh"},
		{"gemini-4-carbon-medium", "gemini-4-carbon", "medium"},
		{"claude-sonnet-5-5-high", "claude-sonnet-5-5", "high"},
		{"gemini-4-hydrogen[effort=low]", "gemini-4-hydrogen", "low"},
		{"gemini-pro-orchestrator-neon", "gemini-pro-orchestrator-neon", ""},
		{"custom-model-low", "custom-model-low", ""},
	}
	for _, tc := range cases {
		s := TaskRunSpec{
			Provider: "antigravity", CLI: "agy", Messenger: "messenger", DB: "test.db",
			RunID: "test-run", Receipt: "test-receipt", Profile: ProfileWorker,
			Model: tc.in,
		}
		args, err := TaskArgs(s)
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		mi := slices.Index(args, "--model")
		if mi < 0 || args[mi+1] != tc.model {
			t.Fatalf("%s: got args %q, want --model %q", tc.in, args, tc.model)
		}
		ei := slices.Index(args, "--effort")
		if tc.effort == "" {
			if ei >= 0 {
				t.Fatalf("%s: unexpected --effort in %q", tc.in, args)
			}
		} else if ei < 0 || args[ei+1] != tc.effort {
			t.Fatalf("%s: got args %q, want --effort %q", tc.in, args, tc.effort)
		}
	}
}

func TestAntigravityTaskServerPreservesMCPConfig(t *testing.T) {
	profile := t.TempDir()
	dir := filepath.Join(profile, "config")
	path := filepath.Join(dir, "mcp_config.json")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const before = `{"mcpServers":{"other":{"command":"example"}}}`
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	worker := filepath.Join(profile, "messenger")
	if err := EnsureAntigravityTaskServer(profile, worker); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	entry := config.Servers[TaskServerName]
	if config.Servers["other"].Command != "example" || entry.Command != worker ||
		!slices.Equal(entry.Args, []string{"task-mcp", "--from-env"}) {
		t.Fatalf("unexpected MCP config: %s", data)
	}
}

func TestAntigravityNativeInvocation(t *testing.T) {
	const settings = `{"permissions":{"allow":["mcp(kotel_task/*)"],"deny":["read_file(*)","write_file(*)","command(*)","read_url(*)","execute_url(*)"]}}`
	want := []string{
		"--output-format", "stream-json", "--disable-slash-commands", "--sandbox", "--settings", settings,
		"--model", "gemini-4-hydrogen", "--effort", "medium", "-p", NativeTaskPrompt,
	}
	for _, model := range []string{"gemini-4-hydrogen-medium", "gemini-4-hydrogen[effort=medium]"} {
		args, err := NativeInvocation("antigravity", model, t.TempDir(), "messenger", 0)
		if err != nil || !slices.Equal(args, want) {
			t.Fatalf("%s: native argv = %q, error = %v", model, args, err)
		}
	}
}

func TestAntigravityTaskPermissions(t *testing.T) {
	base := TaskRunSpec{
		Provider: "antigravity", CLI: "agy", Messenger: "messenger", DB: "test.db",
		RunID: "test-run", Receipt: "test-receipt", Profile: ProfileWorker,
	}
	args, err := TaskArgs(base)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(args, "--sandbox") || slices.Contains(args, "--dangerously-skip-permissions") {
		t.Fatalf("sandboxed argv = %q", args)
	}
	si := slices.Index(args, "--settings")
	if si < 0 || si+1 >= len(args) {
		t.Fatalf("expected --settings in %q", args)
	}
	var settings struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(args[si+1]), &settings); err != nil {
		t.Fatalf("invalid --settings json %q: %v", args[si+1], err)
	}
	if !slices.Equal(settings.Permissions.Allow, []string{"mcp(" + TaskServerName + "/*)"}) {
		t.Fatalf("allow rules = %q", settings.Permissions.Allow)
	}

	full := base
	full.FullAccess = true
	args, err = TaskArgs(full)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(args, "--dangerously-skip-permissions") || slices.Contains(args, "--sandbox") || slices.Contains(args, "--settings") {
		t.Fatalf("full-access argv = %q", args)
	}
}

func TestAntigravityTaskServerUpdatesOlderManagedEntry(t *testing.T) {
	profile := t.TempDir()
	dir := filepath.Join(profile, "config")
	path := filepath.Join(dir, "mcp_config.json")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	oldWorker := filepath.Join(profile, "runtimes", "old-hash", "messenger")
	newWorker := filepath.Join(profile, "runtimes", "new-hash", "messenger")

	// Simulate an older Kotel build with an older runtime path and a smaller tools map.
	older := map[string]any{
		"mcpServers": map[string]any{
			"other": map[string]any{"command": "example"},
			TaskServerName: map[string]any{
				"command": oldWorker,
				"args":    []string{"task-mcp", "--from-env"},
				"tools": map[string]any{
					"read_task": map[string]bool{"eager": true},
					"report":    map[string]bool{"eager": true},
				},
			},
		},
	}
	raw, err := json.Marshal(older)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureAntigravityTaskServer(profile, newWorker); err != nil {
		t.Fatalf("older managed entry should update in place: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]map[string]json.RawMessage
	if err := json.Unmarshal(got, &cfg); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(antigravityTaskEntry(newWorker))
	if !sameJSON(cfg["mcpServers"][TaskServerName], want) {
		t.Fatalf("updated entry = %s, want %s", cfg["mcpServers"][TaskServerName], want)
	}
	if !sameJSON(cfg["mcpServers"]["other"], []byte(`{"command":"example"}`)) {
		t.Fatalf("other server changed: %s", cfg["mcpServers"]["other"])
	}

	// Custom/foreign kotel_task entries must still be preserved and rejected.
	for _, foreign := range []string{
		`{"mcpServers":{"kotel_task":{"command":"/custom/bin","args":["serve"]}}}`,
		`{"mcpServers":{"kotel_task":{"command":"` + oldWorker + `","args":["task-mcp","--from-env"],"disabled":true}}}`,
		`{"mcpServers":{"kotel_task":{"command":"messenger","args":["task-mcp","--from-env"]}}}`,
	} {
		if err := os.WriteFile(path, []byte(foreign), 0600); err != nil {
			t.Fatal(err)
		}
		if err := EnsureAntigravityTaskServer(profile, newWorker); err == nil {
			t.Fatalf("expected error for foreign entry %s", foreign)
		}
		after, _ := os.ReadFile(path)
		if string(after) != foreign {
			t.Fatalf("foreign entry was modified: %s", after)
		}
	}
}

func TestAntigravityTerminalUsage(t *testing.T) {
	const init = `{"event":"init","conversation_id":"10000000-0000-4000-8000-000000000001"}`
	const success = `{"event":"result","result":{"conversation_id":"10000000-0000-4000-8000-000000000001","status":"SUCCESS","response":"done","usage":{"input_tokens":1000,"output_tokens":70,"cache_read_tokens":800,"thinking_tokens":50,"total_tokens":1070}}}`
	var r TaskEventResult
	for _, line := range []string{init, success} {
		ParseTaskEvent("antigravity", []byte(line), &r)
	}
	if r.Usage == nil || *r.Usage != (Usage{Input: 1000, Cached: 800, Output: 70}) || r.ContextCapacity != 0 || !r.Completed || r.Failure != "" {
		t.Fatalf("unexpected counters %+v", r.Usage)
	}
	ParseTaskEvent("antigravity", []byte(success), &r)
	if r.Failure == "" || r.Usage.Output != 70 {
		t.Fatal("duplicate result changed the usage or succeeded")
	}
	for _, line := range []string{strings.Replace(success, "800,", "1200,", 1), strings.Replace(success, "000000000001", "000000000002", 1), strings.Replace(success, ":1000,", ":-1,", 1)} {
		var bad TaskEventResult
		ParseTaskEvent("antigravity", []byte(init), &bad)
		ParseTaskEvent("antigravity", []byte(line), &bad)
		if bad.Usage != nil {
			t.Fatalf("invalid usage %+v", bad.Usage)
		}
	}
}
