package supervisor

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

// A local benchmark tests the endpoint with its own preset, independently
// of an agent's private instructions. Only borrow an unambiguous chat name.
func localPickerName(ep localagent.EndpointConfig, agents []localagent.AgentConfig, fallback string) string {
	var name string
	for _, a := range agents {
		if a.Disabled || a.EndpointID != ep.ID || a.Model != "" && a.Model != ep.Model {
			continue
		}
		if name != "" && name != a.Name {
			return fallback
		}
		name = a.Name
	}
	if name == "" {
		return fallback
	}
	return name
}

// Some providers encode effort in the CLI model ID. Preserve the original
// selector for execution and keep the fast variant in its own family.
var benchmarkLevel = regexp.MustCompile(`^(.+)-(minimal|low|medium|high|xhigh|max|ultra)(-fast)?$`)

func cloudPickerChoice(provider, selector string) *benchmarks.PickerChoice {
	base, level, err := modelcatalog.Resolve(provider, selector)
	if err != nil || base == "" {
		return nil
	}
	if level == "" && (provider == "cursor" || provider == "antigravity") {
		if parts := benchmarkLevel.FindStringSubmatch(base); parts != nil {
			base, level = parts[1]+parts[3], parts[2]
		}
	}
	if level == "" {
		return nil
	}
	return &benchmarks.PickerChoice{Group: provider + ":" + base, Name: base, Level: level}
}

// Offer additional levels only for a configured model of this provider.
// The CLI ultimately decides what the signed-in account can run.
func benchmarkModels(provider string, configured []string) []string {
	if len(configured) == 0 {
		return []string{""}
	}
	out := append([]string(nil), configured...)
	levels := map[string]map[string]bool{}
	for _, selection := range configured {
		if c := cloudPickerChoice(provider, selection); c != nil {
			if levels[c.Group] == nil {
				levels[c.Group] = map[string]bool{}
			}
			levels[c.Group][c.Level] = true
		}
	}
	if len(levels) == 0 {
		return out
	}
	for _, opt := range modelcatalog.Selections(provider) {
		c := cloudPickerChoice(provider, opt.Model)
		if c == nil || levels[c.Group] == nil || levels[c.Group][c.Level] {
			continue
		}
		levels[c.Group][c.Level] = true
		out = append(out, opt.Model)
	}
	return out
}

// Each named agent can set a different step budget. Only use the public name
// and the effective limits. Never copy the agent's instructions to a trial.
func builtinComparisons(base benchmarks.Participant, ep localagent.EndpointConfig, agents []localagent.AgentConfig) []benchmarks.Participant {
	var configs []localagent.AgentConfig
	for _, a := range agents {
		if !a.Disabled && a.EndpointID == ep.ID && (a.Harness == "" || a.Harness == "kotel") && (a.Model == "" || a.Model == ep.Model) {
			configs = append(configs, a)
		}
	}
	if len(configs) == 0 {
		configs = []localagent.AgentConfig{{Name: base.Label}}
	}
	var out []benchmarks.Participant
	for _, a := range configs {
		group := base.ID + ":" + a.ID
		profile := localagent.ResolveEffortProfile(localagent.NewTaskSnapshot(a, ep))
		work := &benchmarks.WorkLimits{MaxSteps: profile.MaxSteps, StepTimeoutS: int(profile.StepTimeout.Seconds()), Checks: profile.Checks()}
		// The chat preference must not reorder comparison columns.
		options := strings.Split(ep.ReasoningLevels, ",")
		for _, level := range options {
			p := base
			p.Work = work
			p.ID = group + ":" + level
			p.Label = a.Name
			// Without an explicit preference even the first advertised level
			// is a manual choice. The list may start with an expensive option.
			p.Choice = &benchmarks.PickerChoice{Group: group, Name: a.Name, Peer: p.RemotePeer, Additional: level != "" && level != a.ReasoningEffort}
			if level != "" {
				p.Effort = strings.ToUpper(level[:1]) + level[1:]
				if level == "xhigh" {
					p.Effort = "Extra High"
				}
				p.Label += " " + p.Effort
				p.Model += "[effort=" + level + "]"
				p.Choice.Level = p.Effort
			}
			p.Label += fmt.Sprintf(" (%s, %d шаг.)", p.Engine, work.MaxSteps)
			out = append(out, p)
		}
	}
	return out
}
