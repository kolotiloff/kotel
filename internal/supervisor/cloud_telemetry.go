package supervisor

import (
	"math"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// Record effective speed per completed turn. Cloud workers report usage
// separately from window occupancy, sometimes after the last context update.
func (s *Supervisor) recordCloudTaskTelemetry(run core.TaskRun, elapsed time.Duration, usage *core.TaskUsage) error {
	tel, err := s.store.TaskTelemetry(run.TaskID)
	if err != nil {
		return err
	}
	if tel == nil {
		tel = &localagent.TaskTelemetry{}
	}
	durSec := elapsed.Seconds()
	var tokS float64
	if usage.OutputTokens > 0 && durSec > 0.05 {
		tokS = math.Round((float64(usage.OutputTokens)/durSec)*10) / 10
	}
	var cachePct float64
	if usage.InputTokens > 0 && usage.CachedTokens > 0 {
		pct := (float64(usage.CachedTokens) / float64(usage.InputTokens)) * 100
		if pct > 100 {
			pct = 100
		}
		cachePct = math.Round(pct*10) / 10
	}

	stepNum := len(tel.Steps) + 1
	tel.Steps = append(tel.Steps, localagent.StepTelemetry{
		Step:            stepNum,
		Action:          "Ответ модели",
		TokensPerSec:    tokS,
		PromptTokens:    usage.InputTokens,
		CachedTokens:    usage.CachedTokens,
		OutputTokens:    usage.OutputTokens,
		CacheHitPercent: cachePct,
	})

	tel.TokensPerSec = tokS
	var speedSum float64
	var speedCnt int
	for _, st := range tel.Steps {
		if st.TokensPerSec > 0 {
			speedSum += st.TokensPerSec
			speedCnt++
		}
	}
	if speedCnt > 0 {
		tel.AvgTokensPerSec = math.Round((speedSum/float64(speedCnt))*10) / 10
	}
	tel.PromptTokens += usage.InputTokens
	tel.CachedTokens += usage.CachedTokens
	tel.OutputTokens += usage.OutputTokens
	if tel.PromptTokens > 0 && tel.CachedTokens > 0 {
		pct := (float64(tel.CachedTokens) / float64(tel.PromptTokens)) * 100
		if pct > 100 {
			pct = 100
		}
		tel.CacheHitPercent = math.Round(pct*10) / 10
	}
	// Window readings come from the independently ordered context stream.
	tel.ContextUsed, tel.ContextCapacity = 0, 0
	return s.store.NoteTaskTelemetry(run.ID, tel)
}
