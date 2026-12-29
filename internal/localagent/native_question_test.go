package localagent

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
)

type nativeQuestionSink struct {
	workerChatPromptSink
	askCount int
	askErr   error
}

func (s *nativeQuestionSink) Ask(text string) error {
	s.askCount++
	s.asked = text
	return s.askErr
}

func TestNativeFinalQuestion(t *testing.T) {
	for _, tc := range []struct {
		final, question string
		invalid         bool
	}{
		{final: "Ready?"},
		{final: "Documented the syntax:\nKOTEL_ASK \"Which file?\""},
		{final: "```\nKOTEL_ASK \"Which file?\"\n```"},
		{final: "KOTEL_ASKED successfully"},
		{final: "  KOTEL_ASK \"Which \\\"tile\\\"?\\nA or B?\"\n", question: "Which \"tile\"?\nA or B?"},
		{final: "KOTEL_ASK", invalid: true},
		{final: "KOTEL_ASK null", invalid: true},
		{final: "KOTEL_ASK \"  \"", invalid: true},
		{final: "KOTEL_ASK Which file?", invalid: true},
		{final: "KOTEL_ASK \"Where?\"\nKOTEL_IMAGES [\"out.png\"]", invalid: true},
	} {
		got, err := nativeFinalQuestion(tc.final)
		if got != tc.question || (err != nil) != tc.invalid {
			t.Errorf("parse %q: got %q, error %v", tc.final, got, err)
		}
	}
}

func TestNativeQuestionDisposition(t *testing.T) {
	const wire = `KOTEL_ASK "Which file?"`
	for _, tc := range []struct {
		name, engine, final, wantText, wantReport string
		owner, shouldAsk, fail, lostReply         bool
	}{
		{name: "recover confirmed question", engine: "antigravity", final: wire, wantText: "Which file?", shouldAsk: true, lostReply: true},
		{name: "receipt refused", engine: "antigravity", final: wire, shouldAsk: true, fail: true},
		{name: "malformed question", engine: "antigravity", final: "KOTEL_ASK []", fail: true},
		{name: "ordinary report", engine: "antigravity", final: "Compared A and B.", wantText: "Compared A and B.", wantReport: "Compared A and B."},
		{name: "another shared agent", engine: "codex", final: wire, wantText: wire, wantReport: wire},
		{name: "direct owner chat", engine: "antigravity", final: wire, wantText: wire, owner: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var starts, recoveries atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req NativeExchange
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if req.Model != "" {
					starts.Add(1)
					canAsk := tc.engine == "antigravity" && !tc.owner
					if strings.Contains(req.Brief, adapters.NativeQuestionMarker) != canAsk {
						t.Error("question instructions do not match this route")
					}
					if canAsk && (!strings.Contains(req.Brief, adapters.NativeProjectChatInstructions) || strings.Contains(req.Brief, "ask_owner")) {
						t.Error("native chat brief advertises unavailable tools or omits chat guidance")
					}
					if tc.lostReply {
						w.Header().Set(ModelGatewayHeader, "transport")
						w.WriteHeader(http.StatusBadGateway)
						return
					}
				}
				if req.Recover {
					recoveries.Add(1)
				}
				json.NewEncoder(w).Encode(NativeReply{Sequence: 1, Final: tc.final})
			}))
			defer server.Close()
			sink := &nativeQuestionSink{workerChatPromptSink: workerChatPromptSink{&fakeSink{taskText: "test task"}, true}}
			if tc.fail && tc.shouldAsk {
				sink.askErr = errors.New("receipt refused")
			}
			j, err := OpenJournal(filepath.Join(t.TempDir(), "journal"))
			if err != nil {
				t.Fatal(err)
			}
			ep := EndpointConfig{ID: FormatNetworkEndpointID("peer", NativeEndpoint(tc.engine, "personal")),
				Computer: "peer", Engine: tc.engine, Mode: EndpointModeNetworkProxy, BaseURL: server.URL, APIKey: "test"}
			opts := RunOptions{Sink: sink, OwnerChat: tc.owner, Workspace: t.TempDir(), Snapshot: TaskSnapshot{Endpoint: ep}}
			result, err := runNativeWorkspace(t.Context(), opts, j, nil, "session", "model", func(Event) {})
			if (err != nil) != tc.fail || result.Completed == tc.fail || result.FinalText != tc.wantText || sink.reported != tc.wantReport {
				t.Fatalf("result %+v, report %q, error %v", result, sink.reported, err)
			}
			wantAsks, wantRecoveries := 0, int32(0)
			if tc.shouldAsk {
				wantAsks = 1
				if sink.asked != "Which file?" {
					t.Errorf("unexpected question %q", sink.asked)
				}
			}
			if tc.lostReply {
				wantRecoveries = 1
			}
			if sink.askCount != wantAsks {
				t.Errorf("asked %d times, want %d", sink.askCount, wantAsks)
			}
			if starts.Load() != 1 || recoveries.Load() != wantRecoveries {
				t.Errorf("starts %d, recovery reads %d", starts.Load(), recoveries.Load())
			}
			if tc.shouldAsk && !tc.fail {
				history, _, err := j.Load()
				if err != nil || len(history) != 2 || history[1].Role != "assistant" || history[1].Content != tc.wantText {
					t.Errorf("question in journal: %+v, error %v", history, err)
				}
			}
		})
	}
}
