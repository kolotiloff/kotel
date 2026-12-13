package localagent

import (
	"errors"
	"slices"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// NormalizeReasoningLevels validates explicit wire values. A blank list
// leaves reasoning to the server, regardless of any saved harness presets.
func NormalizeReasoningLevels(value string) (string, error) {
	var levels []string
	for _, part := range strings.Split(value, ",") {
		id := strings.ToLower(strings.TrimSpace(part))
		if id == "" {
			continue
		}
		if !modelcatalog.ValidLocalEffort(id) {
			return "", errors.New("введите уровни модели через запятую, используя латинские буквы, цифры, дефис или подчёркивание")
		}
		if !slices.Contains(levels, id) {
			levels = append(levels, id)
		}
		if len(levels) > 32 {
			return "", errors.New("укажите не больше 32 уровней модели")
		}
	}
	return strings.Join(levels, ","), nil
}

func (ep EndpointConfig) SupportsEffort(level string) bool {
	return level != "" && slices.Contains(strings.Split(ep.ReasoningLevels, ","), level)
}

// ReasoningOptions returns the preferred choice first. Empty means one
// ordinary run with no reasoning parameter. External runners own their setup.
func (ep EndpointConfig) ReasoningOptions(agent AgentConfig) []string {
	if ep.ReasoningLevels == "" || agent.Harness != "" && agent.Harness != "kotel" {
		return []string{""}
	}
	options := strings.Split(ep.ReasoningLevels, ",")
	if i := slices.Index(options, agent.ReasoningEffort); i >= 0 {
		return append([]string{agent.ReasoningEffort}, slices.Delete(options, i, i+1)...)
	}
	return append([]string{""}, options...)
}

func (p EffortProfile) Checks() string {
	switch {
	case p.RequireTests && p.RequireDiffRev:
		return "both"
	case p.RequireTests:
		return "tests"
	case p.RequireDiffRev:
		return "diff"
	default:
		return "none"
	}
}

// NewTaskSnapshot separates model choice from local tool limits. Old tasks
// already have a frozen snapshot and never pass through this constructor.
func NewTaskSnapshot(agent AgentConfig, ep EndpointConfig) TaskSnapshot {
	if !ep.SupportsEffort(agent.ReasoningEffort) || agent.Harness != "" && agent.Harness != "kotel" {
		agent.ReasoningEffort = ""
	}
	return TaskSnapshot{Agent: agent, Endpoint: ep, IndependentReasoning: true}
}
