package localagent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
)

// One official CLI invocation owns the turn. The project worker only responds
// to MCP calls. It never samples the model or asks the CLI for a decision.
const NativeTurnPath = "/agent/turn"

type NativeExchange struct {
	Session  string    `json:"session"`
	Model    string    `json:"model,omitempty"`
	Brief    string    `json:"brief,omitempty"`
	Tools    []ToolDef `json:"tools,omitempty"`
	ResultID string    `json:"result_id,omitempty"`
	Output   string    `json:"output,omitempty"`
	Failed   bool      `json:"failed,omitempty"`
	Stop     bool      `json:"stop,omitempty"`
}
type NativeReply struct {
	Call  *ToolCall    `json:"call,omitempty"`
	Final string       `json:"final,omitempty"`
	Error string       `json:"error,omitempty"`
	Usage UsageMetrics `json:"usage,omitempty"`
}

func (opts RunOptions) nativeWorkspace() bool {
	ep := opts.Snapshot.Endpoint
	peer, id, ok := ParseNetworkEndpointID(ep.ID)
	return ok && peer == ep.Computer && ep.Mode == EndpointModeNetworkProxy && strings.HasPrefix(id, NativeEndpoint(ep.Engine, ""))
}

func nativeExchange(ctx context.Context, ep EndpointConfig, exchange NativeExchange) (NativeReply, error) {
	var reply NativeReply
	raw, err := json.Marshal(exchange)
	if err != nil {
		return reply, err
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(ep.BaseURL, "/")+NativeTurnPath, bytes.NewReader(raw))
	if err != nil {
		return reply, err
	}
	if req.URL.Hostname() != "127.0.0.1" || req.URL.Scheme != "http" || ep.APIKey == "" {
		return reply, errors.New("недоступен канал инструментов проекта")
	}
	req.Header.Set("Authorization", "Bearer "+ep.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		// A url.Error would put the private loopback route in task history.
		if ctx.Err() == context.Canceled {
			return reply, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return reply, fmt.Errorf("Компьютер агента не ответил вовремя: %w", context.DeadlineExceeded)
		}
		return reply, errors.New("Соединение с компьютером агента прервано")
	}
	defer resp.Body.Close()
	// Never surface a remote response body, URL or session ID in task history.
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		return reply, errors.New("Компьютер агента отклонил запрос (HTTP 403). Проверьте доступ к агенту и его вход в аккаунт.")
	case http.StatusConflict:
		return reply, errors.New("Сессия удалённого агента недоступна или занята (HTTP 409).")
	case http.StatusBadGateway:
		return reply, modelHTTPProblem(resp, true)
	default:
		return reply, fmt.Errorf("Не удалось связаться с компьютером агента (HTTP %d).", resp.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&reply) != nil {
		return reply, errors.New("не удалось прочитать ответ агента")
	}
	if reply.Error != "" {
		return reply, errors.New(reply.Error)
	}
	return reply, nil
}

