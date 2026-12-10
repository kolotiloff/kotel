// Package localagent implements Kotel's built-in Go harness for local and
// self-hosted OpenAI-compatible models (llama.cpp, qwen4_fast/NInfer, Strata,
// Ollama, or any custom endpoint).
package localagent

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	EngineLlamaCpp  = "llama.cpp"
	EngineQwen4Fast = "qwen4_fast"
	EngineStrata    = "strata"
	EngineOllama    = "ollama"
	EngineCustom    = "custom"

	EffortLow    = "low"
	EffortMedium = "medium"
	EffortHigh   = "high"

	MemoryVRAM    = "vram"
	MemoryVRAMRAM = "vram+ram"

	EndpointModeManaged = "managed"
	EndpointModeRemote  = "remote"
)

// EndpointConfig describes one local or remote OpenAI-compatible model server.
type EndpointConfig struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Mode               string `json:"mode,omitempty"` // "managed" (local file) or "remote" (external API URL)
	BaseURL            string `json:"base_url,omitempty"`
	APIKey             string `json:"api_key,omitempty"`
	Model              string `json:"model,omitempty"`
	ModelPath          string `json:"model_path,omitempty"`
	Engine             string `json:"engine"`
	EnginePath         string `json:"engine_path,omitempty"`
	AllowTextToolCalls bool   `json:"allow_text_tool_calls,omitempty"`
	ContextWindow      int    `json:"context_window,omitempty"`
	MemoryMode         string `json:"memory_mode,omitempty"`
	SharedWithNetwork  bool   `json:"shared_with_network,omitempty"`
	AutoLoadBlocked    bool   `json:"auto_load_blocked,omitempty"`
	Computer           string `json:"computer,omitempty"`
}

// AgentConfig describes one named local agent backed by a model endpoint.
type AgentConfig struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	EndpointID   string `json:"endpoint_id"`
	Model        string `json:"model,omitempty"`
	ReadOnly     bool   `json:"read_only,omitempty"`
	Effort       string `json:"effort,omitempty"`
	Instructions string `json:"instructions,omitempty"`
	MaxSteps     int    `json:"max_steps,omitempty"`
	StepTimeoutS int    `json:"step_timeout_s,omitempty"`
}

// TaskSnapshot freezes the agent and endpoint settings chosen when a task is
// created so renaming an agent or changing its model does not alter resumed runs.
type TaskSnapshot struct {
	Agent    AgentConfig    `json:"agent"`
	Endpoint EndpointConfig `json:"endpoint"`
}

// EffectiveModel returns the agent's model override or the endpoint's default.
func (s TaskSnapshot) EffectiveModel() string {
	if m := strings.TrimSpace(s.Agent.Model); m != "" {
		return m
	}
	return strings.TrimSpace(s.Endpoint.Model)
}

// EffortProfile holds concrete harness limits for low, medium and high effort.
type EffortProfile struct {
	Effort         string
	MaxSteps       int
	MaxRepeats     int
	StepTimeout    time.Duration
	RequireTests   bool
	RequireDiffRev bool
}

// NormalizeEffort returns low, medium or high (defaulting to medium).
func NormalizeEffort(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case EffortLow:
		return EffortLow
	case EffortHigh:
		return EffortHigh
	default:
		return EffortMedium
	}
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
type UsageMetrics struct {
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
	if other.TokensPerSec > 0 {
		u.TokensPerSec = other.TokensPerSec
	}
	if other.TTFTMs > 0 && u.TTFTMs == 0 {
		u.TTFTMs = other.TTFTMs
	}
}

// Event is a JSON line emitted by the local worker to Kotel's supervisor.
type Event struct {
	Type        string        `json:"type"`
	SessionID   string        `json:"session_id,omitempty"`
	Model       string        `json:"model,omitempty"`
	Title       string        `json:"title,omitempty"`
	Text        string        `json:"text,omitempty"`
	Description string        `json:"description,omitempty"`
	Usage       *UsageMetrics `json:"usage,omitempty"`
	Failure     string        `json:"failure,omitempty"`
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
