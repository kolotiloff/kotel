package localagent

import (
	"strings"
	"testing"
)

func TestOpenAIHarnessEffort(t *testing.T) {
	for _, responses := range []bool{false, true} {
		in := `{"model":"gpt-6-luna","tools":[{"type":"function","name":"read"}]}`
		if responses {
			in = `{"model":"gpt-6-luna","tools":[{"type":"namespace"},{"type":"web_search"},{"type":"function","name":"read"}],"reasoning":{"effort":"medium"}}`
		}
		b, e := openAIHarnessBody(strings.NewReader(in), "gpt-6-luna", "high", responses)
		if e != nil || strings.Contains(string(b), "web_search") || strings.Contains(string(b), "namespace") || !strings.Contains(string(b), `"read"`) || !strings.Contains(string(b), `"high"`) {
			t.Fatal(string(b), e)
		}
		if _, e = openAIHarnessBody(strings.NewReader(in), "other", "high", responses); e == nil {
			t.Fatal("changed model")
		}
	}
	if _, e := openAIHarnessBody(strings.NewReader(`{"model":"gpt-6-luna","input":[]}`), "gpt-6-luna", "high", true); e != nil {
		t.Fatal(e)
	}
}
