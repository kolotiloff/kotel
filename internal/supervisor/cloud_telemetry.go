package supervisor

import (
	"math"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

// recordCloudTaskTelemetry persists effective speed, cache hit %, and cumulative
// turn steps into task_local_telemetry for non-local (cloud) providers so the
// chat stats popover ("Обзор / Расход / Шаги") works for cloud agents too.
func (s *Supervisor) recordCloudTaskTelemetry(taskID string, launched time.Time, usage *core.TaskUsage, ctxUsed, ctxCap int64) {
	if s == nil || s.store == nil || taskID == "" || usage == nil {
		return
	}
	durSec := time.Since(launched).Seconds()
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

	tel, _ := s.store.TaskTelemetry(taskID)
	if tel == nil {
		tel = &localagent.TaskTelemetry{}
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
	if ctxUsed > 0 {
		tel.ContextUsed = ctxUsed
	}
	if ctxCap > 0 {
		tel.ContextCapacity = ctxCap
	}
	_ = s.store.SaveTaskTelemetry(taskID, tel)
}
