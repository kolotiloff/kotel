package localagent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCLIFinalization(t *testing.T) {
	for _, tc := range []struct{ id, events string }{
		{"pi", `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"text","text":"partial"}]}}`},
		{"pi", `{"type":"message_end","message":{"role":"assistant","stopReason":"toolUse","content":[{"type":"text","text":"partial"}]}}
{"type":"agent_settled"}`},
		{"pi", `{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"PRIVATE"}}
{"type":"agent_settled"}`},
		{"codex-cli", `{"type":"item.completed","item":{"type":"agent_message","text":"partial"}}
{"type":"turn.failed","error":{"message":"PRIVATE"}}`},
		{"codex-cli", `{"type":"item.completed","item":{"type":"agent_message","text":"partial"}}`},
		{"codex-cli", `{"type":"item.completed","item":{"type":"reasoning","text":"PRIVATE"}}
{"type":"turn.completed"}`},
	} {
		if answer, err := harnessOutput(strings.NewReader(tc.events), tc.id); err == nil || strings.Contains(err.Error(), "PRIVATE") || answer.Text != "" {
			t.Fatalf("%s accepted incomplete or private output", tc.id)
		}
	}
}

func TestPiToolReport(t *testing.T) {
	const events = `{"type":"message_end","message":{"role":"assistant","stopReason":"toolUse","content":[{"type":"text","text":"intermediate"}],"usage":{"input":7,"cacheRead":2}}}
{"type":"tool_execution_end","toolName":"read","durationMs":31,"result":{"content":"PRIVATE"},"isError":true}
{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"thinking","thinking":"PRIVATE"},{"type":"text","text":"answer"}],"usage":{"input":3,"output":9}}}
{"type":"agent_end","willRetry":false}
{"type":"agent_settled","aborted":false}`
	count := 0
	a, err := readHarnessOutput(strings.NewReader(events), "pi", func(step int, action string, d time.Duration, _ string, _ *int) {
		count++
		if step != 1 || action != "read_error" || d != 31*time.Millisecond {
			t.Error(step, action, d)
		}
	})
	if count != 1 || err != nil || a.Text != "answer" || a.Steps != 2 || a.Usage.PromptTokens != 12 || a.Usage.CachedTokens != 2 || a.Usage.CompletionTokens != 9 {
		t.Fatal(a, err)
	}
}

func TestCodexResponsesRoute(t *testing.T) {
	const stream = `data: {"type":"response.output_text.delta","delta":"PRIVATE"}

data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"cat PRIVATE\"}"}],"usage":{"input_tokens":40,"output_tokens":5,"input_tokens_details":{"cached_tokens":31}}}}

`
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer private-key" {
			t.Error("wrong route or key")
		}
		b, _ := io.ReadAll(r.Body)
		if string(b) != `{"model":"actual","input":[]}` {
			t.Error("wrong paired model")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, stream)
	}))
	defer srv.Close()
	ready := make(chan struct{})
	close(ready)
	var events []string
	m := &harnessMonitor{adapter: HarnessPackages["codex-cli"], metrics: newSessionMetrics(nil), modelReady: ready, model: "actual", emit: func(e Event) { events = append(events, e.Description) }}
	ep := EndpointConfig{BaseURL: srv.URL + "/v1", APIKey: "private-key"}
	stop, err := m.start(context.Background(), &ep)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, uri := range []string{"/chat/completions", "/responses"} {
		req, _ := http.NewRequest("POST", ep.BaseURL+uri, strings.NewReader(`{"model":"kotel-ninfer","input":[]}`))
		req.Header.Set("Authorization", "Bearer "+ep.APIKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || (uri == "/responses" && string(data) != stream) || (uri != "/responses" && resp.StatusCode != 404) {
			t.Fatal("invalid CLI response", err)
		}
	}
	stop()
	summary := strings.Join(events, " ")
	if hits != 1 || m.usage.PromptTokens != 40 || m.usage.CachedTokens != 31 || m.usage.CompletionTokens != 5 || !strings.Contains(summary, "bash_pending:") || !strings.Contains(summary, ":cat") || strings.Contains(summary, "PRIVATE") {
		t.Fatal(hits, summary, m.usage)
	}
	for _, bad := range []string{"", `data: {"type":"response.incomplete"}`, `data: {"type":"response.completed","response":{"status":"failed"}}`} {
		if _, err := decodeHarnessResponses(strings.NewReader(bad), time.Now()); err == nil {
			t.Fatal("unconfirmed stream accepted")
		}
	}
}

func TestCodexDelayedToolEnd(t *testing.T) {
	var lines []string
	m := harnessMonitor{adapter: HarnessPackages["codex-cli"], calls: 1, emit: func(e Event) { lines = append(lines, e.Description) }}
	m.observe(1, ChatResult{ToolCalls: []ToolCall{{Function: ToolFunction{Name: "exec_command"}}}}, time.Second, "")
	m.calls = 2
	m.progress(0, "bash_error", 12*time.Millisecond, "", nil)
	if len(lines) != 2 || lines[1] != "local:harness:1:bash_error:12" {
		t.Fatal(lines)
	}
}

