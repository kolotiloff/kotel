// Package modelcatalog defines explicit worker selections, not account entitlements.
package modelcatalog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]{0,79}$`)
var selection = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._:/-]*)\[effort=(minimal|low|medium|high|xhigh|max|ultra)\]$`)

const localEffortID = `[a-z0-9][a-z0-9_-]{0,31}`

var localSelection = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._:/-]*)\[effort=(` + localEffortID + `)\]$`)
var localEffort = regexp.MustCompile("^" + localEffortID + "$")

func ValidLocalEffort(level string) bool { return localEffort.MatchString(level) }

var reportedSelection = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._:/-]*)\[effort=([a-z0-9_-]{1,32})\]$`)

// Split accepts the legacy model syntax or one explicit Messenger effort suffix.
// The suffix is translated to CLI arguments, never passed as a Codex/Claude ID.
func Split(value string) (model, effort string, err error) {
	return splitModel(value, selection)
}

// SplitReported accepts effort values reported by the worker, independently
// of the levels the coordinator can explicitly request.
func SplitReported(value string) (model, effort string, err error) {
	return splitModel(value, reportedSelection)
}

func splitModel(value string, suffix *regexp.Regexp) (model, effort string, err error) {
	if value == "" || plain.MatchString(value) {
		return value, "", nil
	}
	if len(value) <= 80 {
		if m := suffix.FindStringSubmatch(value); m != nil {
			return m[1], m[2], nil
		}
	}
	return "", "", fmt.Errorf("invalid model selection %q", value)
}

func Resolve(provider, value string) (model, effort string, err error) {
	if provider == "local" {
		return splitModel(value, localSelection)
	}
	model, effort, err = Split(value)
	if err == nil && effort != "" && provider != "codex" && provider != "claude" && provider != "antigravity" {
		err = fmt.Errorf("%s needs its CLI model ID including the effort level", provider)
	}
	return
}

// Option gives coordinators the exact start_task value and intended task scope.
// Purpose is guidance, not a measured benchmark or a claim of account access.
type Option struct {
	Model   string `json:"model"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
}

var catalog = map[string][]Option{
	"antigravity": {
		{"gemini-4-hydrogen-medium", "Gemini 4 Hydrogen (Medium)", "Small, focused edits and routine checks"},
		{"gemini-4-carbon-medium", "Gemini 4 Carbon (Medium)", "Everyday implementation and tests"},
		{"gemini-4-neon-medium", "Gemini 4 Neon (Medium)", "Complex implementation and debugging"},
		{"gemini-4-neon-high", "Gemini 4 Neon (High)", "Complex features, debugging and refactoring"},
	},
	"codex": {
		{"gpt-6-luna[effort=high]", "GPT-6 Luna High", "Small, focused edits and routine checks"},
		{"gpt-6.2-sol[effort=low]", "GPT-6.2 Sol Low", "Small, well-scoped coding changes"},
		{"gpt-6.2-sol[effort=medium]", "GPT-6.2 Sol Medium", "Everyday implementation and tests"},
		{"gpt-6.2-sol[effort=high]", "GPT-6.2 Sol High", "Multi-step implementation and deeper review"},
		{"gpt-6.3-astra[effort=medium]", "GPT-6.3 Astra Medium", "Complex features, debugging and refactoring"},
		{"gpt-6.3-astra[effort=high]", "GPT-6.3 Astra High", "Hard architecture and cross-system investigation"},
	},
	"claude": {
		{"claude-haiku-5-5[effort=low]", "Claude Haiku 5.5 Low", "Small, mechanical edits"},
		{"claude-sonnet-5-5[effort=medium]", "Claude Sonnet 5.5 Medium", "Everyday implementation and tests"},
		{"claude-opus-5-5[effort=medium]", "Claude Opus 5.5 Medium", "Complex features, debugging and refactoring"},
		{"claude-fable-5-2[effort=high]", "Claude Fable 5.2 High", "Hard architecture and long investigations; requires account access"},
	},
	"cursor": {
		{"composer-2.5", "Composer 2.5", "Quick, focused coding; CLI default effort"},
		{"grok-4.7-low", "Grok 4.7 Low", "Everyday implementation and tests"},
		{"grok-4.7-medium", "Grok 4.7 Medium", "Complex features, debugging and refactoring"},
		{"grok-4.7-high", "Grok 4.7 High", "Hard investigations; higher effort requires a supporting plan"},
	},
}

func Defaults(provider string) []string {
	out := []string{}
	for _, o := range catalog[provider] {
		out = append(out, o.Model)
	}
	return out
}

func Describe(provider string, listed []string) []Option {
	var out []Option
	options := catalog[provider]
	useCodex := provider == "codex" || provider == "openai"
	if useCodex {
		options = Selections("codex")
	}
	for _, model := range listed {
		i := slices.IndexFunc(options, func(o Option) bool { return o.Model == model })
		if i >= 0 {
			out = append(out, options[i])
			continue
		}
		// Owner selections can outlive a catalog snapshot. Preserve their
		// exact IDs without guessing their capabilities.
		if useCodex {
			base, effort, err := Resolve("codex", model)
			if err != nil || base == "" {
				continue
			}
			name := base
			if id, ok := strings.CutPrefix(base, "gpt-"); ok {
				version, family, _ := strings.Cut(id, "-")
				name = "GPT-" + version
				if family != "" {
					name += " " + strings.ToUpper(family[:1]) + family[1:]
				}
			}
			if effort != "" {
				name += " " + strings.ToUpper(effort[:1]) + effort[1:]
			}
			out = append(out, Option{Model: model, Name: name})
		}
	}
	return out
}

// The account catalog also includes dedicated audio, image and realtime
// endpoints. A listed model can still reject particular tools or effort levels.
func OpenAITextModel(id string) bool {
	if !plain.MatchString(id) || !strings.HasPrefix(id, "gpt-") || len(id) < 5 || id[4] < '0' || id[4] > '9' || strings.ContainsAny(id, ":/[]") {
		return false
	}
	for _, token := range []string{"-tts", "-audio", "-realtime", "-transcribe", "-image", "-instruct", "-search", "-embedding", "-moderation"} {
		if strings.Contains(id, token) {
			return false
		}
	}
	return true
}
