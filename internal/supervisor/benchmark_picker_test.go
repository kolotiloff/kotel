package supervisor

import (
	"slices"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestBenchmarkPicker(t *testing.T) {
	configured := []string{"custom-a", "custom-b", "gpt-6-luna[effort=high]", "gpt-6-luna[effort=medium]"}
	choices := benchmarkModels("codex", configured)
	if !slices.Equal(choices, append(configured, "gpt-6-luna[effort=low]")) {
		t.Fatalf("lost listed choice or included another model: %v", choices)
	}
	fast := cloudPickerChoice("cursor", "grok-4.7-high-fast")
	normal := cloudPickerChoice("cursor", "grok-4.7-high")
	other := cloudPickerChoice("antigravity", "grok-4.7-high")
	if fast.Level != "high" || fast.Group == normal.Group || normal.Group == other.Group || cloudPickerChoice("codex", "custom-high") != nil {
		t.Fatal("mixed providers, speeds or custom names")
	}
	ep := localagent.EndpointConfig{ID: "file", Name: "Model file", Model: "file-v1"}
	agents := []localagent.AgentConfig{{EndpointID: ep.ID, Name: "Short", Harness: "qwen-code"}, {EndpointID: ep.ID, Name: "Different", Model: "file-v2"}}
	if localPickerName(ep, agents, ep.Name) != "Short" {
		t.Fatal("lost chat name")
	}
	agents = append(agents, localagent.AgentConfig{EndpointID: ep.ID, Name: "Other"})
	if localPickerName(ep, agents, ep.Name) != ep.Name {
		t.Fatal("assigned ambiguous agent name")
	}
}
