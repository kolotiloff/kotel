package localagent

const interruptedRequest = "Запрос прерван"

// Session totals span continuations. RunResult.Usage only covers the current invocation.
type sessionMetrics struct {
	steps      []StepTelemetry
	total      UsageMetrics
	speedSum   float64
	speedCount int
}

func newSessionMetrics(steps []StepTelemetry) *sessionMetrics {
	m := &sessionMetrics{steps: steps}
	for _, st := range steps {
		m.include(st)
	}
	return m
}

func (m *sessionMetrics) include(st StepTelemetry) {
	m.total.PromptTokens += st.PromptTokens
	m.total.CachedTokens += st.CachedTokens
	m.total.CompletionTokens += st.OutputTokens
	m.total.ReasoningTokens += st.ReasoningTokens
	m.total.RequestMs += st.RequestMs
	if st.TokensPerSec > 0 {
		m.speedSum += st.TokensPerSec
		m.speedCount++
	}
}

func cachePercent(cached, prompt int64) float64 {
	if prompt <= 0 {
		return 0
	}
	return float64(cached) * 100 / float64(prompt)
}

func (m *sessionMetrics) observe(u UsageMetrics, action string, history []Message, skillBytes, window int) (StepTelemetry, *TaskTelemetry) {
	st := StepTelemetry{
		ReasoningTokens: u.ReasoningTokens, RequestMs: u.RequestMs,
		AgentMs: u.AgentMs, RoundTripMs: u.RoundTripMs,
		Step: len(m.steps) + 1, Action: action, TokensPerSec: u.TokensPerSec, TTFTMs: u.TTFTMs,
		PromptTokens: u.PromptTokens, CachedTokens: u.CachedTokens, OutputTokens: u.CompletionTokens,
		CacheHitPercent: cachePercent(u.CachedTokens, u.PromptTokens),
	}
	m.steps = append(m.steps, st)
	m.include(st)
	var avg float64
	if m.speedCount > 0 {
		avg = m.speedSum / float64(m.speedCount)
	}
	used := u.PromptTokens + u.CompletionTokens
	return st, &TaskTelemetry{
		ReasoningTokens: m.total.ReasoningTokens, RequestMs: m.total.RequestMs,
		TokensPerSec: u.TokensPerSec, AvgTokensPerSec: avg, TTFTMs: u.TTFTMs, Calls: len(m.steps),
		CacheHitPercent: cachePercent(m.total.CachedTokens, m.total.PromptTokens),
		PromptTokens:    m.total.PromptTokens, CachedTokens: m.total.CachedTokens, OutputTokens: m.total.CompletionTokens,
		ContextUsed: used, ContextCapacity: int64(EffectiveContextWindow(window)),
		Breakdown: estimateContextBreakdown(history, skillBytes, used),
		Steps:     append([]StepTelemetry(nil), m.steps...),
	}
}

// API output usage includes hidden reasoning and tool arguments. A proxy
// can deliver them together at the end, so use the entire request duration.
func apiRequestSpeed(tokens, requestMs int64) float64 {
	if tokens <= 0 || requestMs <= 0 {
		return 0
	}
	return float64(tokens) * 1000 / float64(requestMs)
}

// UseAPIRequestSpeed also corrects saved measurements from older workers.
func (t *TaskTelemetry) UseAPIRequestSpeed() {
	t.TokensPerSec, t.AvgTokensPerSec = 0, 0
	var sum float64
	var count int
	for i := range t.Steps {
		step := &t.Steps[i]
		step.TokensPerSec = apiRequestSpeed(step.OutputTokens, step.RequestMs)
		if step.TokensPerSec > 0 {
			sum += step.TokensPerSec
			count++
		}
	}
	if len(t.Steps) != 0 {
		t.TokensPerSec = t.Steps[len(t.Steps)-1].TokensPerSec
	}
	if count > 0 {
		t.AvgTokensPerSec = sum / float64(count)
	}
}
