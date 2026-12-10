package adapters

import (
	"testing"
)

func TestLocalTaskArgsAndEventParsing(t *testing.T) {
	args, err := TaskArgs(TaskRunSpec{
		Provider:  "local",
		CLI:       "kotel",
		Messenger: "/usr/local/bin/kotel",
		DB:        "/data/kotel.sqlite",
		RunID:     "run-1",
		Receipt:   "rcpt-1",
		Profile:   ProfileWorker,
		Session:   "local-sess-1",
		Resume:    true,
		Model:     "Qwen4-35B-A3B",
	})
	if err != nil {
		t.Fatalf("TaskArgs(local) failed: %v", err)
	}
	if len(args) < 6 || args[1] != "local-worker" {
		t.Fatalf("unexpected local args: %v", args)
	}

	var res TaskEventResult
	ParseTaskEvent("local", []byte(`{"type":"session_init","session_id":"local-sess-1","model":"Qwen4-35B-A3B"}`), &res)
	ParseTaskEvent("local", []byte(`{"type":"usage","usage":{"prompt_tokens":400,"cached_tokens":320,"completion_tokens":50}}`), &res)
	ParseTaskEvent("local", []byte(`{"type":"completed","text":"Done"}`), &res)

	if res.Session != "local-sess-1" || res.Model != "Qwen4-35B-A3B" || !res.Completed {
		t.Fatalf("unexpected parsed result: %+v", res)
	}
	if res.Usage == nil || res.Usage.Input != 400 || res.Usage.Cached != 320 || res.Usage.Output != 50 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}

	entries := TaskFeedEntries("local", []byte(`{"type":"command_start","title":"c1","text":"read_file","description":"{\"path\":\"a.go\"}"}`))
	if len(entries) != 1 || entries[0].Kind != "command_start" || entries[0].Text != "read_file" {
		t.Fatalf("unexpected feed entries: %+v", entries)
	}
}
