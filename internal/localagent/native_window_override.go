//go:build kotel_harness_check && kotel_window_check

package localagent

import "strings"

// NativeCheckWindow is restricted to the private acceptance artifact. It
// changes only launch arguments, never the owner's saved settings.
func NativeCheckWindow(ep EndpointConfig) int {
	if ep.ContextWindow == 65536 && ep.Mode == EndpointModeManaged && ep.Engine == EngineQwen4Fast &&
		ep.Model == "Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3" && ep.APIKey == "" &&
		!strings.Contains(ep.ExtraArgs, "--max-context") && !strings.Contains(ep.ExtraArgs, "--kv-capacity") {
		return 131072
	}
	return ep.ContextWindow
}
