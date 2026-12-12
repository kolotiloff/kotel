package localagent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BenchmarkResult captures real measured performance of a model endpoint on
// this computer: connection + tool-call probe, TTFT, generation tok/s,
// server-side KV-cache reuse, and a real end-to-end mini coding task.
type BenchmarkResult struct {
	OK               bool    `json:"ok"`
	Model            string  `json:"model,omitempty"`
	Engine           string  `json:"engine,omitempty"`
	ToolCallingOK    bool    `json:"tool_calling_ok"`
	TaskPassed       bool    `json:"task_passed"`
	TTFTMs           int64   `json:"ttft_ms,omitempty"`
	WarmTTFTMs       int64   `json:"warm_ttft_ms,omitempty"`
	TokensPerSec     float64 `json:"tokens_per_sec,omitempty"`
	CacheHitPercent  float64 `json:"cache_hit_percent,omitempty"`
	TaskDurationMs   int64   `json:"task_duration_ms,omitempty"`
	TaskSteps        int     `json:"task_steps,omitempty"`
	PromptTokens     int64   `json:"prompt_tokens,omitempty"`
	CachedTokens     int64   `json:"cached_tokens,omitempty"`
	CompletionTokens int64   `json:"completion_tokens,omitempty"`
	Error            string  `json:"error,omitempty"`
}

// BenchmarkEndpoint runs a fast probe plus an isolated end-to-end tool-use
// mini-task (read_file -> edit_file) to measure real speed, KV-cache hit rate,
// and tool reliability on the target endpoint.
func BenchmarkEndpoint(ctx context.Context, cfg EndpointConfig, client LLMClient) BenchmarkResult {
	res := BenchmarkResult{
		Engine: cfg.Engine,
		Model:  strings.TrimSpace(cfg.Model),
	}

	// Step 1: connection + tool-calling probe when using a real HTTP endpoint.
	if client == nil {
		probe := ProbeEndpoint(ctx, cfg)
		res.ToolCallingOK = probe.ToolCallingOK
		if probe.SelectedModel != "" {
			res.Model = probe.SelectedModel
			cfg.Model = probe.SelectedModel
		}
		if !probe.OK {
			res.Error = probe.Error
			return res
		}
		client = NewOpenAIClient(cfg)
	} else {
		res.ToolCallingOK = true
	}

	// Step 2: isolated mini-task exercising read_file + edit_file + KV-cache prefix.
	tmpDir, err := os.MkdirTemp("", "kotel-local-bench-*")
	if err != nil {
		res.Error = fmt.Sprintf("create benchmark dir: %v", err)
		return res
	}
	defer os.RemoveAll(tmpDir)

	samplePath := filepath.Join(tmpDir, "sample.txt")
	if err := os.WriteFile(samplePath, []byte("status=draft\n"), 0o600); err != nil {
		res.Error = fmt.Sprintf("write benchmark fixture: %v", err)
		return res
	}

	var firstTTFT, warmTTFT int64
	var warmPrompt, warmCached int64
	var bestTPS float64
	stepIdx := 0

	start := time.Now()
	runRes, runErr := Run(ctx, RunOptions{
		SessionID: "kotel-benchmark",
		Snapshot: TaskSnapshot{
			Agent: AgentConfig{
				ID:       "benchmark",
				Name:     "Benchmark",
				Model:    res.Model,
				Effort:   EffortLow,
				MaxSteps: 6,
			},
			Endpoint: cfg,
		},
		Benchmark:   true,
		Workspace:   tmpDir,
		FullAccess:  false,
		InitialUser: "Read sample.txt using read_file, replace status=draft with status=ready using edit_file, then reply with DONE.",
		Client:      client,
		Emit: func(ev Event) {
			if ev.Type != "usage" || ev.Usage == nil {
				return
			}
			stepIdx++
			if stepIdx == 1 && ev.Usage.TTFTMs > 0 {
				firstTTFT = ev.Usage.TTFTMs
			} else if stepIdx >= 2 {
				if warmTTFT == 0 && ev.Usage.TTFTMs > 0 {
					warmTTFT = ev.Usage.TTFTMs
				}
				warmPrompt += ev.Usage.PromptTokens
				warmCached += ev.Usage.CachedTokens
			}
			if ev.Usage.TokensPerSec > bestTPS {
				bestTPS = ev.Usage.TokensPerSec
			}
		},
	})
	res.TaskDurationMs = time.Since(start).Milliseconds()
	res.TaskSteps = runRes.Steps
	res.PromptTokens = runRes.Usage.PromptTokens
	res.CachedTokens = runRes.Usage.CachedTokens
	res.CompletionTokens = runRes.Usage.CompletionTokens
	res.TTFTMs = firstTTFT
	if res.TTFTMs == 0 {
		res.TTFTMs = runRes.Usage.TTFTMs
	}
	res.WarmTTFTMs = warmTTFT
	res.TokensPerSec = bestTPS
	if res.TokensPerSec == 0 {
		res.TokensPerSec = runRes.Usage.TokensPerSec
	}
	if warmPrompt > 0 && warmCached > 0 {
		pct := float64(warmCached) * 100.0 / float64(warmPrompt)
		if pct > 100 {
			pct = 100
		}
		res.CacheHitPercent = pct
	}

	if runErr != nil {
		res.Error = runErr.Error()
		return res
	}
	if !runRes.Completed || strings.TrimSpace(runRes.FinalText) != "DONE" {
		res.Error = "модель не подтвердила выполнение задания ответом DONE"
		return res
	}
	info, err := os.Lstat(samplePath)
	if err == nil && info.Mode().IsRegular() && info.Size() <= 64 {
		raw, readErr := os.ReadFile(samplePath)
		res.TaskPassed = readErr == nil && strings.TrimSpace(string(raw)) == "status=ready"
	}
	res.OK = res.ToolCallingOK && res.TaskPassed
	if !res.TaskPassed && res.Error == "" {
		res.Error = "benchmark task finished without updating sample.txt to status=ready"
	}
	return res
}
