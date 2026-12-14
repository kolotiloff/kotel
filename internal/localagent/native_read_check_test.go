//go:build kotel_harness_check

package localagent

import (
	"context"
	"path/filepath"
	"testing"
)

func TestReadCheckScope(t *testing.T) {
	const command = `{"run":1,"task":"/harness-check qwen3 read"}`
	o := RunOptions{FullAccess: true, OwnerChat: true, JournalPath: filepath.Join(t.TempDir(), "session")}
	o.Snapshot.Agent.Harness = "opencode"
	for _, tc := range []struct {
		brief   string
		handled bool
	}{
		{command, true},
		{`{"run":1,"task":"/harness-check qwen4 ninfer read"}`, true},
		{`{"run":1,"task":"/harness-check qwen4 ninfer absolute"}`, true},
		{`{"run":1,"task":"/harness-check qwen4 ninfer read more"}`, false},
		{`{"run":1,"task":"please /harness-check qwen3 read"}`, false},
		{`{"run":1,"task":"/harness-check qwen3 read extra"}`, false},
		{`{"run":1,"title":"/harness-check qwen3 read"}`, false},
		{`{"run":2,"task":"/harness-check qwen3 read"}`, true},
	} {
		_, handled, err := compareNativeReads(context.Background(), o, nil, "", "unrelated", tc.brief, nil)
		if handled != tc.handled || handled != (err != nil) {
			t.Fatal(tc.brief, handled, err)
		}
	}
}

func TestNInferReadEndpoint(t *testing.T) {
	ep := EndpointConfig{BaseURL: "http://127.0.0.1:9000/v1", Engine: EngineQwen4Fast, Mode: EndpointModeManaged, Model: "Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3"}
	const id = "qwen4-35b-a3b"
	if !acceptsReadEndpoint(ep, id, true) || acceptsReadEndpoint(ep, id, false) || acceptsReadEndpoint(ep, "unrelated", true) {
		t.Fatal("runtime selection")
	}
	for _, change := range []func(*EndpointConfig){
		func(x *EndpointConfig) { x.Mode = EndpointModeNetworkProxy },
		func(x *EndpointConfig) { x.Engine = EngineLlamaCpp },
		func(x *EndpointConfig) { x.Model = id },
		func(x *EndpointConfig) { x.BaseURL = "http://example.invalid:9000/v1" },
		func(x *EndpointConfig) { x.APIKey = "private" },
	} {
		bad := ep
		change(&bad)
		if acceptsReadEndpoint(bad, id, true) {
			t.Fatal("unexpected endpoint accepted")
		}
	}
	ep.Engine = EngineLlamaCpp
	ep.Model = "Qwen3-4B-Q4_K_M"
	if !acceptsReadEndpoint(ep, ep.Model, false) || acceptsReadEndpoint(ep, ep.Model, true) {
		t.Fatal("Qwen 3 selection")
	}
}
