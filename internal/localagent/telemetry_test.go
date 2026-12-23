package localagent

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReportedReasoningSubset(t *testing.T) {
	const usage = `"usage":{"prompt_tokens":20,"completion_tokens":8,"completion_tokens_details":{"reasoning_tokens":5}}`
	const chat = `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],` + usage + `}`
	const sse = `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}` + "\ndata: {" + usage + "}\ndata: {" + usage + "}\ndata: [DONE]\n"
	const response = `data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":20,"output_tokens":8,"output_tokens_details":{"reasoning_tokens":5}}}}`
	check := func(r ChatResult, err error) {
		t.Helper()
		if err != nil || r.Usage.CompletionTokens != 8 || r.Usage.ReasoningTokens != 5 {
			t.Fatalf("%+v %v", r.Usage, err)
		}
	}
	check(decodeNonStreamingResponse(strings.NewReader(chat), time.Now(), StreamCallbacks{}))
	check(decodeSSEStream(strings.NewReader(sse), time.Now(), StreamCallbacks{}))
	check(decodeHarnessResponses(strings.NewReader(response), time.Now()))
	for _, bad := range []string{"-1", "9", "null", `"unknown"`} {
		source := strings.Replace(chat, `"reasoning_tokens":5`, `"reasoning_tokens":`+bad, 1)
		r, err := decodeNonStreamingResponse(strings.NewReader(source), time.Now(), StreamCallbacks{})
		if err != nil || r.Text != "ok" || r.Usage.ReasoningTokens != 0 {
			t.Fatalf("%s: %+v %v", bad, r, err)
		}
	}
}

func TestRequestMetricsResume(t *testing.T) {
	old := StepTelemetry{Step: 1, OutputTokens: 10}
	raw, _ := json.Marshal(old)
	if strings.Contains(string(raw), "reasoning_tokens") || strings.Contains(string(raw), "request_ms") {
		t.Fatal(string(raw))
	}
	u := UsageMetrics{PromptTokens: 12, CompletionTokens: 8, ReasoningTokens: 5, RequestMs: 315}
	m := newSessionMetrics([]StepTelemetry{old})
	st, _ := m.observe(u, "first", nil, 0, 4096)
	if st.RequestMs != 315 || st.ReasoningTokens != 5 {
		t.Fatal(st)
	}
	var snapshot *TaskTelemetry
	monitor := harnessMonitor{calls: 1, metrics: newSessionMetrics(m.steps), window: 4096, emit: func(e Event) {
		if e.Telemetry != nil {
			snapshot = e.Telemetry
		}
	}}
	monitor.observe(1, ChatResult{Usage: UsageMetrics{PromptTokens: 11, CompletionTokens: 7, ReasoningTokens: 2}}, 235*time.Millisecond, "")
	if snapshot == nil || snapshot.RequestMs != 550 || snapshot.ReasoningTokens != 7 || snapshot.OutputTokens != 25 || snapshot.ContextUsed != 18 || snapshot.Steps[2].RequestMs != 235 {
		t.Fatalf("%+v", snapshot)
	}
	u.Add(monitor.usage)
	if u.RequestMs != 550 || u.CompletionTokens != 15 || u.ReasoningTokens != 7 {
		t.Fatal(u)
	}
}

func TestAPIRequestSpeedCorrectsBufferedAndSavedMeasurements(t *testing.T) {
	telemetry := TaskTelemetry{TokensPerSec: 131289, AvgTokensPerSec: 131289, Steps: []StepTelemetry{
		{OutputTokens: 200, RequestMs: 2000, TokensPerSec: 131289},
		{OutputTokens: 150, RequestMs: 3000, TokensPerSec: 150000},
		{OutputTokens: 20, TokensPerSec: 20000},
	}}
	telemetry.UseAPIRequestSpeed()
	if telemetry.Steps[0].TokensPerSec != 100 || telemetry.Steps[1].TokensPerSec != 50 ||
		telemetry.Steps[2].TokensPerSec != 0 || telemetry.TokensPerSec != 0 || telemetry.AvgTokensPerSec != 75 {
		t.Fatalf("wrong API request speeds: %+v", telemetry)
	}
}
