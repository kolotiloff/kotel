package adapters

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/kolotiloff/agent-messenger/internal/modelcatalog"
)

var antigravityEffortFamilies = []string{
	"gemini-4-hydrogen",
	"gemini-helium",
	"gemini-4-carbon",
	"gemini-4-neon",
	"claude-sonnet-5-5",
	"claude-opus-5-5",
}

var antigravityEffortLevels = []string{"low", "medium", "high", "xhigh", "max"}

// splitAntigravityModelEffort translates catalog IDs that bake the reasoning
// effort into the suffix (such as "gemini-4-hydrogen-low") into the CLI's
// separate --model and --effort flags.
func splitAntigravityModelEffort(model, effort string) (string, string) {
	if model == "" || effort != "" {
		return model, effort
	}
	for _, family := range antigravityEffortFamilies {
		if !strings.HasPrefix(model, family+"-") {
			continue
		}
		suffix := strings.TrimPrefix(model, family+"-")
		for _, level := range antigravityEffortLevels {
			if suffix == level {
				return family, level
			}
		}
	}
	return model, effort
}

func antigravityTaskArgs(s TaskRunSpec) ([]string, error) {
	if s.Profile != ProfileWorker {
		return nil, errors.New("Antigravity requires the normal worker profile")
	}
	if s.Resume && !uuidPattern.MatchString(s.Session) {
		return nil, errors.New("a resumed Antigravity task needs its recorded conversation UUID")
	}
	if !s.Resume && s.Session != "" {
		return nil, errors.New("a new Antigravity task must not name a conversation")
	}
	model, effort, err := modelcatalog.Resolve(s.Provider, s.Model)
	if err != nil {
		return nil, err
	}
	model, effort = splitAntigravityModelEffort(model, effort)
	args := []string{s.CLI, "--output-format", "stream-json", "--disable-slash-commands"}
	if s.FullAccess {
		args = append(args, "--dangerously-skip-permissions")
	} else {
		settings, _ := json.Marshal(map[string]any{
			"permissions": map[string]any{
				"allow": []string{"mcp(" + TaskServerName + "/*)"},
			},
		})
		args = append(args, "--sandbox", "--settings", string(settings))
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	if s.Resume {
		args = append(args, "--conversation", s.Session)
	}
	return append(args, "-p", taskPrompt(s)+" "+TaskBriefPagingInstructions), nil
}

const TaskBriefPagingInstructions = "If read_task returns a page and next_offset, read the remaining pages with read_task({offset: next_offset}) before starting work. The pages make up the complete JSON task brief."

var antigravityConfigMu sync.Mutex

// EnsureAntigravityTaskServer installs the shared stdio worker entry. The
// run's receipt is passed through the CLI's process environment.
func EnsureAntigravityTaskServer(profile, messenger string) error {
	if !filepath.IsAbs(profile) || !filepath.IsAbs(messenger) {
		return errors.New("Antigravity profile and worker program need absolute paths")
	}
	antigravityConfigMu.Lock()
	defer antigravityConfigMu.Unlock()
	return ensureWorkerMCPConfig(filepath.Join(profile, "config", "mcp_config.json"), messenger, antigravityTaskEntry, isManagedAntigravityTaskEntry, false)
}

func isManagedAntigravityTaskEntry(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	for key := range fields {
		switch key {
		case "command", "args", "tools":
		default:
			return false
		}
	}
	var entry struct {
		Command string                     `json:"command"`
		Args    []string                   `json:"args"`
		Tools   map[string]map[string]bool `json:"tools"`
	}
	if json.Unmarshal(raw, &entry) != nil || !filepath.IsAbs(entry.Command) {
		return false
	}
	return slices.Equal(entry.Args, []string{"task-mcp", "--from-env"})
}

func antigravityTaskEntry(messenger string) map[string]any {
	tools := make(map[string]any, len(TaskToolNames)+len(ChatCoordinatorToolNames))
	for _, names := range [][]string{TaskToolNames, ChatCoordinatorToolNames} {
		for _, name := range names {
			tools[name] = map[string]bool{"eager": true}
		}
	}
	tools[ProjectChatTool] = map[string]bool{"eager": true}
	return map[string]any{
		"command": messenger,
		"args":    []string{"task-mcp", "--from-env"},
		"tools":   tools,
	}
}

func parseAntigravityEvent(e map[string]any, r *TaskEventResult, note func(string)) {
	switch e["event"] {
	case "init":
		id, _ := e["conversation_id"].(string)
		if !uuidPattern.MatchString(id) || r.Session != "" || r.Failure != "" {
			r.Failure = "Antigravity did not report a valid initial conversation UUID"
			return
		}
		note(id)
		init, _ := e["init"].(map[string]any)
		if model, _ := init["model"].(string); len(model) <= 120 {
			r.Model = model
		}
	case "step_update":
		step, _ := e["step_update"].(map[string]any)
		if id, _ := step["conversation_id"].(string); r.Session != "" {
			note(id)
		}
		if step["step_type"] == "agent_response" {
			text, _ := step["text_delta"].(string)
			r.noteText(text)
		}
	case "result":
		result, _ := e["result"].(map[string]any)
		id, _ := result["conversation_id"].(string)
		status, _ := result["status"].(string)
		if r.Session != "" {
			note(id)
		}
		if r.Completed {
			r.Failure = "Antigravity reported more than one result"
			return
		}
		if id != "" && id == r.Session && !r.Conflicting && r.Failure == "" && r.Usage == nil {
			// The final result already includes cache reads in input and
			// reasoning in output. Neither total describes window occupancy.
			u, _ := result["usage"].(map[string]any)
			input, iok := count(u["input_tokens"])
			output, ook := count(u["output_tokens"])
			cached, cok := count(u["cache_read_tokens"])
			if iok && ook && input <= 1<<53 && output <= 1<<53 && input+output > 0 &&
				(u["cache_read_tokens"] == nil || cok && cached <= input) {
				r.Usage = &Usage{Input: input, Cached: cached, Output: output}
			}
		}
		text, _ := result["response"].(string)
		if status == "SUCCESS" {
			r.noteReply(text)
		} else {
			r.noteText(text)
		}
		if status == "SUCCESS" && r.Session != "" && id == r.Session && r.Failure == "" && !r.Conflicting {
			r.Completed = true
			return
		}
		r.Failure = "Antigravity did not confirm a successful result for the worker conversation"
		if detail, _ := result["error"].(string); detail != "" {
			r.Failure = withErrorText("Antigravity error", detail)
			r.noteFailure(detail, taskNow())
		}
	}
}

func antigravityFeedEntries(e map[string]any) []FeedEntry {
	if e["event"] != "step_update" {
		return nil
	}
	step, _ := e["step_update"].(map[string]any)
	if step["step_type"] == "agent_response" {
		if text, _ := step["text_delta"].(string); text != "" {
			return []FeedEntry{{Kind: "text_delta", Text: text}}
		}
	}
	if step["step_type"] != "tool" || step["tool_name"] != "run_command" {
		return nil
	}
	index, ok := step["step_index"].(float64)
	if !ok || index < 0 || index != float64(int(index)) {
		return nil
	}
	id := "agy-" + strconv.Itoa(int(index))
	info, _ := step["tool_info"].(map[string]any)
	params, _ := info["parameters"].(map[string]any)
	command, _ := params["CommandLine"].(string)
	switch step["state"] {
	case "ACTIVE":
		return []FeedEntry{{Kind: "command_start", Title: id, Text: command}}
	case "DONE":
		feed := []FeedEntry{{Kind: "command_end", Title: id}}
		if command != "" {
			feed = append(feed, FeedEntry{Kind: "tool", Title: "command_execution", Text: command})
		}
		return feed
	}
	return nil
}
