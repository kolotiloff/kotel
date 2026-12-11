package benchmarks

import "strings"

type modelPrice struct {
	inputPerM  float64
	cachedPerM float64
	outputPerM float64
}

// EstimateCostUSD returns an approximate USD cost for one trial from its token usage.
// Local models always cost $0. If an explicit cost from the provider CLI is positive,
// it takes precedence.
func EstimateCostUSD(provider, model string, local bool, inputTokens, cachedInputTokens, outputTokens int64, reportedCostUSD float64) float64 {
	if local || strings.EqualFold(provider, "local") {
		return 0
	}
	if reportedCostUSD > 0 {
		return reportedCostUSD
	}
	p := lookupModelPrice(provider, model)
	billableInput := inputTokens - cachedInputTokens
	if billableInput < 0 {
		billableInput = 0
	}
	cost := (float64(billableInput)/1_000_000.0)*p.inputPerM +
		(float64(cachedInputTokens)/1_000_000.0)*p.cachedPerM +
		(float64(outputTokens)/1_000_000.0)*p.outputPerM
	return cost
}

func lookupModelPrice(provider, model string) modelPrice {
	m := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.Contains(m, "opus"):
		return modelPrice{inputPerM: 15.0, cachedPerM: 1.5, outputPerM: 75.0}
	case strings.Contains(m, "sonnet"):
		return modelPrice{inputPerM: 3.0, cachedPerM: 0.3, outputPerM: 15.0}
	case strings.Contains(m, "haiku"):
		return modelPrice{inputPerM: 0.8, cachedPerM: 0.08, outputPerM: 4.0}
	case strings.Contains(m, "gpt-5") || strings.Contains(m, "codex"):
		return modelPrice{inputPerM: 2.5, cachedPerM: 0.25, outputPerM: 10.0}
	case strings.Contains(m, "o3") || strings.Contains(m, "o4"):
		return modelPrice{inputPerM: 2.0, cachedPerM: 0.5, outputPerM: 8.0}
	case strings.Contains(m, "grok"):
		return modelPrice{inputPerM: 3.0, cachedPerM: 0.75, outputPerM: 15.0}
	case strings.Contains(m, "gemini") && strings.Contains(m, "flash"):
		return modelPrice{inputPerM: 0.3, cachedPerM: 0.075, outputPerM: 2.5}
	case strings.Contains(m, "gemini"):
		return modelPrice{inputPerM: 1.25, cachedPerM: 0.31, outputPerM: 10.0}
	}
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "claude":
		return modelPrice{inputPerM: 3.0, cachedPerM: 0.3, outputPerM: 15.0}
	case "codex":
		return modelPrice{inputPerM: 2.5, cachedPerM: 0.25, outputPerM: 10.0}
	case "grok":
		return modelPrice{inputPerM: 3.0, cachedPerM: 0.75, outputPerM: 15.0}
	default:
		return modelPrice{inputPerM: 2.0, cachedPerM: 0.5, outputPerM: 8.0}
	}
}