func TestCodexEarlyThenDelayedToolEnd(t *testing.T) {
	var lines []string
	m := harnessMonitor{adapter: HarnessPackages["codex-cli"], calls: 1, emit: func(e Event) { lines = append(lines, e.Description) }}
	response := ChatResult{ToolCalls: []ToolCall{{Function: ToolFunction{Name: "exec_command"}}}}
	m.progress(0, "bash", time.Millisecond, "", nil)
	m.observe(1, response, time.Second, "")
	m.calls = 2
	m.observe(2, response, time.Second, "")
	m.calls = 3
	m.progress(0, "bash", 11*time.Millisecond, "", nil)
	want := []string{
		"local:harness:1:bash_pending:1000:",
		"local:harness:1:bash:1",
		"local:harness:2:bash_pending:1000:",
		"local:harness:2:bash:11",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("tool progress = %q, want %q", lines, want)
	}
}

func TestCodexDeclineAndNonzeroExit(t *testing.T) {
	const events = `{"type":"item.completed","item":{"type":"command_execution","status":"declined","exit_code":0,"aggregated_output":"PRIVATE"}}
{"type":"item.completed","item":{"type":"command_execution","status":"failed","exit_code":1,"aggregated_output":"declined"}}
{"type":"item.completed","item":{"type":"agent_message","text":"blocked"}}
{"type":"turn.completed"}`
	var lines, codes []string
	m := harnessMonitor{adapter: HarnessPackages["codex-cli"], calls: 1, emit: func(e Event) {
		lines = append(lines, e.Description)
		if strings.HasPrefix(e.Text, "command_exit:") {
			codes = append(codes, e.Text)
		}
	}}
	_, err := readHarnessOutput(strings.NewReader(events), "codex-cli", m.progress)
	if err != nil {
		t.Fatal(err)
	}
	shell := ToolCall{Function: ToolFunction{Name: "exec_command"}}
	m.observe(1, ChatResult{ToolCalls: []ToolCall{shell, shell}}, time.Second, "")
	want := []string{"local:harness:1:bash_pending:1000:", "local:harness:1:bash_error::slot=0:declined", "local:harness:1:bash_pending:1000:", "local:harness:1:bash_error::slot=1"}
	if !slices.Equal(lines, want) || !slices.Equal(codes, []string{"command_exit:1"}) {
		t.Fatalf("unexpected decline frames %v or exit codes %v", lines, codes)
	}
}

func TestWindowsReadinessResponse(t *testing.T) {
	for input, want := range map[string]string{
		`{"id":1,"result":{"status":"ready"}}`:          "unconfirmed",
		`{"id":2,"result":{"status":"ready"}}`:          "ready",
		`{"id":2,"result":{"status":"notConfigured"}}`:  "notConfigured",
		`{"id":2,"result":{"status":"updateRequired"}}`: "updateRequired",
		`{"id":2,"result":{"status":"private path"}}`:   "unconfirmed",
		`{"id":2,"error":{"message":"private path"}}`:   "rpcError",
	} {
		if got := parseReadiness(strings.NewReader("{\"method\":\"notification\"}\n" + input)); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestShellReadinessDisclosure(t *testing.T) {
	for _, tt := range []struct {
		actions      []string
		status, want string
	}{
		{[]string{"bash_declined"}, "notConfigured", ""},
		{[]string{"bash_error", "bash"}, "notConfigured", ""},
		{[]string{"bash_error"}, "notConfigured", "local:harness:1:workspace::notConfigured"},
		{[]string{"bash_error", "bash_error"}, "updateRequired", "local:harness:2:workspace::updateRequired"},
		{[]string{"bash_error"}, "ready", ""},
		{[]string{"bash_error"}, "private value", ""},
	} {
		var got string
		m := harnessMonitor{emit: func(e Event) { got = e.Description }}
		for i, action := range tt.actions {
			m.complete(i+1, 0, action, 0, nil)
		}
		got = ""
		m.diagnoseShell(func() string {
			if slices.Contains(tt.actions, "bash") || !slices.Contains(tt.actions, "bash_error") {
				t.Fatal("unexpected probe")
			}
			return tt.status
		})
		if got != tt.want {
			t.Fatalf("%v: got %q, want %q", tt.actions, got, tt.want)
		}
	}
}

func TestPiAPIWaitAndPrivateErrors(t *testing.T) {
	home := t.TempDir()
	if _, err := piCommand(home, "http://127.0.0.1/v1", "test", 8192, false, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, "settings.json"))
	var settings struct {
		HTTPIdleTimeoutMs int
		Retry             struct {
			Enabled  bool
			Provider struct{ MaxRetries *int }
		}
	}
	if err != nil || json.Unmarshal(data, &settings) != nil || settings.HTTPIdleTimeoutMs != 630000 || settings.Retry.Enabled || settings.Retry.Provider.MaxRetries == nil || *settings.Retry.Provider.MaxRetries != 0 {
		t.Fatalf("unexpected API policy %s %v", data, err)
	}
	for message, want := range map[string]string{
		"UND_ERR_HEADERS_TIMEOUT": "заголовков",
		"UND_ERR_BODY_TIMEOUT":    "долгой паузы",
		"Request timed out.":      "время ожидания",
		"unknown":                 failedEvent.Error(),
	} {
		line := `{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"PRIVATE ` + message + `"}}`
		_, err := harnessOutput(strings.NewReader(line), "pi")
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatalf("unsafe or missing diagnostic %v", err)
		}
	}
}

