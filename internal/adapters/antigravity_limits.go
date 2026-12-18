package adapters

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ParseAntigravityLimits reads agy usage --json. Only known bucket IDs and
// numbers cross the account boundary. Descriptions can include account data.
func ParseAntigravityLimits(raw []byte, now time.Time) (LimitState, error) {
	var reply struct {
		Status  string
		Command struct {
			Name string
			Data struct {
				Groups []struct {
					Buckets []struct {
						ID, Window string
						Disabled   bool
						Remaining  *float64 `json:"remaining_fraction"`
						Reset      string   `json:"reset_time"`
					}
				}
			}
		}
	}
	invalid := errors.New("unrecognized Antigravity quota response")
	if json.Unmarshal(raw, &reply) != nil || reply.Status != "SUCCESS" || reply.Command.Name != "usage" {
		return LimitState{}, invalid
	}
	byID := make(map[string]LimitWindow)
	for _, group := range reply.Command.Data.Groups {
		for _, b := range group.Buckets {
			family, period, _ := strings.Cut(b.ID, "-")
			if b.Disabled || (family != "gemini" && family != "3p") || (period != "weekly" && period != "5h") {
				continue
			}
			reset, err := time.Parse(time.RFC3339, b.Reset)
			if _, dup := byID[b.ID]; dup || b.Window != period || b.Remaining == nil || *b.Remaining < 0 || *b.Remaining > 1 || err != nil {
				return LimitState{}, invalid
			}
			if reset.After(now) {
				byID[b.ID] = LimitWindow{Window: b.ID, UsedPercent: 100 * (1 - *b.Remaining), ResetAt: reset}
			}
		}
	}
	// A full bucket only blocks its own model group. Expose both groups,
	// and only report account-wide pressure if both groups are constrained.
	result := LimitState{State: LimitOK}
	var constrained int
	for _, family := range []string{"gemini", "3p"} {
		var worst LimitWindow
		for _, suffix := range []string{"-5h", "-weekly"} {
			if w, ok := byID[family+suffix]; ok {
				result.Windows = append(result.Windows, w)
				if w.UsedPercent > worst.UsedPercent {
					worst = w
				}
			}
		}
		if worst.UsedPercent >= LimitWarningPercent {
			constrained++
			if result.ResetAt.IsZero() || worst.ResetAt.Before(result.ResetAt) {
				result.ResetAt = worst.ResetAt
			}
			if worst.UsedPercent < 100 {
				result.State = LimitWarning
			}
		}
	}
	if len(result.Windows) == 0 {
		return LimitState{}, invalid
	}
	if constrained < 2 {
		result.State, result.ResetAt = LimitOK, time.Time{}
	} else if result.State != LimitWarning {
		result.State = LimitExhausted
	}
	return result, nil
}
