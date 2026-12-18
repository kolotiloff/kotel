// Package localagent implements Kotel's built-in Go harness for local and
// self-hosted OpenAI-compatible models (llama.cpp, qwen4_fast/NInfer, Strata,
// Ollama, or any custom endpoint).
package localagent

import (
	"encoding/json"
	"strings"
	"time"
)

const CodexWorkspaceEndpoint = "workspace-codex-"

// NativeEndpoint is distinct from the retired per-decision protocol.
func NativeEndpoint(provider, network string) string {
	return "native-agent-" + provider + "-" + network
}

// WorkspaceEndpoint binds the selected CLI and the current personal network.
func WorkspaceEndpoint(provider, broker string) string {
	return "workspace-" + provider + "-" + broker
}

const (
	LoadManual         = "manual"
	LoadOnDemand       = "on_demand"
	LoadOnDemandIdle   = "on_demand_idle"
	DefaultIdleMinutes = 5

	EngineLlamaCpp  = "llama.cpp"
	EngineQwen4Fast = "qwen4_fast"
	EngineStrata    = "strata"
	EngineOllama    = "ollama"
	EngineCustom    = "custom"

	EffortLow    = "low"
	EffortMedium = "medium"
	EffortHigh   = "high"

	MemoryVRAM      = "vram"
	MemoryVRAMKVRAM = "vram+kv-ram"
	MemoryVRAMRAM   = "vram+ram"
	MemoryRAM       = "ram"

	EndpointModeManaged      = "managed"
	EndpointModeRemote       = "remote"
	EndpointModeNetworkProxy = "network_proxy"

	ShareScopeLocal     = "local"
	ShareScopeMyNetwork = "my_network"
	ShareScopeTeam      = "team"
	ShareScopeAll       = "all"
)

// ValidShareScope is strict for commands. Never infer access from a typo.
func ValidShareScope(scope string) bool {
	switch scope {
	case ShareScopeLocal, ShareScopeMyNetwork, ShareScopeTeam, ShareScopeAll:
		return true
	}
	return false
}

// NormalizeShareScope returns a canonical sharing scope, migrating legacy
// boolean SharedWithNetwork=true to ShareScopeMyNetwork.
func NormalizeShareScope(scope string, legacyShared bool) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case ShareScopeMyNetwork:
		return ShareScopeMyNetwork
	case ShareScopeTeam:
		return ShareScopeTeam
	case ShareScopeAll:
		return ShareScopeAll
	case ShareScopeLocal:
		return ShareScopeLocal
	default:
		if legacyShared {
			return ShareScopeMyNetwork
		}
		return ShareScopeLocal
	}
}

// AllowsMyNetwork reports whether a share scope permits access from paired
// computers in My Network.
func AllowsMyNetwork(scope string) bool {
	s := NormalizeShareScope(scope, false)
	return s == ShareScopeMyNetwork || s == ShareScopeAll
}

// AllowsTeam reports whether a share scope permits access from Team members.
func AllowsTeam(scope string) bool {
	s := NormalizeShareScope(scope, false)
	return s == ShareScopeTeam || s == ShareScopeAll
}

// FormatNetworkEndpointID encodes a remote peer and its endpoint ID into a
// local reference ID used by agents backed by a shared network model.
func FormatNetworkEndpointID(peer, endpointID string) string {
	return "net:" + strings.TrimSpace(peer) + ":" + strings.TrimSpace(endpointID)
}

// ParseNetworkEndpointID decodes "net:<peer>:<endpoint_id>".
func ParseNetworkEndpointID(id string) (peer, endpointID string, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(id), "net:")
	if !found {
		return "", "", false
	}
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", false
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
}

// EffortPreset retains legacy work profiles for existing agents and runs.
// Its ID does not establish reasoning support on the endpoint.
type EffortPreset struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	MaxSteps       int    `json:"max_steps"`
	StepTimeoutS   int    `json:"step_timeout_s,omitempty"`
	RequireTests   bool   `json:"require_tests,omitempty"`
	RequireDiffRev bool   `json:"require_diff_review,omitempty"`
}

// DefaultEffortPresets provides the original work limits for older settings.
func DefaultEffortPresets() []EffortPreset {
	return []EffortPreset{
		{ID: EffortLow, Name: "Low", MaxSteps: 20, StepTimeoutS: 60, RequireTests: false, RequireDiffRev: false},
		{ID: EffortMedium, Name: "Medium", MaxSteps: 50, StepTimeoutS: 120, RequireTests: true, RequireDiffRev: false},
		{ID: EffortHigh, Name: "High", MaxSteps: 100, StepTimeoutS: 180, RequireTests: true, RequireDiffRev: true},
	}
}

