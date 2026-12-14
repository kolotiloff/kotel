package benchmarks

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Deterministic subset of IFEval. Each prompt must satisfy all its original
// constraints. No language detection or approximate sentence segmentation.
type constraint struct {
	Kind, Relation, Keyword, Letter string
	Keywords                        []string
	Forbidden                       []string `json:"forbidden_words"`
	Frequency                       int
	Words                           int    `json:"num_words"`
	LetFrequency                    int    `json:"let_frequency"`
	LetRelation                     string `json:"let_relation"`
	Title                           string `json:"section_spliter"`
	Sections                        int    `json:"num_sections"`
	Highlights                      int    `json:"num_highlights"`
	Bullets                         int    `json:"num_bullets"`
	Paragraphs                      int    `json:"num_paragraphs"`
	Placeholders                    int    `json:"num_placeholders"`
	End                             string `json:"end_phrase"`
	Postscript                      string `json:"postscript_marker"`
	Prompt                          string `json:"prompt_to_repeat"`
}

func boundedCount(got int, relation string, n int) bool {
	return relation == "less than" && got < n || relation == "at least" && got >= n
}

func separated(s, sep string) []string {
	var out []string
	parts := strings.Split(s, sep)
	for i, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		} else if i != 0 && i != len(parts)-1 {
			return nil
		}
	}
	return out
}

func (c constraint) matches(s string) bool {
	lower := strings.ToLower(s)
	t := strings.TrimSpace(s)
	count := func(re string) int { return len(regexp.MustCompile(re).FindAllString(s, -1)) }
	switch c.Kind {
	case "no_comma":
		return !strings.Contains(s, ",")
	case "quotation":
		return len(t) > 1 && strings.HasPrefix(t, "\"") && strings.HasSuffix(t, "\"")
	case "number_words":
		return boundedCount(count(`[\pL\pN_]+`), c.Relation, c.Words)
	case "letter_frequency":
		return boundedCount(strings.Count(lower, strings.ToLower(c.Letter)), c.LetRelation, c.LetFrequency)
	case "frequency":
		return boundedCount(strings.Count(lower, strings.ToLower(c.Keyword)), c.Relation, c.Frequency)
	case "existence":
		for _, w := range c.Keywords {
			if !strings.Contains(lower, strings.ToLower(w)) {
				return false
			}
		}
		return true
	case "forbidden_words":
		for _, w := range c.Forbidden {
			if count(`(?i)(^|[^\pL\pN_])`+regexp.QuoteMeta(w)+`([^\pL\pN_]|$)`) > 0 {
				return false
			}
		}
		return true
	case "number_placeholders":
		return count(`\[.*?\]`) >= c.Placeholders
	case "number_bullet_lists":
		return count(`(?m)^\s*\*[^*].*$`)+count(`(?m)^\s*-.*$`) == c.Bullets
	case "number_highlighted_sections":
		n := 0
		for _, re := range []string{`\*[^\n*]*\*`, `\*\*[^\n*]*\*\*`} {
			for _, h := range regexp.MustCompile(re).FindAllString(s, -1) {
				if strings.TrimSpace(strings.Trim(h, "*")) != "" {
					n++
				}
			}
		}
		return n >= c.Highlights
	case "number_paragraphs":
		return len(separated(s, "***")) == c.Paragraphs
	case "two_responses":
		a := separated(s, "******")
		return len(a) == 2 && a[0] != a[1]
	case "multiple_sections":
		return count(regexp.QuoteMeta(c.Title)+`\s?\d+`) >= c.Sections
	case "postscript":
		if c.Postscript == "P.S." {
			return count(`(?i)p\.\s?s\.`) > 0
		}
		return c.Postscript == "P.P.S" && count(`(?i)p\.\s?p\.\s?s`) > 0
	case "repeat_prompt":
		return strings.HasPrefix(strings.ToLower(t), strings.ToLower(strings.TrimSpace(c.Prompt)))
	case "end_checker":
		return strings.HasSuffix(strings.Trim(strings.ToLower(t), "\""), strings.ToLower(strings.TrimSpace(c.End)))
	case "json_format":
		return json.Valid([]byte(s))
	case "title":
		return count(`<<[^\n]*[^\s<>][^\n]*>>`) > 0
	case "constrained_response":
		return count(`My answer is (yes|no|maybe)\.`) > 0
	default:
		return false
	}
}
