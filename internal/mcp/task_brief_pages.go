package mcp

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

const taskBriefWireBudget = 5000

func (s *taskToolSession) readTask(store *core.Store, run, receipt string, args map[string]any) (any, error) {
	if raw, present := args["offset"]; present {
		n, ok := raw.(float64)
		if !ok || len(args) != 1 || n < 1 || n >= float64(len(s.longBrief)) || n != float64(int(n)) ||
			!utf8.RuneStart(s.longBrief[int(n)]) {
			return nil, errors.New("use the next_offset from the previous page, or start with read_task({})")
		}
		if err := store.CheckTaskReceipt(run, receipt); err != nil {
			return nil, err
		}
		return s.briefPage(int(n)), nil
	}
	include, isBool := args["include_task"].(bool)
	if len(args) > 1 || (len(args) == 1 && !isBool) {
		return nil, errors.New("read_task takes include_task or offset")
	}
	brief, err := store.ReadTask(run, receipt, include)
	if err != nil {
		return nil, err
	}
	var paths []string
	if len(brief.Attachments) > 0 {
		paths, err = s.files.materialize(brief.Attachments)
		if err != nil {
			return nil, err
		}
	}
	encoded, err := json.Marshal(struct {
		core.TaskBrief
		Paths []string `json:"attachment_paths,omitempty"`
	}{brief, paths})
	if err != nil {
		return nil, err
	}
	s.longBrief = ""
	if brief.Provider == "antigravity" {
		wire, _ := json.Marshal(string(encoded))
		if len(wire) > taskBriefWireBudget {
			s.longBrief = localagent.PrioritizeTaskBrief(string(encoded))
			return s.briefPage(0), nil
		}
	}
	return json.RawMessage(encoded), nil
}

type taskBriefPage struct {
	Text       string `json:"page"`
	NextOffset int    `json:"next_offset,omitempty"`
}

func (s *taskToolSession) briefPage(offset int) taskBriefPage {
	end := min(len(s.longBrief), offset+2500)
	for {
		for end < len(s.longBrief) && !utf8.RuneStart(s.longBrief[end]) {
			end--
		}
		page := taskBriefPage{Text: s.longBrief[offset:end]}
		if end < len(s.longBrief) {
			page.NextOffset = end
		}
		// The MCP response transports this JSON inside a text block.
		encoded, _ := json.Marshal(page)
		wire, _ := json.Marshal(string(encoded))
		if len(wire) <= taskBriefWireBudget {
			return page
		}
		end = offset + (end-offset)/2
	}
}