// ParseAgentEffortSelector splits "<agentID>[effort=<preset>]" into agentID
// and preset ID. If no suffix is present, effort is empty.
func ParseAgentEffortSelector(selector string) (string, string) {
	selector = strings.TrimSpace(selector)
	idx := strings.Index(selector, "[effort=")
	if idx <= 0 || !strings.HasSuffix(selector, "]") {
		return selector, ""
	}
	agentID := strings.TrimSpace(selector[:idx])
	effort := strings.TrimSpace(selector[idx+len("[effort=") : len(selector)-1])
	return agentID, effort
}

// EndpointConfig describes one local or remote OpenAI-compatible model server.
type EndpointConfig struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Mode               string         `json:"mode,omitempty"` // "managed" (local file) or "remote" (external API URL)
	BaseURL            string         `json:"base_url,omitempty"`
	APIKey             string         `json:"api_key,omitempty"`
	Model              string         `json:"model,omitempty"`
	ModelPath          string         `json:"model_path,omitempty"`
	Engine             string         `json:"engine"`
	EnginePath         string         `json:"engine_path,omitempty"`
	AllowTextToolCalls bool           `json:"allow_text_tool_calls,omitempty"`
	ContextWindow      int            `json:"context_window,omitempty"`
	MemoryMode         string         `json:"memory_mode,omitempty"`
	ExtraArgs          string         `json:"extra_args,omitempty"`
	ReasoningLevels    string         `json:"reasoning_levels,omitempty"`
	EffortPresets      []EffortPreset `json:"effort_presets,omitempty"`
	SharedWithNetwork  bool           `json:"shared_with_network,omitempty"`
	ShareScope         string         `json:"share_scope,omitempty"`
	LoadPolicy         string         `json:"load_policy,omitempty"`
	IdleMinutes        int            `json:"idle_minutes,omitempty"`
	AutoLoadBlocked    bool           `json:"auto_load_blocked,omitempty"`
	Computer           string         `json:"computer,omitempty"`
}

// A manual stop overrides the saved policy until the next explicit load.
func (ep EndpointConfig) CanAutoLoad() bool {
	return !ep.AutoLoadBlocked && (ep.LoadPolicy == "" || ep.LoadPolicy == LoadOnDemand || ep.LoadPolicy == LoadOnDemandIdle)
}

func (ep EndpointConfig) IdleTimeout() time.Duration {
	if ep.Mode == EndpointModeManaged && ep.LoadPolicy == LoadOnDemandIdle {
		return time.Duration(ep.IdleMinutes) * time.Minute
	}
	return 0
}

// AgentConfig describes one named local agent backed by a model endpoint.
type AgentConfig struct {
	DefaultHarness  bool   `json:"default_harness,omitempty"`
	Harness         string `json:"harness,omitempty"`
	ID              string `json:"id"`
	Name            string `json:"name"`
	EndpointID      string `json:"endpoint_id"`
	Model           string `json:"model,omitempty"`
	Disabled        bool   `json:"disabled,omitempty"`
	ReadOnly        bool   `json:"read_only,omitempty"`
	Effort          string `json:"effort,omitempty"` // Legacy harness preset.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	Checks          string `json:"checks,omitempty"`
	Instructions    string `json:"instructions,omitempty"`
	MaxSteps        int    `json:"max_steps,omitempty"`
	// Distinguishes a deliberate limit (including 50) or an explicit blank
	// from the older form, which saved 50 even when no limit was selected.
	StepLimitSet bool `json:"step_limit_set,omitempty"`
	StepTimeoutS int  `json:"step_timeout_s,omitempty"`
}

// TaskSnapshot freezes the agent and endpoint settings chosen when a task is
// created so renaming an agent or changing its model does not alter resumed runs.
type TaskSnapshot struct {
	// Previous snapshots intentionally retain the original combined selector.
	IndependentReasoning bool           `json:"independent_reasoning,omitempty"`
	Agent                AgentConfig    `json:"agent"`
	Endpoint             EndpointConfig `json:"endpoint"`
}

// EffectiveModel returns the agent's model override or the endpoint's default.
func (s TaskSnapshot) EffectiveModel() string {
	if m := strings.TrimSpace(s.Agent.Model); m != "" {
		return m
	}
	return strings.TrimSpace(s.Endpoint.Model)
}

