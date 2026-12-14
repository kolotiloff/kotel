//go:build !kotel_harness_check || !kotel_window_check

package localagent

// NativeCheckWindow leaves saved settings untouched in regular builds.
func NativeCheckWindow(ep EndpointConfig) int { return ep.ContextWindow }
