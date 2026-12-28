package localagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisibleWriteReadback(t *testing.T) {
	body := strings.Repeat("x=12345678\n", 90) + "path.append(x)\npath.pop()\n"
	write, _ := json.Marshal(map[string]string{"path": "file.py", "content": body})
	tool := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	for _, tc := range []struct {
		name, read, change string
		short              bool
	}{
		{"exact", `{"path":"file.py"}`, "", true},
		{"range", `{"path":"file.py","end_line":65}`, "", false},
		{"different", `{"path":"other.py"}`, "", false},
		{"edited elsewhere", `{"path":"file.py"}`, "changed", false},
		{"missing newline", `{"path":"file.py"}`, "trim", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			if err := os.WriteFile(filepath.Join(ws, "other.py"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			c := &scriptedClient{turns: []ChatResult{tool("1", "write_file", string(write)), {Text: "DONE"}, tool("2", "read_file", tc.read), {Text: "DONE"}}}
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, Client: c, Workspace: ws, InitialUser: "Edit file.py. Reply exactly DONE.", Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"}), Emit: func(e Event) {
				if e.Type != "self_review" || tc.change == "" {
					return
				}
				revised := strings.TrimSuffix(body, "\n")
				if tc.change == "changed" {
					revised = body + "changed"
				}
				if err := os.WriteFile(filepath.Join(ws, "file.py"), []byte(revised), 0600); err != nil {
					t.Fatal(err)
				}
			}})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != 4 {
				t.Fatalf("%+v %v", res, err)
			}
			h := c.calls[3].Messages
			last := h[len(h)-1]
			if strings.Contains(last.Content, "lines 91 and 92") != tc.short {
				t.Fatalf("unexpected review evidence on readback: %.220s", last.Content)
			}
			if strings.Contains(last.Content, "Preserve working code") != tc.short {
				t.Fatal(last.Content)
			}
			if last.ToolCallID != "2" || !strings.Contains(last.Content, "DONE") || strings.Contains(last.Content, "matches write_file") != tc.short || strings.Contains(last.Content, "1: x=") == tc.short || tc.change == "changed" && !strings.Contains(last.Content, "changed") {
				t.Fatalf("unexpected read result: %.220s", last.Content)
			}
		})
	}
}

func TestVisibleWriteRequiresIntactContext(t *testing.T) {
	call := ToolCall{ID: "first", Type: "function", Function: ToolFunction{Name: "write_file", Arguments: `{"path":"file.py","content":"contents"}`}}
	wrote := Message{Role: "assistant", ToolCalls: []ToolCall{call}}
	ok := Message{Role: "tool", Name: "write_file", ToolCallID: "first", Content: "wrote 8 bytes to file.py"}
	const args = `{"path":"file.py"}`
	if !visibleWriteMatches([]Message{wrote, ok}, args, "contents") {
		t.Fatal("missing visible pair")
	}
	for _, history := range [][]Message{
		{ok}, {wrote}, {wrote, ok, {Role: "tool", Name: "edit_file"}},
		{wrote, {Role: "tool", Name: "write_file", ToolCallID: "first", Content: "failed"}},
		{wrote, {Role: "tool", Name: "write_file", ToolCallID: "second", Content: ok.Content}},
		{{Role: "assistant", ToolCalls: []ToolCall{call, call}}, ok},
		{{Role: "user", Content: "compacted"}, ok},
	} {
		if visibleWriteMatches(history, args, "contents") {
			t.Errorf("reused absent or stale write: %v", history)
		}
	}
}