func runNativeWorkspace(ctx context.Context, opts RunOptions, j *SessionJournal, history []Message, session, model string, emit func(Event)) (r RunResult, err error) {
	r.SessionID, r.Model = session, model
	defer func() {
		if err != nil {
			r.Failure = "agent_error"
			emit(Event{Type: "failed", Failure: r.Failure, Text: err.Error()})
		}
	}()
	user := opts.InitialUser
	if opts.Sink != nil {
		user, err = opts.Sink.ReadTask(true)
		if err != nil {
			return r, err
		}
	}
	if strings.TrimSpace(user) == "" || opts.Messenger || opts.Benchmark {
		return r, errors.New("задание для сетевого агента недоступно")
	}
	ep := opts.Snapshot.Endpoint
	box := NewToolbox(opts.Workspace, opts.Snapshot.Agent.ReadOnly, opts.FullAccess, false, opts.Sink, ResolveEffortProfile(opts.Snapshot).StepTimeout)
	box.splitWorkspace = true
	var tools []ToolDef
	allowed := map[string]bool{}
	for _, d := range box.Definitions() {
		switch d.Function.Name {
		case "read_file", "edit_file", "write_file", "list_files", "grep", "run_command":
			tools = append(tools, d)
			allowed[d.Function.Name] = true
		}
	}
	// A follow-up starts a fresh official session. Only visible conversation
	// messages accompany the current receipt, never credentials or tool state.
	var prior strings.Builder
	for _, m := range history {
		if m.Role == "assistant" || m.Role == "user" {
			prior.WriteString(m.Role + "\n" + m.Content + "\n")
		}
	}
	brief := user
	if prior.Len() > 0 {
		brief = "Prior conversation:\n" + prior.String() + "\nCurrent request:\n" + user
	}
	if err = j.AppendMessage(Message{Role: "user", Content: user}); err != nil {
		return r, err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	id := hex.EncodeToString(nonce[:])
	exchange := NativeExchange{Session: id, Model: model, Brief: brief, Tools: tools}
	defer func() {
		if !r.Completed && !strings.HasPrefix(opts.Snapshot.Agent.ID, "team-project-") {
			stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, _ = nativeExchange(stop, ep, NativeExchange{Session: id, Stop: true})
		}
	}()
	seen := map[string]bool{}
	for {
		var reply NativeReply
		var e error
		if strings.HasPrefix(opts.Snapshot.Agent.ID, "team-project-") {
			reply = opts.TeamRun(ctx, opts.Snapshot, user, brief, func(ev Event) {
				if ev.Type == "command_start" {
					r.Steps++
				}
				emit(ev)
			})
			if reply.Error != "" {
				return r, errors.New(reply.Error)
			}
			if reply.Final == "" || reply.Call != nil {
				return r, errors.New("нет ответа агента")
			}
		} else {
			reply, e = nativeExchange(ctx, ep, exchange)
		}
		if e != nil {
			return r, e
		}
		exchange = NativeExchange{Session: id}
		if reply.Final != "" {
			if err = j.AppendMessage(Message{Role: "assistant", Content: reply.Final}); err != nil {
				return r, err
			}
			if opts.Sink != nil && !opts.OwnerChat {
				if err = opts.Sink.Report(reply.Final, "", "", nil, nil); err != nil {
					return r, err
				}
			}
			r.FinalText, r.Usage, r.Completed = reply.Final, reply.Usage, true
			emit(Event{Type: "completed", Model: model, Text: r.FinalText, Usage: &r.Usage})
			return r, nil
		}
		if reply.Call == nil {
			continue
		}
		call := *reply.Call
		name, args := call.Function.Name, call.Function.Arguments
		if call.ID == "" || seen[call.ID] || !allowed[name] || !json.Valid([]byte(args)) {
			return r, errors.New("недопустимый или повторный вызов инструмента")
		}
		seen[call.ID] = true
		if err = ctx.Err(); err != nil {
			return r, err
		}
		if IsMutating(name) {
			if err = j.RecordIntent(call.ID, name, args); err != nil {
				return r, err
			}
		}
		r.Steps++
		command := adapters.LocalCommandText(name, args)
		box.onProgress = func(detail string) {
			emit(Event{Type: "command_progress", Title: call.ID, Text: command, Description: detail})
		}
		emit(Event{Type: "command_start", Title: call.ID, Text: command})
		result := box.Execute(ctx, call)
		failure := ""
		if result.IsError {
			failure = "tool_error"
		}
		if IsMutating(name) {
			if err = j.RecordResult(call.ID, name, result.Output, failure); err != nil {
				return r, err
			}
		}
		emit(Event{Type: "command_end", Title: call.ID, Text: command, Description: result.Detail, Failure: failure})
		exchange.ResultID, exchange.Output, exchange.Failed = call.ID, result.Output, result.IsError
	}
}
