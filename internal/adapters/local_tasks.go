package adapters

import (
	"encoding/json"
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
	if s.WorkerRoot != "" {
		args = append(args, "--worker-root", s.WorkerRoot)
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

// LocalCommandText exposes only the tool target, never file contents or edit bodies.
func LocalCommandText(name, arguments string) string {
	var args struct {
		Command, Path, Pattern, Query, Stdin string
	}
	if json.Unmarshal([]byte(arguments), &args) != nil {
		return name
	}
	if args.Pattern == "" {
		args.Pattern = args.Query
	}
	if args.Path == "" && (name == "list_files" || name == "grep") {
		args.Path = "."
	}
	target := strings.TrimSpace(args.Pattern + " " + args.Path)
	if args.Command != "" {
		target = args.Command
		if name == "run_command" && args.Stdin != "" {
			// The input may contain an entire script or data supplied by the user.
			target += " [stdin]"
		}
	}
	return strings.TrimSpace(name + " " + target)
}

func localFeedEntries(e map[string]any) []FeedEntry {
	kind, _ := e["type"].(string)
	title, _ := e["title"].(string)
	text, _ := e["text"].(string)
	desc, _ := e["description"].(string)
	// Older local workers put the entire arguments object in description.
	if (kind == "command_start" || kind == "command_end") && strings.HasPrefix(strings.TrimSpace(desc), "{") {
		text, desc = LocalCommandText(text, desc), ""
	}
	if kind == "command_start" && desc == "" {
		name, target, ok := strings.Cut(text, " ")
		if ok {
			switch name {
			case "read_file":
				desc = "read:" + target
			case "list_files":
				desc = "list:" + target
			case "grep":
				desc = "search:" + target
			}
		}
	}
	switch kind {
	case "thinking_start", "thinking_end", "text_delta", "text", "command_start", "command_progress", "command_end":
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