// EffortProfile holds effective work limits and the optional model request.
type EffortProfile struct {
	Effort         string
	MaxSteps       int
	MaxRepeats     int
	StepTimeout    time.Duration
	RequireTests   bool
	RequireDiffRev bool
}

// NormalizeEffort trims and lowercases an effort preset ID (defaulting to medium).
// Custom preset IDs (e.g. "extra_high") are preserved.
func NormalizeEffort(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return EffortMedium
	}
	return v
}

// ResolveEffortProfile resolves the concrete EffortProfile for a TaskSnapshot,
// checking custom EffortPresets on the endpoint before falling back to defaults.
func ResolveEffortProfile(snap TaskSnapshot) EffortProfile {
	p := harnessProfile(snap)
	if snap.IndependentReasoning {
		p.Effort = snap.Agent.ReasoningEffort
	}
	if checks := snap.Agent.Checks; checks != "" {
		p.RequireTests = checks == "tests" || checks == "both"
		p.RequireDiffRev = checks == "diff" || checks == "both"
	}
	return p
}

func harnessProfile(snap TaskSnapshot) EffortProfile {
	want := NormalizeEffort(snap.Agent.Effort)
	for _, pr := range snap.Endpoint.EffortPresets {
		if strings.EqualFold(strings.TrimSpace(pr.ID), want) {
			steps := pr.MaxSteps
			if snap.Agent.MaxSteps > 0 {
				steps = snap.Agent.MaxSteps
			}
			if steps <= 0 {
				steps = 50
			}
			timeoutS := pr.StepTimeoutS
			if snap.Agent.StepTimeoutS > 0 {
				timeoutS = snap.Agent.StepTimeoutS
			}
			if timeoutS <= 0 {
				timeoutS = 120
			}
			return EffortProfile{
				Effort:         want,
				MaxSteps:       steps,
				MaxRepeats:     3,
				StepTimeout:    time.Duration(timeoutS) * time.Second,
				RequireTests:   pr.RequireTests,
				RequireDiffRev: pr.RequireDiffRev,
			}
		}
	}
	return ProfileForEffort(want, snap.Agent.MaxSteps, snap.Agent.StepTimeoutS)
}

// ProfileForEffort returns the harness limits for the requested effort level.
func ProfileForEffort(effort string, maxStepsOverride, stepTimeoutOverrideS int) EffortProfile {
	var p EffortProfile
	switch NormalizeEffort(effort) {
	case EffortLow:
		p = EffortProfile{
			Effort:         EffortLow,
			MaxSteps:       8,
			MaxRepeats:     2,
			StepTimeout:    60 * time.Second,
			RequireTests:   false,
			RequireDiffRev: false,
		}
	case EffortHigh:
		p = EffortProfile{
			Effort:         EffortHigh,
			MaxSteps:       30,
			MaxRepeats:     3,
			StepTimeout:    180 * time.Second,
			RequireTests:   true,
			RequireDiffRev: true,
		}
	default:
		p = EffortProfile{
			Effort:         EffortMedium,
			MaxSteps:       15,
			MaxRepeats:     3,
			StepTimeout:    120 * time.Second,
			RequireTests:   true,
			RequireDiffRev: false,
		}
	}
	if maxStepsOverride > 0 {
		p.MaxSteps = maxStepsOverride
	}
	if stepTimeoutOverrideS > 0 {
		p.StepTimeout = time.Duration(stepTimeoutOverrideS) * time.Second
	}
	return p
}

// Message is one OpenAI-compatible chat message stored in append-only history.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ToolCall is a single validated function call emitted by the model.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

// ToolFunction names the tool and its raw JSON arguments.
type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDef is a deterministic OpenAI function tool schema. Using structs and
// ordered slices avoids Go map-iteration jitter so prefix KV-caching stays warm.
type ToolDef struct {
	Type     string          `json:"type"`
	Function ToolFunctionDef `json:"function"`
}

// ToolFunctionDef describes one tool's name, description and JSON schema.
type ToolFunctionDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// UsageMetrics records token usage and speed from one or more model calls.
// ReasoningTokens counts only reported subsets of completion tokens.
// RequestMs sums observed request durations, including transport and streaming.
// Concurrent requests can overlap, so the sum is not wall time.
type UsageMetrics struct {
	ReasoningTokens  int64   `json:"reasoning_tokens,omitempty"`
	RequestMs        int64   `json:"request_ms,omitempty"`
	AgentMs          int64   `json:"agent_ms,omitempty"`
	RoundTripMs      int64   `json:"round_trip_ms,omitempty"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CachedTokens     int64   `json:"cached_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TTFTMs           int64   `json:"ttft_ms,omitempty"`
	TokensPerSec     float64 `json:"tokens_per_sec,omitempty"`
}