func TestReviewRepeatedRangeWithReplyHint(t *testing.T) {
	const read = `{"path":"file.py","end_line":65}`
	body := strings.Repeat("x=12345678\n", 90)
	write, _ := json.Marshal(map[string]string{"path": "file.py", "content": body})
	tool := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	for _, changed := range []bool{false, true} {
		name := "unchanged"
		if changed {
			name = "changed"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			client := &scriptedClient{turns: []ChatResult{
				tool("write", "write_file", string(write)),
				{Text: "DONE"},
				tool("first", "read_file", read),
				tool("second", "read_file", read),
				tool("third", "read_file", read),
				{Text: "DONE"},
			}}
			result, err := Run(t.Context(), RunOptions{
				OwnerChat: true, Workspace: root, SkillRoots: []string{root}, Client: client,
				InitialUser: "Edit file.py. Reply exactly DONE.",
				Snapshot:    NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"}),
				Emit: func(e Event) {
					if changed && e.Type == "command_end" && e.Title == "first" {
						revised := strings.Replace(body, "x=12345678", "x=87654321", 1)
						if err := os.WriteFile(filepath.Join(root, "file.py"), []byte(revised), 0600); err != nil {
							t.Fatal(err)
						}
					}
				},
			})
			if err != nil || !result.Completed || result.FinalText != "DONE" || result.ReviewReminders != 1 || len(client.calls) != len(client.turns) {
				t.Fatalf("unexpected run outcome: %+v, %v", result, err)
			}
			messages := client.calls[5].Messages
			reads := make(map[string]string)
			for _, m := range messages {
				if m.Name == "read_file" {
					reads[m.ToolCallID] = m.Content
				}
			}
			if !strings.Contains(reads["first"], "65: x=12345678") || !strings.Contains(reads["first"], "[Kotel:") {
				t.Fatal("first read must provide file evidence and its reply hint")
			}
			if !strings.Contains(reads["second"], "[Kotel:") {
				t.Fatal("the second read must keep its reply hint")
			}
			if changed {
				if !strings.Contains(reads["second"], "1: x=87654321") || !strings.Contains(reads["third"], "This range is unchanged") {
					t.Fatal("a changed range must be sent in full before compressing a subsequent read")
				}
			} else if !strings.Contains(reads["second"], "This range is unchanged") || strings.Contains(reads["second"], "65: x=12345678") ||
				!strings.Contains(reads["third"], "Duplicate tool call blocked") {
				t.Fatal("an unchanged range must use the visible evidence and retain the duplicate limit")
			}
			t.Logf("read results: %d, %d, %d bytes", len(reads["first"]), len(reads["second"]), len(reads["third"]))
		})
	}
}

func TestReviewKeepsDraftOnBlindReplacement(t *testing.T) {
	tool := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	for _, tc := range []struct {
		name, read, want string
	}{
		{"blind", "", "x=1\ny=2"},
		{"partial", `{"path":"file.py","end_line":1}`, "x=1\ny=2"},
		{"other", `{"path":"other.py"}`, "x=1\ny=2"},
		{"checked", `{"path":"file.py"}`, "x=3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			c := &scriptedClient{turns: []ChatResult{
				tool("1", "write_file", `{"path":"file.py","content":"x=1\ny=2"}`),
				{Text: "DONE"},
				tool("2", "write_file", `{"path":"other.py","content":"ok"}`),
			}}
			if tc.read != "" {
				c.turns = append(c.turns, tool("3", "read_file", tc.read))
			}
			c.turns = append(c.turns, tool("4", "write_file", `{"path":"./file.py","content":"x=3"}`), ChatResult{Text: "check result"})
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, Workspace: root, SkillRoots: []string{root}, Client: c, InitialUser: "Update the file. Reply exactly DONE.", Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"})})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != len(c.turns) {
				t.Fatalf("%+v %v", res, err)
			}
			for name, want := range map[string]string{"file.py": tc.want, "other.py": "ok"} {
				if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
					t.Fatalf("%s = %q, want %q (%v)", name, got, want, err)
				}
			}
			msgs := c.calls[len(c.calls)-1].Messages
			last := msgs[len(msgs)-1]
			if last.ToolCallID != "4" || strings.Contains(last.Content, "edit_file") != (tc.want != "x=3") {
				t.Fatal(last.Content)
			}
		})
	}
}

func TestReviewProtectsEachDraftAndRechecksBytes(t *testing.T) {
	tool := func(id, name, args string) ChatResult {
		return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
	}
	for _, tc := range []struct{ name, external, want string }{
		{"fresh", "", "fixed"},
		{"changed size", "preserved", "preserved"},
		{"same size", "owner", "owner"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			c := &scriptedClient{turns: []ChatResult{
				tool("1", "write_file", `{"path":"a","content":"draft"}`),
				tool("2", "write_file", `{"path":"b","content":"left=1"}`),
				{Text: "ready for review"},
				tool("3", "read_file", `{"path":"./a"}`),
				tool("4", "write_file", `{"path":"a","content":"fixed"}`),
				tool("5", "write_file", `{"path":"./b","content":"discarded"}`),
				tool("6", "edit_file", `{"path":"b","target":"1","replacement":"2"}`),
				{Text: "check result"},
			}}
			modified := false
			res, err := Run(t.Context(), RunOptions{
				OwnerChat: true, Workspace: root, SkillRoots: []string{root}, Client: c, InitialUser: "Update both files.",
				Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"}),
				Emit: func(e Event) {
					if tc.external != "" && e.Type == "command_end" && e.Title == "3" {
						if err := os.WriteFile(filepath.Join(root, "a"), []byte(tc.external), 0600); err != nil {
							t.Fatal(err)
						}
						modified = true
					}
				}})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != len(c.turns) || modified != (tc.external != "") {
				t.Fatalf("%+v %v, external edit: %t", res, err, modified)
			}
			for name, want := range map[string]string{"a": tc.want, "b": "left=2"} {
				if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
					t.Errorf("%s = %q, want %q (%v)", name, got, want, err)
				}
			}
		})
	}
}

