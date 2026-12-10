package adapters

import (
	"errors"
	"strings"
)

func localTaskArgs(s TaskRunSpec) ([]string, error) {
	if s.Resume && strings.TrimSpace(s.Session) == "" {
		return nil, errors.New("a resumed local task needs its recorded session id")
	}
	if s.Session != "" {
		if err := rejectLooseID(s.Session); err != nil {
			return nil, err
		}
	}
	args := []string{
		s.Messenger, "local-worker",
		"--db", s.DB,
		"--run", s.RunID,
		"--receipt", s.Receipt,
	}
	if s.MachineDB != "" && s.MachineDB != s.DB {
		args = append(args, "--machine-db", s.MachineDB)
	}
	if s.Session != "" {
		args = append(args, "--session", s.Session)
	}
	if s.Resume {
		args = append(args, "--resume")
	}
	if s.FullAccess {
		args = append(args, "--full-access")
	}
	if s.OwnerChat {
		args = append(args, "--owner-chat")
	}
	if s.Profile == ProfileMessengerOnly {
		args = append(args, "--messenger-only")
	}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	if s.Resume {
		return args, ExplicitResume(args, s.Session)
	}
	return args, nil
}

func parseLocalTaskEvent(e map[string]any, r *TaskEventResult, note func(string)) {
	kind, _ := e["type"].(string)
	if id, _ := e["session_id"].(string); id != "" {
		note(id)
	}
	if m, _ := e["model"].(string); m != "" {
		r.Model = m
	}
	if usageMap, ok := e["usage"].(map[string]any); ok {
		in := int64(numberField(usageMap, "prompt_tokens"))
		out := int64(numberField(usageMap, "completion_tokens"))
		cached := int64(numberField(usageMap, "cached_tokens"))
		if in > 0 || out > 0 {
			r.Usage = &Usage{
				Input:  in,
				Cached: cached,
				Output: out,
			}
		}
	}
	switch kind {
	case "text", "text_delta":
		if text, _ := e["text"].(string); text != "" {
			r.noteText(text)
		}
	case "completed":
		r.Completed = true
		if text, _ := e["text"].(string); text != "" {
			r.noteReply(text)
		}
	case "failed":
		fail, _ := e["failure"].(string)
		if fail == "" {
			fail = "local_failed"
		}
		if text, _ := e["text"].(string); text != "" {
			r.Failure = fail + ": " + text
		} else {
			r.Failure = fail
		}
	}
}

func localFeedEntries(e map[string]any) []FeedEntry {
	kind, _ := e["type"].(string)
	title, _ := e["title"].(string)
	text, _ := e["text"].(string)
	desc, _ := e["description"].(string)
	switch kind {
	case "thinking_start", "thinking_end", "text_delta", "text", "command_start", "command_end":
		return []FeedEntry{{Kind: kind, Title: title, Text: text, Description: desc}}
	}
	return nil
}

func numberField(m map[string]any, key string) float64 {
	v, ok := m[key]
	if !ok {
		return 0
	}
	f, _ := v.(float64)
	return f
}