// Add accumulates token counts from another usage snapshot.
func (u *UsageMetrics) Add(other UsageMetrics) {
	u.PromptTokens += other.PromptTokens
	u.CachedTokens += other.CachedTokens
	u.CompletionTokens += other.CompletionTokens
	u.ReasoningTokens += other.ReasoningTokens
	u.RequestMs += other.RequestMs
	if other.TokensPerSec > 0 {
		u.TokensPerSec = other.TokensPerSec
	}
	if other.TTFTMs > 0 && u.TTFTMs == 0 {
		u.TTFTMs = other.TTFTMs
	}
}

// ContextBreakdown estimates how the current context window is split by category.
type ContextBreakdown struct {
	Tools     int64 `json:"tools,omitempty"`
	Assistant int64 `json:"assistant,omitempty"`
	Skills    int64 `json:"skills,omitempty"`
	System    int64 `json:"system,omitempty"`
	User      int64 `json:"user,omitempty"`
}

// StepTelemetry records speed, latency, and token metrics for one model call.
type StepTelemetry struct {
	ReasoningTokens int64   `json:"reasoning_tokens,omitempty"`
	RequestMs       int64   `json:"request_ms,omitempty"`
	AgentMs         int64   `json:"agent_ms,omitempty"`
	RoundTripMs     int64   `json:"round_trip_ms,omitempty"`
	Step            int     `json:"step"`
	Action          string  `json:"action"`
	TokensPerSec    float64 `json:"tokens_per_sec,omitempty"`
	TTFTMs          int64   `json:"ttft_ms,omitempty"`
	PromptTokens    int64   `json:"prompt_tokens,omitempty"`
	CachedTokens    int64   `json:"cached_tokens,omitempty"`
	OutputTokens    int64   `json:"output_tokens,omitempty"`
	CacheHitPercent float64 `json:"cache_hit_percent,omitempty"`
}

// TaskTelemetry holds live and final per-session speed, usage, context breakdown,
// and per-step metrics for a single task.
type TaskTelemetry struct {
	ReasoningTokens int64 `json:"reasoning_tokens,omitempty"`
	RequestMs       int64 `json:"request_ms,omitempty"`
	// The active invocation's budget excludes compactions and the final summary.
	RunSteps        int               `json:"run_steps,omitempty"`
	StepLimit       int               `json:"step_limit,omitempty"`
	TokensPerSec    float64           `json:"tokens_per_sec,omitempty"`
	AvgTokensPerSec float64           `json:"avg_tokens_per_sec,omitempty"`
	TTFTMs          int64             `json:"ttft_ms,omitempty"`
	CacheHitPercent float64           `json:"cache_hit_percent,omitempty"`
	Calls           int               `json:"calls,omitempty"`
	PromptTokens    int64             `json:"prompt_tokens,omitempty"`
	CachedTokens    int64             `json:"cached_tokens,omitempty"`
	OutputTokens    int64             `json:"output_tokens,omitempty"`
	ContextUsed     int64             `json:"context_used,omitempty"`
	ContextCapacity int64             `json:"context_capacity,omitempty"`
	Breakdown       *ContextBreakdown `json:"breakdown,omitempty"`
	Steps           []StepTelemetry   `json:"steps,omitempty"`
}

// Event is a JSON line emitted by the local worker to Kotel's supervisor.
type Event struct {
	Type        string         `json:"type"`
	SessionID   string         `json:"session_id,omitempty"`
	Model       string         `json:"model,omitempty"`
	Title       string         `json:"title,omitempty"`
	Text        string         `json:"text,omitempty"`
	Description string         `json:"description,omitempty"`
	Usage       *UsageMetrics  `json:"usage,omitempty"`
	Telemetry   *TaskTelemetry `json:"telemetry,omitempty"`
	Failure     string         `json:"failure,omitempty"`
}

// ProbeResult reports the outcome of testing a model server connection and
// verifying actual tool-call execution.
type ProbeResult struct {
	OK            bool     `json:"ok"`
	Models        []string `json:"models,omitempty"`
	SelectedModel string   `json:"selected_model,omitempty"`
	ToolCallingOK bool     `json:"tool_calling_ok"`
	TTFTMs        int64    `json:"ttft_ms,omitempty"`
	TokensPerSec  float64  `json:"tokens_per_sec,omitempty"`
	Error         string   `json:"error,omitempty"`
}