func TestReviewBatchReadback(t *testing.T) {
	a := strings.Repeat("a", 1536)
	b := strings.Repeat("b", 1536)
	call := func(id, name, path, body string) ToolCall {
		args := map[string]string{"path": path}
		if body != "" {
			args["content"] = body
		}
		raw, _ := json.Marshal(args)
		return ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: string(raw)}}
	}
	root := t.TempDir()
	c := &scriptedClient{turns: []ChatResult{
		{ToolCalls: []ToolCall{call("1", "write_file", "a", a), call("2", "write_file", "b", b)}},
		{Text: "done"},
		{ToolCalls: []ToolCall{call("3", "read_file", "a", ""), call("4", "read_file", "b", "")}},
		{Text: "done"},
	}}
	res, err := Run(t.Context(), RunOptions{OwnerChat: true, Workspace: root, SkillRoots: []string{root}, Client: c, InitialUser: "Update both files.", Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"})})
	if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	h := c.calls[3].Messages
	for _, m := range h[len(h)-2:] {
		if m.Name != "read_file" || len(m.Content) >= 512 || !strings.Contains(m.Content, "matches write_file") {
			t.Fatalf("missing compact read: %.120s", m.Content)
		}
	}
	batch := Message{Role: "assistant", ToolCalls: c.turns[0].ToolCalls}
	ok1 := Message{Role: "tool", Name: "write_file", ToolCallID: "1", Content: "wrote 1536 bytes to a"}
	ok2 := Message{Role: "tool", Name: "write_file", ToolCallID: "2", Content: "wrote 1536 bytes to b"}
	const args = `{"path":"a"}`
	if visibleWriteMatches([]Message{batch, ok1, ok2}, args, b) || visibleWriteMatches([]Message{batch, ok1}, args, a) || visibleWriteMatches([]Message{batch, ok2, ok1}, args, a) {
		t.Fatal("unpaired or stale batch")
	}
}

func TestReviewTargetedEditsRequireCurrentDraft(t *testing.T) {
	for _, tc := range []struct{ name, when string }{
		{"after write", "self_review"}, {"after full read", "full"}, {"after partial read", "partial"}, {"after targeted edit", "edit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tool := func(id, name, args string) ChatResult {
				return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
			}
			c := &scriptedClient{turns: []ChatResult{
				tool("1", "write_file", `{"path":"a","content":"rate=1\nsum=1"}`),
				tool("2", "write_file", `{"path":"b","content":"ok"}`),
				{Text: "ready"},
			}}
			switch tc.when {
			case "full":
				c.turns = append(c.turns, tool("full", "read_file", `{"path":"./a"}`))
			case "partial":
				c.turns = append(c.turns, tool("partial", "read_file", `{"path":"a","start_line":2}`))
			case "edit":
				c.turns = append(c.turns, tool("edit", "edit_file", `{"path":"a","target":"rate=1","replacement":"rate=2"}`))
			}
			c.turns = append(c.turns,
				tool("stale", "edit_file", `{"path":"./a","target":"sum=1","replacement":"sum=2"}`),
				tool("refresh", "read_file", `{"path":"a","end_line":1}`),
				tool("replace", "write_file", `{"path":"a","content":"sum=3"}`),
				tool("fix", "edit_file", `{"path":"a","target":"sum=1","replacement":"sum=3"}`),
				tool("again", "edit_file", `{"path":"a","target":"sum=3","replacement":"sum=4"}`),
				ChatResult{Text: "done"})
			path := filepath.Join(root, "a")
			res, err := Run(t.Context(), RunOptions{
				OwnerChat: true, Workspace: root, SkillRoots: []string{root}, Client: c, InitialUser: "Update both files.",
				Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"}),
				Emit: func(e Event) {
					if e.Type == "self_review" && tc.when == e.Type || e.Type == "command_end" && tc.when == e.Title {
						if err := os.WriteFile(path, []byte("rate=3\nsum=1"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != len(c.turns) {
				t.Fatalf("%+v %v", res, err)
			}
			msgs := c.calls[len(c.calls)-1].Messages
			matched := false
			review := c.calls[3].Messages
			if strings.Contains(review[len(review)-1].Content, `Changed since your last write: "a".`) != (tc.when == "self_review") {
				t.Fatal("unexpected draft change notice")
			}
			for _, m := range msgs {
				if m.ToolCallID == "stale" && strings.Contains(m.Content, "read_file") {
					matched = true
				}
			}
			if !matched {
				t.Error("did not request fresh evidence for a stale targeted edit")
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "rate=3\nsum=4" {
				t.Fatalf("got %q (%v)", got, err)
			}
		})
	}
}

func TestReviewChangedDraftScope(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	tb := &Toolbox{Workspace: root, FullAccess: true, reviewFiles: map[string]*reviewRead{}}
	for _, name := range []string{"a", "b", "same", "large", "missing", outside} {
		path := name
		if name != outside {
			path = filepath.Join(root, name)
		}
		initial := "old"
		if name == "large" {
			initial = strings.Repeat("a", 16<<10+1)
		}
		tb.reviewFiles[path] = fingerprint([]byte(initial))
		if name != "missing" {
			content := "new"
			if name == "b" {
				content = "extra"
			}
			if name == "same" {
				content = initial
			}
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	link := filepath.Join(root, "link")
	if os.Symlink(outside, link) == nil {
		tb.reviewFiles[link] = fingerprint([]byte("old"))
	}
	if got := strings.Join(tb.changedDrafts(), ","); got != `"a","b"` {
		t.Fatal(got)
	}
	for i := 0; i < 65; i++ {
		tb.reviewFiles[filepath.Join(root, strings.Repeat("x", i+1))] = nil
	}
	if len(tb.changedDrafts()) != 0 {
		t.Fatal("unbounded review scan")
	}
}

func TestReviewProtectsFirstWriteBeforeProposedAnswer(t *testing.T) {
	for _, tc := range []struct{ name, read, want string }{
		{"blind", "", "new\nsaved"},
		{"other", `{"path":"b"}`, "new\nsaved"},
		{"partial", `{"path":"a","end_line":1}`, "new\nsaved"},
		{"fresh", `{"path":"a"}`, "fixed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			for _, name := range []string{"a", "b"} {
				if err := os.WriteFile(filepath.Join(ws, name), []byte("starter"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			tool := func(id, name, args string) ChatResult {
				return ChatResult{ToolCalls: []ToolCall{{ID: id, Type: "function", Function: ToolFunction{Name: name, Arguments: args}}}}
			}
			c := &scriptedClient{turns: []ChatResult{
				tool("before", "read_file", `{"path":"a"}`),
				tool("first", "write_file", `{"path":"a","content":"new\nsaved"}`),
				tool("noop", "write_file", `{"path":"./a","content":"new\nsaved"}`),
			}}
			if tc.read != "" {
				c.turns = append(c.turns, tool("refresh", "read_file", tc.read))
			}
			c.turns = append(c.turns, tool("second", "write_file", `{"path":"./a","content":"fixed"}`), ChatResult{Text: "proposal"}, ChatResult{Text: "checked"})
			res, err := Run(t.Context(), RunOptions{OwnerChat: true, Workspace: ws, SkillRoots: []string{ws}, Client: c, InitialUser: "Update the file.", Snapshot: NewTaskSnapshot(AgentConfig{Effort: EffortMedium}, EndpointConfig{Model: "mock-model"})})
			if err != nil || !res.Completed || res.ReviewReminders != 1 || len(c.calls) != len(c.turns) {
				t.Fatalf("%+v %v", res, err)
			}
			if got, err := os.ReadFile(filepath.Join(ws, "a")); err != nil || string(got) != tc.want {
				t.Fatalf("got %q, want %q (%v)", got, tc.want, err)
			}
			history := c.calls[len(c.calls)-2].Messages
			last := history[len(history)-1]
			if last.ToolCallID != "second" || strings.Contains(last.Content, "read_file") != (tc.want != "fixed") {
				t.Fatal(last)
			}
		})
	}
}
