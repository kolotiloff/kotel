package localagent

import (
	"strings"
	"testing"
	"time"
)

func BenchmarkHarnessProtocol(b *testing.B) {
	for _, tc := range []struct{ id, event, end string }{
		{"opencode", `{"type":"tool_use","part":{"tool":"bash","state":{"status":"completed","time":{"start":100,"end":150}}}}`, `{"type":"text","part":{"text":"ok"}}
{"type":"step_finish","part":{"reason":"stop"}}`},
		{"qwen-code", `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"read_file"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}`, `{"type":"result","result":"ok"}`},
		{"pi", `{"type":"tool_execution_end","toolName":"bash","durationMs":200}`, `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"text","text":"ok"}]}}
{"type":"agent_settled"}`},
		{"codex-cli", `{"type":"item.started","item":{"type":"command_execution","id":"it"}}
{"type":"item.completed","item":{"type":"command_execution","id":"it","status":"completed"}}`, `{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}
{"type":"turn.completed"}`},
	} {
		b.Run(tc.id, func(b *testing.B) {
			data := strings.Repeat(tc.event+"\n", 100) + tc.end
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				a, err := readHarnessOutput(strings.NewReader(data), tc.id, func(int, string, time.Duration, string, *int) {})
				if err != nil || a.Text != "ok" {
					b.Fatal(err)
				}
			}
		})
	}
}
