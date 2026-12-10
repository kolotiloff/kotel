package broker

import "testing"

func TestPresenceSupportsMultipleNamedLocalAgents(t *testing.T) {
	p := Presence{
		Name: "Windows-PC",
		Agents: []PresenceAgent{
			{Agent: "local", Running: 1},
		},
		LocalAgents: []PresenceLocalAgent{
			{ID: "qwen-dev", Name: "Qwen — разработчик", Model: "Qwen4-35B-A3B", Endpoint: "GPU-PC", Effort: "high", Running: 1},
			{ID: "qwen-reviewer", Name: "Qwen — ревьюер", Model: "Qwen4-35B-A3B", Endpoint: "GPU-PC", ReadOnly: true, Effort: "medium"},
		},
	}
	if !p.valid() {
		t.Fatalf("expected presence with two named local agents to be valid")
	}

	// Duplicate local agent ID must be rejected.
	dup := p
	dup.LocalAgents = []PresenceLocalAgent{
		{ID: "qwen-dev", Name: "A"},
		{ID: "qwen-dev", Name: "B"},
	}
	if dup.valid() {
		t.Fatalf("expected duplicate local agent ID to be rejected")
	}

	// Invalid effort must be rejected.
	badEffort := p
	badEffort.LocalAgents = []PresenceLocalAgent{
		{ID: "qwen-dev", Name: "A", Effort: "turbo"},
	}
	if badEffort.valid() {
		t.Fatalf("expected invalid effort to be rejected")
	}
}
