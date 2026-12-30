package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

// ProjectChatSession remembers the roster delivered in one worker tool session.
// Only the opaque version stays here. On restart or failed delivery request a full roster.
type ProjectChatSession struct {
	mu      sync.Mutex
	version string
}

func (s *ProjectChatSession) Call(ctx context.Context, args json.RawMessage, call func(context.Context, json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var q map[string]json.RawMessage
	if err := json.Unmarshal(args, &q); err != nil || q == nil {
		return nil, errors.New("invalid project chat arguments")
	}
	delete(q, "known_roster")
	var action string
	if err := json.Unmarshal(q["action"], &action); err != nil {
		return nil, err
	}
	var refresh bool
	if raw, ok := q["include_people"]; ok {
		if err := json.Unmarshal(raw, &refresh); err != nil {
			return nil, err
		}
		delete(q, "include_people")
	}
	fetch := action == "history" || action == "inbox"
	if fetch && !refresh && s.version != "" {
		q["known_roster"], _ = json.Marshal(s.version)
	}
	input, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	data, err := call(ctx, input)
	if err != nil {
		s.version = ""
		return nil, err
	}
	if !fetch {
		return data, nil
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(data, &result); err != nil {
		s.version = ""
		return nil, err
	}
	raw, ok := result["roster_version"]
	if !ok {
		s.version = ""
		return data, nil
	}
	var version string
	if err := json.Unmarshal(raw, &version); err != nil {
		s.version = ""
		return nil, err
	}
	s.version = version
	delete(result, "roster_version")
	return json.Marshal(result)
}
