package main

import (
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestApplyLocalWorkerModelOverridePreservesEndpointModelForAgentSelector(t *testing.T) {
	snap := localagent.TaskSnapshot{
		Agent: localagent.AgentConfig{
			ID:     "la-mxiyyijh-kbn5lmy4",
			Name:   "Qwen-3",
			Effort: localagent.EffortMedium,
		},
		Endpoint: localagent.EndpointConfig{
			ID:    "ep-1",
			Model: "Qwen3-4B-Q4_K_M",
		},
	}

	gotEffort := applyLocalWorkerModelOverride(&snap, "la-mxiyyijh-kbn5lmy4[effort=high]", "")
	if gotEffort != "high" {
		t.Fatalf("effort = %q, want high", gotEffort)
	}
	if got := snap.EffectiveModel(); got != "Qwen3-4B-Q4_K_M" {
		t.Fatalf("EffectiveModel() = %q, want Qwen3-4B-Q4_K_M", got)
	}
}

func TestApplyLocalWorkerModelOverrideAllowsStandaloneOverride(t *testing.T) {
	snap := localagent.TaskSnapshot{
		Endpoint: localagent.EndpointConfig{
			Model: "old-model",
		},
	}
	gotEffort := applyLocalWorkerModelOverride(&snap, "Qwen4-35B-A3B", "low")
	if gotEffort != "low" {
		t.Fatalf("effort = %q, want low", gotEffort)
	}
	if got := snap.EffectiveModel(); got != "Qwen4-35B-A3B" {
		t.Fatalf("EffectiveModel() = %q, want Qwen4-35B-A3B", got)
	}
}
