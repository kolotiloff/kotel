package localagent

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceTiming(t *testing.T) {
	for _, ms := range []int{823, 0, -2, 500000} {
		raw := fmt.Sprintf(`{"choices":[{"message":{"content":"OK"},"finish_reason":"stop"}],"usage":{"kotel_agent_ms":%d,"completion_tokens":30}}`, ms)
		res, err := decodeNonStreamingResponse(strings.NewReader(raw), time.Now().Add(-time.Second), StreamCallbacks{})
		if err != nil {
			t.Fatal(err)
		}
		st, tel := newSessionMetrics(nil).observe(res.Usage, "report", nil, 0, 0)
		if st.TTFTMs != 0 || st != tel.Steps[0] {
			t.Fatal("unexpected buffered timing", st)
		}
		if ms == 823 {
			if st.AgentMs != 823 || st.RoundTripMs < 1000 {
				t.Fatal(st)
			}
		} else if st.AgentMs != 0 || st.RoundTripMs != 0 {
			t.Fatal("invalid elapsed time", st)
		}
	}
}
