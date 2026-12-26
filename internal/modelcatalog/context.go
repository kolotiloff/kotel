package modelcatalog

// Context choices are keyed by the Codex model, independent of effort.
// Zero inherits the CLI configuration. Maximum follows the model catalog.
const MaximumContext = -1

type ContextChoices map[string]int

// Snapshot of max_context_window for supported Codex models. Keep older
// selectors available for existing tasks. Never infer limits from a prefix.
var codexLimits = map[string]int{
	"gpt-6.3-astra": 872000, "gpt-6.2-astra": 872000, "gpt-6-astra": 872000,
	"gpt-6.2-sol": 872000, "gpt-6.1-sol": 872000, "gpt-6-sol": 872000,
	"gpt-6.1-terra": 872000, "gpt-6-luna": 872000,
}

func CodexContextLimit(model string) int { return codexLimits[model] }

func CodexContextLimits() map[string]int {
	out := make(map[string]int, len(codexLimits))
	for id, limit := range codexLimits {
		out[id] = limit
	}
	return out
}

func (c ContextChoices) Valid() bool {
	for model, value := range c {
		limit, ok := codexLimits[model]
		if !ok || value < MaximumContext || value > limit {
			return false
		}
	}
	return true
}

func (c ContextChoices) Choice(model string) int {
	if v, ok := c[model]; ok {
		return v
	}
	switch model {
	case "gpt-6.3-astra", "gpt-6.2-astra", "gpt-6-astra":
		return MaximumContext
	}
	return 0
}

func (c ContextChoices) Tokens(model string) int {
	v := c.Choice(model)
	if v == MaximumContext {
		return codexLimits[model]
	}
	if v > 0 && v <= codexLimits[model] {
		return v
	}
	return 0
}
