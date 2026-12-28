package localagent

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestHarnessAdapterContract(t *testing.T) {
	streams := map[string]string{
		"opencode": `{"type":"text","part":{"text":"ok"}}
{"type":"step_finish","part":{"reason":"stop"}}`,
		"pi": `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"text","text":"ok"}]}}
{"type":"agent_settled"}`,
		"codex-cli": `{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}
{"type":"turn.completed"}`,
		"qwen-code": `{"type":"result","result":"ok","subtype":"success"}`,
	}
	seen := make(map[string]bool)
	for _, id := range ExternalHarnessIDs {
		h, ok := HarnessPackages[id]
		if !ok || seen[id] || h.Name == "" || h.Pkg == "" || h.Bin == "" || h.lineLimit <= 0 || h.harnessAdapter == nil || streams[id] == "" {
			t.Fatal("incomplete or duplicate registration", id)
		}
		seen[id] = true
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			for origin, stream := range streams {
				answer, err := harnessOutput(strings.NewReader(stream), id)
				if id == origin {
					if err != nil || answer.Text != "ok" {
						t.Fatal(answer, err)
					}
				} else if err == nil || answer.Text != "" {
					t.Fatalf("accepted %s as %s", origin, id)
				}
			}
			for _, tail := range []string{streams[id], "{", `{"type":"error","error":{"message":"PRIVATE"}}`} {
				answer, err := harnessOutput(strings.NewReader(streams[id]+"\n"+tail), id)
				if err == nil || answer.Text != "" || strings.Contains(err.Error(), "PRIVATE") {
					t.Fatalf("unsafe completion %+v, %v", answer, err)
				}
			}
		})
	}
	if len(seen) != len(HarnessPackages) || len(streams) != len(seen) {
		t.Fatal("inconsistent catalog")
	}
	for _, id := range []string{"", "kotel", "unknown"} {
		if _, err := harnessOutput(strings.NewReader(streams["opencode"]), id); !errors.Is(err, unknownHarness) {
			t.Fatal(id, err)
		}
	}
}

func TestHarnessPerRunToolState(t *testing.T) {
	// Identical tool IDs in two overlapping sessions must never cross streams.
	for i := 0; i < 16; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			a, b := HarnessPackages["qwen-code"].newDecoder(), HarnessPackages["qwen-code"].newDecoder()
			var actions []string
			out := harnessOutputState{progress: func(_ int, action string, _ time.Duration, _ string, _ *int) { actions = append(actions, action) }}
			for _, step := range []struct {
				decoder harnessDecoder
				event   string
			}{
				{a, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"same","name":"read_file"}]}}`},
				{b, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"same","name":"write_file"}]}}`},
				{a, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"same"}]}}`},
				{b, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"same","is_error":true}]}}`},
			} {
				if err := step.decoder.consume([]byte(step.event), &out); err != nil {
					t.Fatal(err)
				}
			}
			if strings.Join(actions, ",") != "read,start,write_error,start" {
				t.Fatal(actions)
			}
		})
	}
}

func TestHarnessReverseCommandConfirmation(t *testing.T) {
	const upstream = `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","name":"exec_command","call_id":"private-A"},{"type":"function_call","name":"exec_command","call_id":"private-B"}]}}
`
	const cli = `{"type":"item.completed","item":{"id":"i2","call_id":"private-B","type":"command_execution","exit_code":1}}
{"type":"item.completed","item":{"id":"i1","call_id":"private-A","type":"command_execution","exit_code":0}}
{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}
{"type":"turn.completed"}`
	result, err := decodeHarnessResponses(strings.NewReader(upstream), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, early := range []bool{false, true} {
		var events []string
		codes := make(map[string]string)
		m := harnessMonitor{adapter: HarnessPackages["codex-cli"], calls: 1, emit: func(e Event) {
			events = append(events, e.Description)
			if strings.HasPrefix(e.Text, "command_exit:") {
				codes[e.Description] = e.Text
			}
		}}
		if !early {
			m.observe(1, result, time.Second, "")
		}
		if _, err := readHarnessOutput(strings.NewReader(cli), "codex-cli", m.progress); err != nil {
			t.Fatal(err)
		}
		if early {
			m.observe(1, result, time.Second, "")
		}
		joined := strings.Join(events, ",")
		if len(m.pendingTools) != 0 || len(m.earlyTools) != 0 || len(events) != 4 || !strings.Contains(joined, "bash_error::slot=1") || strings.Contains(joined, "private") {
			t.Fatal(events)
		}
		if len(codes) != 2 || codes["local:harness:1:bash"] != "command_exit:0" || codes["local:harness:1:bash_error::slot=1"] != "command_exit:1" {
			t.Fatalf("exit codes attached to the wrong calls: %v", codes)
		}
	}
}

func TestHarnessEventFieldsExpire(t *testing.T) {
	const cli = `{"type":"item.completed","item":{"type":"command_execution","call_id":"one","exit_code":1}}
{"type":"item.completed","item":{"type":"command_execution"}}
{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}
{"type":"turn.completed"}`
	var actions []string
	var codes []int
	_, err := readHarnessOutput(strings.NewReader(cli), "codex-cli", func(_ int, action string, _ time.Duration, id string, code *int) {
		actions = append(actions, action+"/"+id)
		if code != nil {
			codes = append(codes, *code)
		}
	})
	if err != nil || strings.Join(actions, ",") != "bash_error/one,bash/" || len(codes) != 1 || codes[0] != 1 {
		t.Fatal(actions, codes, err)
	}
}

func TestCodexMessagePhase(t *testing.T) {
	const progress = `{"type":"item.completed","item":{"type":"agent_message","phase":"commentary","text":"progress"}}` + "\n"
	const partial = `{"type":"item.completed","item":{"type":"agent_message","phase":"partial_answer","text":"partial"}}` + "\n"
	const final = `{"type":"item.completed","item":{"type":"agent_message","phase":"final_answer","text":"answer"}}` + "\n"
	const legacy = `{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}` + "\n"
	const done = `{"type":"turn.completed","usage":{"input_tokens":37,"output_tokens":9}}`
	for _, raw := range []string{progress + partial + final + done, final + progress + done, progress + legacy + done} {
		got, err := harnessOutput(strings.NewReader(raw), "codex-cli")
		if err != nil || got.Text != "answer" || got.Usage.PromptTokens != 37 || got.Usage.CompletionTokens != 9 {
			t.Fatal(got, err)
		}
	}
	for _, raw := range []string{progress + done, partial + done, final, final + `{"type":"turn.failed"}`} {
		if _, err := harnessOutput(strings.NewReader(raw), "codex-cli"); err == nil {
			t.Fatalf("accepted incomplete answer %s", raw)
		}
	}
}
