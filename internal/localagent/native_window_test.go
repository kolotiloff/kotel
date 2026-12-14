//go:build kotel_harness_check && kotel_window_check

package localagent

import "testing"

func TestNativeWindowScope(t *testing.T) {
	ep := EndpointConfig{Mode: EndpointModeManaged, Engine: EngineQwen4Fast, ContextWindow: 65536, Model: "Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3"}
	if NativeCheckWindow(ep) != 131072 {
		t.Fatal("target")
	}
	for _, edit := range []func(*EndpointConfig){
		func(e *EndpointConfig) { e.Model = "other" },
		func(e *EndpointConfig) { e.Mode = EndpointModeNetworkProxy },
		func(e *EndpointConfig) { e.Engine = EngineLlamaCpp },
		func(e *EndpointConfig) { e.ContextWindow = 8192 },
		func(e *EndpointConfig) { e.ExtraArgs = "--kv-capacity 8192" },
	} {
		other := ep
		edit(&other)
		if NativeCheckWindow(other) != other.ContextWindow {
			t.Fatal("changed unrelated settings")
		}
	}
}
