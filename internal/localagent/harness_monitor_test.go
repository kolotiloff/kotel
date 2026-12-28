package localagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHarnessMonitorStream(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private" || r.URL.Path != "/v1/chat/completions" {
			t.Error("incorrect upstream route or credentials")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch hits.Add(1) {
		case 1:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"private","function":{"name":"read_file","arguments":"{\"file_path\":\"docs/test.txt\",\"body\":\"private\"}"}}]},"finish_reason":"tool_calls"}]}`)
		case 2:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"private"},"finish_reason":"stop"}]}`)
		default:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"incomplete"}}]}`)
			return
		}
		fmt.Fprintln(w, "data: {\"usage\":{\"prompt_tokens\":15,\"completion_tokens\":2},\"choices\":[]}\n\ndata: [DONE]")
	}))
	defer server.Close()
	var events []Event
	m := &harnessMonitor{adapter: HarnessPackages["qwen-code"], window: 4096, metrics: newSessionMetrics(nil), emit: func(e Event) { events = append(events, e) }}
	ep := EndpointConfig{BaseURL: server.URL + "/v1", APIKey: "private"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stop, err := m.start(ctx, &ep)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	client := NewOpenAIClient(ep)
	if ep.APIKey == "private" {
		t.Fatal("upstream key exposed")
	}
	resp, err := http.Post(ep.BaseURL+"/chat/completions", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 || hits.Load() != 0 {
		t.Fatal("unauthorized request forwarded")
	}
	chat := func() (ChatResult, error) {
		return client.StreamChat(ctx, ChatRequest{Model: "fixture"}, StreamCallbacks{})
	}
	result, err := chat()
	if err != nil || len(result.ToolCalls) != 1 || !strings.Contains(result.ToolCalls[0].Function.Arguments, "private") {
		t.Fatal("tool response changed", err)
	}
	result, err = chat()
	if err != nil || result.Text != "private" {
		t.Fatal("text response changed", err)
	}
	if _, err = chat(); err == nil {
		t.Fatal("accepted interrupted stream")
	}
	stop()
	if m.problem == "" || hits.Load() != 3 || len(events) != 7 {
		t.Fatalf("missing failure or replay: %q, %d, %d", m.problem, hits.Load(), len(events))
	}
	// A client can read [DONE] and start its next request before the
	// preceding handler publishes its counters. Check both streams.
	var starts []string
	var counters []Event
	for _, e := range events {
		if strings.Contains(e.Description, ":start") {
			starts = append(starts, e.Description)
		}
		if e.Type == "usage" {
			counters = append(counters, e)
		}
	}
	if len(starts) != 3 || !strings.HasPrefix(starts[0], "local:harness:1:start:") || starts[1] != "local:harness:2:start" || starts[2] != "local:harness:3:start" {
		t.Fatal("wrong request starts", starts)
	}
	raw, _ := json.Marshal(events)
	if strings.Contains(string(raw), "private") || !strings.Contains(string(raw), "docs/test.txt") {
		t.Fatal("unsafe or missing action")
	}
	if len(counters) != 2 {
		t.Fatal("missing usage", len(counters))
	}
	for i, event := range counters {
		tel := event.Telemetry
		if tel == nil || int(tel.Calls) != i+1 || len(tel.Steps) != i+1 || int(tel.PromptTokens) != 15*(i+1) || tel.ContextUsed != 17 || tel.ContextCapacity != 4096 || event.Usage == nil || event.Usage.PromptTokens != 15 || event.Usage.CompletionTokens != 2 {
			t.Fatal("wrong request/session usage", i, tel)
		}
	}
}

func TestHarnessMonitorLateObservation(t *testing.T) {
	for _, problem := range []harnessProblem{"", "interrupted"} {
		m := &harnessMonitor{calls: 2, metrics: newSessionMetrics(nil), emit: func(Event) {}}
		m.observe(2, ChatResult{}, time.Millisecond, problem)
		m.observe(1, ChatResult{ToolCalls: []ToolCall{{}}, Usage: UsageMetrics{PromptTokens: 12, CompletionTokens: 2}}, time.Second, "")
		if m.problem != problem || m.lastTool || m.lastReply != (problem == "") || m.usage.PromptTokens != 12 {
			t.Fatalf("late observation changed the latest outcome: %q %v %v %+v", m.problem, m.lastTool, m.lastReply, m.usage)
		}
	}
}

func TestHarnessMonitorActions(t *testing.T) {
	for raw, want := range map[string]string{`{"command":"(Get-Content private)"}`: "Get-Content", `{"command":"cm find changeset private"}`: "cm find", `{"command":"TOKEN=private cmd"}`: "", `{"command":"git show private"}`: "git show"} {
		if got := harnessTarget(".", "bash", raw); got != want {
			t.Fatal(got)
		}
	}
	if harnessTarget(".", "read", `{"filePath":"../private"}`) != "" {
		t.Fatal("outside target")
	}
	var diagnostics harnessDiagnostics
	_, _ = io.WriteString(&diagnostics, "ECONNRESET private")
	if diagnostics.problem == "" || strings.Contains(string(diagnostics.problem), "private") {
		t.Fatal(diagnostics.problem)
	}
	var elapsed time.Duration
	_, _ = readHarnessOutput(strings.NewReader(`{"type":"tool_use","part":{"tool":"bash","state":{"status":"completed","time":{"start":1000,"end":1350}}}}`), "opencode", func(_ int, _ string, d time.Duration, _ string, _ *int) { elapsed = d })
	if elapsed != 350*time.Millisecond {
		t.Fatal(elapsed)
	}
}

func TestHarnessMonitorFinishesAtDone(t *testing.T) {
	const stream = "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"usage\":{\"prompt_tokens\":8,\"completion_tokens\":1},\"choices\":[]}\n\ndata: [DONE]\n\n"
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, stream)
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	m := &harnessMonitor{metrics: newSessionMetrics(nil), emit: func(Event) {}}
	ep := EndpointConfig{BaseURL: server.URL + "/v1"}
	stop, err := m.start(context.Background(), &ep)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	req, err := http.NewRequest(http.MethodPost, ep.BaseURL+"/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+ep.APIKey)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || string(b) != stream {
		t.Fatalf("expected complete response without waiting for upstream EOF, got %d bytes: %v", len(b), err)
	}
	stop()
	if m.calls != 1 || m.usage.PromptTokens != 8 || m.problem != "" {
		t.Fatal("missing usage or repeated request")
	}
}

func TestPairedFailureSource(t *testing.T) {
	for _, tc := range []struct {
		paired       bool
		status       int
		origin, want string
	}{
		{true, 502, "transport", "Не удалось получить ответ по сети Котла (HTTP 502)"},
		{true, 502, "upstream", "Сервер в сети Котла вернул ошибку HTTP 502"},
		{true, 502, "private diagnostic", "Сервер модели вернул ошибку HTTP 502"},
		{false, 502, "transport", "Сервер модели вернул ошибку HTTP 502"},
		{true, 503, "transport", "Сервер модели вернул ошибку HTTP 503"},
	} {
		resp := &http.Response{StatusCode: tc.status, Header: make(http.Header)}
		resp.Header.Set(ModelGatewayHeader, tc.origin)
		if got := modelHTTPProblem(resp, tc.paired); string(got) != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

func TestGatewayFailureDuringLookupAndInference(t *testing.T) {
	for _, tc := range []struct{ mode, source, reason, want string }{
		{EndpointModeNetworkProxy, "transport", "", "Не удалось получить ответ по сети Котла (HTTP 502)"},
		{EndpointModeNetworkProxy, "transport", "private", "Не удалось получить ответ по сети Котла (HTTP 502)"},
		{EndpointModeNetworkProxy, "transport", "interrupted", "Соединение с удалённой моделью прервано (HTTP 502)"},
		{EndpointModeNetworkProxy, "transport", "timeout", "Истекло время ожидания удалённой модели (HTTP 502)"},
		{EndpointModeNetworkProxy, "transport", "network-changed", "Сеть Котла изменилась (HTTP 502)"},
		{EndpointModeNetworkProxy, "transport", "canceled", "Запрос к удалённой модели отменён (HTTP 502)"},
		{EndpointModeNetworkProxy, "transport", "untrusted", "Не удалось подтвердить подлинность сервера (HTTP 502)"},
		{EndpointModeNetworkProxy, "upstream", "timeout", "Сервер в сети Котла вернул ошибку HTTP 502"},
		{EndpointModeNetworkProxy, "private", "timeout", "Сервер модели вернул ошибку HTTP 502"},
		{EndpointModeManaged, "transport", "timeout", "Сервер модели вернул ошибку HTTP 502"},
	} {
		var lookup, chat atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/models":
				lookup.Add(1)
			case "/v1/chat/completions":
				chat.Add(1)
			default:
				t.Error("unexpected route")
			}
			w.Header().Set(ModelGatewayHeader, tc.source)
			w.Header().Set(ModelGatewayReasonHeader, tc.reason)
			http.Error(w, "private response", http.StatusBadGateway)
		}))
		ep := EndpointConfig{BaseURL: server.URL, Mode: tc.mode, Engine: EngineQwen4Fast}
		c := NewOpenAIClient(ep)
		_, err := c.RuntimeModel(context.Background(), ep, "test")
		if err != modelHTTPFailure("Не удалось получить список моделей. "+tc.want) || lookup.Load() != 1 || chat.Load() != 0 {
			t.Errorf("model lookup: %v", err)
		}
		_, err = c.StreamChat(context.Background(), ChatRequest{Model: "test"}, StreamCallbacks{})
		server.Close()
		if err != modelHTTPFailure(tc.want) || chat.Load() != 1 || lookup.Load() != 1 {
			t.Errorf("model request: %v", err)
		}
	}
}

func TestBenchmarkGatewayFailureStopsOnlyTheCLI(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "private upstream details", http.StatusBadGateway)
	}))
	defer server.Close()
	parent, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	child, abort := context.WithCancelCause(parent)
	defer abort(nil)
	m := &harnessMonitor{abort: abort, emit: func(Event) {}}
	ep := EndpointConfig{BaseURL: server.URL + "/v1"}
	stop, err := m.start(child, &ep)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	client := NewOpenAIClient(ep)
	for range 2 {
		if _, err := client.StreamChat(parent, ChatRequest{Model: "fixture"}, StreamCallbacks{}); err == nil {
			t.Fatal("accepted a failed request")
		}
	}
	stop()
	problem, ok := context.Cause(child).(harnessProblem)
	if !ok || problem != "Сервер модели вернул ошибку HTTP 502" || parent.Err() != nil || hits.Load() != 1 || m.calls != 1 {
		t.Fatalf("lost failure or repeated request: cause=%v parent=%v hits=%d steps=%d", problem, parent.Err(), hits.Load(), m.calls)
	}
}

func TestLongHarnessParallelToolProgress(t *testing.T) {
	var events []string
	m := harnessMonitor{adapter: HarnessPackages["qwen-code"], emit: func(e Event) { events = append(events, e.Description) }}
	for i := 1; i <= 160; i++ {
		m.calls = i
		a, b := fmt.Sprintf("private-a%d", i), fmt.Sprintf("private-b%d", i)
		result := ChatResult{ToolCalls: []ToolCall{{ID: a, Function: ToolFunction{Name: "read_file", Arguments: `{"file_path":"a.txt"}`}}, {ID: b, Function: ToolFunction{Name: "tool_call", Arguments: `{"name":"read_file","arguments":{"file_path":"b.txt","private":"hidden"}}`}}}}
		if i%2 == 0 {
			m.progress(1, "read_error", 12*time.Millisecond, b, nil)
		}
		m.observe(i, result, 2400*time.Millisecond, "")
		if i%2 != 0 {
			m.progress(1, "read_error", 12*time.Millisecond, b, nil)
		}
		m.progress(1, "read", 56*time.Millisecond, a, nil)
		for j, want := range []string{"read_pending:2400:a.txt", "read_pending:2400:b.txt", "read_error:12:slot=1", "read:56"} {
			n := (i-1)*4 + j
			if len(events) <= n || events[n] != fmt.Sprintf("local:harness:%d:%s", i, want) {
				t.Fatalf("step %d: %v", i, events[(i-1)*4:])
			}
		}
	}
}

func TestCodexStdinKeepsNextCommandSlot(t *testing.T) {
	var events []string
	m := harnessMonitor{adapter: HarnessPackages["codex-cli"], emit: func(e Event) { events = append(events, e.Description) }}
	for i, name := range []string{"exec_command", "write_stdin", "exec_command"} {
		m.calls = i + 1
		call := ToolCall{Function: ToolFunction{Name: name, Arguments: `{"chars":"private","session_id":42}`}}
		m.observe(m.calls, ChatResult{ToolCalls: []ToolCall{call}}, time.Second, "")
	}
	m.progress(0, "bash", time.Second, "", nil)
	m.progress(0, "bash_error", time.Second, "", nil)
	want := []string{"local:harness:1:bash_pending:1000:", "local:harness:2:stdin:1000", "local:harness:3:bash_pending:1000:", "local:harness:1:bash:1000", "local:harness:3:bash_error:1000"}
	if len(m.pendingTools) != 0 || strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatal(events)
	}
}

func TestHarnessOwnerCommandPreview(t *testing.T) {
	for _, owner := range []bool{true, false} {
		var events []Event
		m := harnessMonitor{adapter: HarnessPackages["qwen-code"], ownerCommands: owner, title: "Qwen Code", emit: func(e Event) { events = append(events, e) }}
		cases := []struct {
			raw, preview string
			inline       bool
		}{
			{`{"command":"python scripts/check.py --all","stdin":"PRIVATE"}`, "run_command python scripts/check.py --all", false},
			{`{"cmd":"python -c \"print(7)\""}`, `run_command python -c "print(7)"`, true},
			{`{"command":"python test.py --api-key PRIVATE"}`, "command_hidden", false},
			{`{"command":"echo ready\n  export LOGIN=PRIVATE"}`, "command_hidden", false},
			{`{"command":"env LOGIN=PRIVATE python run.py"}`, "command_hidden", false},
			{`{"command":"curl -u demo:PRIVATE example.test"}`, "command_hidden", false},
			{`{"command":"curl -u 'a b:PRIVATE' example.test"}`, "command_hidden", false},
			{`{"command":"curl --user=demo:PRIVATE example.test"}`, "command_hidden", false},
			{`{"command":"python -u worker.py"}`, "run_command python -u worker.py", false},
			{`{"command":"https://example.test/PRIVATE"}`, "command_hidden", false},
			{`{"command":"LOGIN=path/PRIVATE python test.py"}`, "command_hidden", false},
			{`{"command":"sudo env LOGIN=PRIVATE python test.py"}`, "command_hidden", false},
			{`{"command":"curl --proxy-user 'a b:PRIVATE' example.test"}`, "command_hidden", false},
			{`{"command":"TOKEN=PRIVATE python test.py"}`, "command_hidden", false},
			{`{"command":"curl https://user:PRIVATE@example.org"}`, "command_hidden", false},
			{`{"command":"echo $env:PRIVATE"}`, "command_hidden", false},
			{`{"command":"git status","description":"PRIVATE"}`, "run_command git status", false},
			{`{"command":"python -I -B -S -c \"import sys; value='PRIVATE'\""}`, "command_hidden", true},
			{`{"command":"python -B solve.py -c 1"}`, "run_command python -B solve.py -c 1", false},
			{`{"command":""}`, "", false},
		}
		for i, tc := range cases {
			f := ToolFunction{Name: "tool_call", Arguments: `{"name":"run_shell_command","arguments":` + tc.raw + `}`}
			m.observe(i+1, ChatResult{ToolCalls: []ToolCall{{Function: f}}}, time.Second, "")
		}
		if len(events) != len(cases) {
			t.Fatal(len(events))
		}
		for i, e := range events {
			text := m.title
			if owner && cases[i].preview != "" {
				text = cases[i].preview
			}
			if cases[i].inline != strings.HasSuffix(e.Description, ":python -c") {
				t.Fatalf("unexpected inline mode for event %d: %s", i, e.Description)
			}
			if e.Text != text || strings.Contains(e.Description, "PRIVATE") || strings.Contains(e.Description, "scripts/check") {
				t.Fatalf("owner %t event %d: %+v", owner, i, e)
			}
		}
	}
}

func TestQwenRepeatedPrefix(t *testing.T) {
	opts := RunOptions{HarnessVersion: "0.30.0"}
	opts.Snapshot.Endpoint = EndpointConfig{Engine: EngineQwen4Fast, Mode: EndpointModeNetworkProxy}
	newObserver := qwenReplyObserver(opts)
	for _, tc := range []struct{ a, b, tail, cli, want string }{
		{"6", "6,", "DATA", "6,DATA", "66,DATA"},
		{"ab", "abc", "def", "abcdef", "ababcdef"},
		{"ё", "ёж", "ик", "ёжик", "ёёжик"},
		{"6", "6,", "DATA", "66,DATA", "66,DATA"},
		{"6", "6,", "DATA", "6,OTHER", "6,OTHER"},
		{"6", "6", ",DATA", "6,DATA", "6,DATA"},
		{"66", ",", "DATA", "6,DATA", "6,DATA"},
		{"6", "6,", "DATA\nKOTEL_IMAGES []", "6,DATA\nKOTEL_IMAGES []", "6,DATA\nKOTEL_IMAGES []"},
	} {
		o := newObserver()
		o.delta(tc.a)
		o.delta(tc.b)
		o.delta(tc.tail)
		got := tc.cli
		if repair := o.correction(tc.a + tc.b + tc.tail); repair != nil {
			got = repair(got)
		}
		if got != tc.want {
			t.Errorf("%+v got %q", tc, got)
		}
	}
	opts.HarnessVersion = "0.31.0"
	if qwenReplyObserver(opts) != nil {
		t.Fatal("unverified version")
	}
	opts.HarnessVersion = "0.30.0"
	opts.Snapshot.Endpoint.Engine = "llama.cpp"
	if qwenReplyObserver(opts) != nil {
		t.Fatal("unverified engine")
	}
}

func TestQwenCheckOnlySuccessfulLastReply(t *testing.T) {
	const prefix = "data: " + `{"choices":[{"delta":{"content":"x"}}]}` + "\n\ndata: " + `{"choices":[{"delta":{"content":"xy"}}]}` + "\n\n"
	const tool = "data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"id","function":{"name":"read_file","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n"
	const end = "data: [DONE]\n\n"
	for _, tc := range []struct {
		step           int
		stream         string
		expect, failed bool
	}{
		{2, prefix + end, true, false}, {1, prefix + end, false, false}, {2, prefix + tool + end, false, false}, {2, prefix, false, true},
	} {
		m := harnessMonitor{calls: 2, newReplyObserver: func() harnessReplyObserver { return &qwenPrefix{} }}
		_, err := m.decodeStream(strings.NewReader(tc.stream), time.Now(), tc.step)
		if (err != nil) != tc.failed || (m.correctReply != nil) != tc.expect {
			t.Errorf("step %d error %v, correction %t", tc.step, err, m.correctReply != nil)
		}
	}
}

func TestHarnessDiagnosticsAcrossWrites(t *testing.T) {
	for _, marker := range []string{"context_length_exceeded", "ContextOverflowError", "ECONNREFUSED", "ECONNRESET", "socket hang up", "heap out of memory"} {
		var whole harnessDiagnostics
		_, _ = io.WriteString(&whole, marker)
		if whole.problem == "" {
			t.Fatal("missing category", marker)
		}
		for i := 1; i < len(marker); i++ {
			var split harnessDiagnostics
			_, _ = io.WriteString(&split, "private "+marker[:i])
			_, _ = split.Write(nil)
			_, _ = io.WriteString(&split, marker[i:]+" private")
			if split.problem != whole.problem || strings.Contains(fmt.Sprint(split), "private") {
				t.Fatalf("marker %s split at %d: %q", marker, i, split.problem)
			}
		}
		var single harnessDiagnostics
		for _, b := range []byte(marker) {
			_, _ = single.Write([]byte{b})
		}
		if single.problem != whole.problem {
			t.Fatal("byte stream", marker)
		}
	}
	var unrelated harnessDiagnostics
	for _, chunk := range []string{"ECONN", "\nRESET", " private"} {
		_, _ = io.WriteString(&unrelated, chunk)
	}
	if unrelated.problem != "" || strings.Contains(fmt.Sprint(unrelated), "private") {
		t.Fatal("unrelated fragments were combined or retained")
	}
}