func TestPiShellBudget(t *testing.T) {
	home := t.TempDir()
	args, err := piCommand(home, "http://127.0.0.1/v1", "test", 8192, false, true)
	i := slices.Index(args, "--extension")
	if err != nil || !slices.Contains(args, "--no-extensions") || i < 0 || i+1 >= len(args) || args[i+1] != filepath.Join(home, "shell-budget.mjs") {
		t.Fatal("missing isolated shell hook", args, err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to exercise the CLI hook")
	}
	const check = `import register from "./shell-budget.mjs";
    import assert from "node:assert/strict";
    let guard;
    register({on(name,fn){assert.equal(name,"tool_call");guard=fn;}});
    assert.equal(guard({toolName:"read",input:{}}),undefined);
    for(const toolName of ["bash","powershell"]){
        for(const timeout of [undefined,0,-1,"5",Infinity]){
            assert.equal(guard({toolName,input:{timeout}}).block,true);
        }
        for(const timeout of [1,1440]){
            const input={timeout};
            assert.equal(guard({toolName,input}),undefined);
            assert.equal(input.timeout,timeout);
        }
    }`
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", check)
	cmd.Dir = home
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
}

func TestPiSubmissionTools(t *testing.T) {
	for _, dataset := range []bool{true, false} {
		flags, err := piCommand(t.TempDir(), "http://127.0.0.1/v1", "test", 8192, dataset, false)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(flags, "--extension") {
			t.Fatal("unexpected hook on a non-API route")
		}
		i := slices.Index(flags, "--tools")
		if i < 0 || i+1 >= len(flags) {
			t.Fatal("missing tool list")
		}
		tools := flags[i+1]
		if dataset && tools != "read,write" || !dataset && (!strings.Contains(tools, "edit") || !strings.Contains(tools, "ls")) {
			t.Fatalf("dataset %v tools %s", dataset, tools)
		}
	}
}

func TestCodexWindowsWorkspace(t *testing.T) {
	for _, platform := range []string{"windows", "linux", "darwin"} {
		args := codexCommand("http://localhost:1111/v1", "local", 8192, platform)
		line := " " + strings.Join(args, " ") + " "
		if strings.Contains(line, " -c windows.sandbox=mxc ") != (platform == "windows") ||
			!strings.Contains(line, " --sandbox workspace-write ") ||
			!strings.Contains(line, " --ephemeral --ignore-user-config ") ||
			!strings.Contains(line, " -c features.plugins=false ") ||
			args[len(args)-1] != "-" {
			t.Fatalf("%s: unexpected isolated CLI arguments %v", platform, args)
		}
	}
}

func TestCodexCodeModeLiveResults(t *testing.T) {
	const stream = `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"custom_tool_call","namespace":"functions","name":"exec","input":"PRIVATE","call_id":"private-id"}]}}`
	result, err := decodeHarnessResponses(strings.NewReader(stream), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	m := harnessMonitor{adapter: HarnessPackages["codex-cli"], calls: 1, emit: func(e Event) {
		lines = append(lines, e.Description)
	}}
	// Feed real CLI event shapes before and after the proxy observation.
	out := harnessOutputState{progress: m.progress}
	d := codexDecoder{}
	consume := func(item string) {
		t.Helper()
		if err := d.consume([]byte(`{"type":"item.completed","item":`+item+`}`), &out); err != nil {
			t.Fatal(err)
		}
	}
	consume(`{"id":"a","type":"command_execution","command":"PRIVATE","exit_code":0,"status":"completed"}`)
	m.observe(1, result, time.Second, "")
	consume(`{"id":"b","type":"command_execution","exit_code":1,"status":"failed"}`)
	consume(`{"id":"c","type":"file_change","status":"completed"}`)
	want := []string{"local:harness:1:script:1000", "local:harness:1:bash", "local:harness:1:bash_error", "local:harness:1:edit"}
	if !slices.Equal(lines, want) || len(m.earlyTools)+len(m.pendingTools) != 0 {
		t.Fatal(lines, m.earlyTools, m.pendingTools)
	}
	m.calls++
	m.progress(0, "bash", time.Second, "", nil)
	m.observe(2, ChatResult{ToolCalls: []ToolCall{{Function: ToolFunction{Name: "exec_command"}}}}, time.Second, "")
	if !slices.Equal(lines[len(want):], []string{"local:harness:2:bash_pending:1000:", "local:harness:2:bash:1000"}) {
		t.Fatal(lines)
	}
}
