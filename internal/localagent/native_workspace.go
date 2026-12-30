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
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

// One official CLI invocation owns the turn. The project worker only responds
// to MCP calls. It never samples the model or asks the CLI for a decision.
const NativeTurnPath = "/agent/turn"

// The host must outlive a worker timeout and its result upload.
const NativeExchangeTimeout = 90 * time.Second
const NativeCommandLimit = time.Hour
const NativeToolWait = NativeCommandLimit + 2*NativeExchangeTimeout
const nativeRecoveryTimeout = time.Minute

type NativeExchange struct {
	Images       bool         `json:"images,omitempty"`
	Image        *NativeImage `json:"image,omitempty"`
	Sequence     uint64       `json:"sequence,omitempty"`
	Recover      bool         `json:"recover,omitempty"`
	Session      string       `json:"session"`
	Model        string       `json:"model,omitempty"`
	Brief        string       `json:"brief,omitempty"`
	Tools        []ToolDef    `json:"tools,omitempty"`
	ResultID     string       `json:"result_id,omitempty"`
	Output       string       `json:"output,omitempty"`
	NotesPending bool         `json:"notes_pending,omitempty"`
	ChatPending  bool         `json:"chat_pending,omitempty"`
	Failed       bool         `json:"failed,omitempty"`
	Stop         bool         `json:"stop,omitempty"`

	// A recovery query can also ask whether the host is still waiting for this
	// result. An empty ID checks an outstanding poll that carries no tool output.
	ExpectedResultID *string `json:"expected_result_id,omitempty"`
}
type NativeReply struct {
	Images      bool         `json:"images,omitempty"`
	Sequence    uint64       `json:"sequence,omitempty"`
	TurnPending bool         `json:"turn_pending,omitempty"`
	Call        *ToolCall    `json:"call,omitempty"`
	Final       string       `json:"final,omitempty"`
	Error       string       `json:"error,omitempty"`
	Usage       UsageMetrics `json:"usage,omitempty"`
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
	ctx, cancel := context.WithTimeout(ctx, NativeExchangeTimeout)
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
		return reply, nativeTransportError{errors.New("Соединение с компьютером агента прервано")}
	}
	defer resp.Body.Close()
	// Only translate known refusal categories into fixed local text.
	// Never surface a remote body, URL or session ID in task history.
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusConflict {
		var problem struct{ Error struct{ Message string } }
		if json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&problem) == nil {
			switch resp.StatusCode {
			case http.StatusForbidden:
				switch problem.Error.Message {
				case "Доступ к агенту закрыт":
					return reply, errors.New("Доступ к агенту закрыт (HTTP 403). Проверьте разрешение на использование агента и состояние его учётной записи.")
				case "Сессия агента недоступна":
					return reply, errors.New("Компьютер агента не нашёл сессию (HTTP 403). Проверьте историю задачи и состояние компьютера перед продолжением.")
				}
			case http.StatusConflict:
				switch problem.Error.Message {
				case "Сессия завершена":
					return reply, errors.New("Сессия агента уже завершена (HTTP 409). Проверьте последний отчёт.")
				case "Неверный номер запроса":
					return reply, errNativeSequence
				case "Неожиданный ответ инструмента", "Ответ агента недоступен":
					if exchange.Recover && problem.Error.Message == "Ответ агента недоступен" {
						return reply, errNativeCacheMiss
					}
					return reply, errNativeOrder
				}
			}
		}
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden:
		return reply, errors.New("Компьютер агента отклонил запрос (HTTP 403). Проверьте доступ к агенту, вход в аккаунт и совместимость CLI.")
	case http.StatusConflict:
		return reply, errors.New("Сессия удалённого агента недоступна или занята (HTTP 409).")
	case http.StatusBadGateway:
		problem := modelHTTPProblem(resp, true)
		if resp.Header.Get(ModelGatewayHeader) == "transport" {
			switch resp.Header.Get(ModelGatewayReasonHeader) {
			case "", "interrupted", "timeout":
				return reply, nativeTransportError{problem}
			}
		}
		return reply, problem
	default:
		return reply, fmt.Errorf("Не удалось связаться с компьютером агента (HTTP %d).", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&reply); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return NativeReply{}, nativeTransportError{errors.New("Ответ агента оборвался")}
		}
		return reply, errors.New("не удалось прочитать ответ агента")
	}
	if reply.Error != "" {
		return reply, errors.New(reply.Error)
	}
	return reply, nil
}

type nativeTransportError struct{ error }

const nativeOrderMessage = "Компьютер агента не подтвердил порядок сообщений (HTTP 409). Проверьте состояние задачи перед продолжением."

var (
	errNativeCacheMiss = errors.New("ответ агента пока недоступен")
	errNativeOrder     = errors.New(nativeOrderMessage)
	errNativeSequence  = errors.New(nativeOrderMessage)
)

func nativeTurn(ctx context.Context, ep EndpointConfig, req NativeExchange) (NativeReply, error) {
	reply, err := nativeExchange(ctx, ep, req)
	// An initial launch carries a brief. A read-only recovery query cannot
	// start work, including on an older host. Legacy replies omit the sequence.
	if req.Sequence == 0 || (req.Sequence == 1 && (req.Brief == "" || err == nil && reply.Sequence == 0)) {
		return reply, err
	}
	if err != nil {
		if !nativeRecoveryError(err) {
			return reply, err
		}
		reply, err = recoverNativeTurn(ctx, ep, req, err)
	}
	if err != nil {
		return reply, err
	}
	if reply.Sequence != req.Sequence || reply.TurnPending {
		return NativeReply{}, errors.New("Компьютер агента не подтвердил номер ответа")
	}
	return reply, nil
}

func nativeRecoveryError(err error) bool {
	var transport nativeTransportError
	return errors.As(err, &transport) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errNativeCacheMiss)
}

// Keep the current turn while the gateway reconnects. A lookup can recover a
// cached reply or confirm the host still expects the original tool result.
func recoverNativeTurn(ctx context.Context, ep EndpointConfig, req NativeExchange, original error) (NativeReply, error) {
	recovery, cancel := context.WithTimeout(ctx, nativeRecoveryTimeout)
	defer cancel()
	lookup := NativeExchange{Session: req.Session, Sequence: req.Sequence, Recover: true}
	if req.Sequence > 1 {
		lookup.ExpectedResultID = &req.ResultID
	}
	for delay := 250 * time.Millisecond; ; delay = min(4*delay, 4*time.Second) {
		select {
		case <-recovery.Done():
			return NativeReply{}, original
		case <-time.After(delay):
		}
		reply, err := nativeExchange(recovery, ep, lookup)
		if err != nil {
			if nativeRecoveryError(err) {
				continue
			}
			return NativeReply{}, original
		}
		if !reply.TurnPending || reply.Sequence != req.Sequence || lookup.ExpectedResultID == nil {
			return reply, nil
		}
		reply, err = nativeExchange(recovery, ep, req)
		// If the original arrived after our lookup, the host's sequence check
		// rejects this delivery. Look up the accepted response without executing
		// the command again.
		if !nativeRecoveryError(err) && !errors.Is(err, errNativeSequence) {
			return reply, err
		}
	}
}

// PrioritizeTaskBrief puts the latest instruction before a long original task
// or held report without dropping any fields.
func PrioritizeTaskBrief(user string) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(user), &fields) != nil {
		return user
	}
	var parts []string
	for _, key := range []string{"run", "owner_notes", "follow_up", "answer", "rules"} {
		if v, ok := fields[key]; ok {
			parts = append(parts, fmt.Sprintf("%q:%s", key, v))
			delete(fields, key)
		}
	}
	if len(parts) == 0 {
		return user
	}
	if len(fields) > 0 {
		rest, _ := json.Marshal(fields)
		parts = append(parts, string(rest[1:len(rest)-1]))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

type nativeHistoryBrief struct {
	fields map[string]json.RawMessage
	taskID string
	run    int
}

func parseNativeHistoryBrief(text string) nativeHistoryBrief {
	var b nativeHistoryBrief
	if json.Unmarshal([]byte(text), &b.fields) != nil ||
		json.Unmarshal(b.fields["task_id"], &b.taskID) != nil || b.taskID == "" ||
		json.Unmarshal(b.fields["run"], &b.run) != nil || b.run < 1 {
		return nativeHistoryBrief{}
	}
	return b
}

// The current request is complete. Shorten only consecutive, completed turns
// of the same task. Stop at an incomplete turn or an older journal format.
func compactNativeHistory(history []Message, current string) []Message {
	if len(history) < 2 {
		return nil
	}
	next := parseNativeHistoryBrief(current)
	var view []Message
	for i := len(history) - 2; i >= 0 && next.run > 1; i -= 2 {
		request, reply := history[i], history[i+1]
		if request.Role != "user" || reply.Role != "assistant" || reply.Content == "" || len(reply.ToolCalls) != 0 {
			break
		}
		prior := parseNativeHistoryBrief(request.Content)
		if prior.taskID != next.taskID || prior.run != next.run-1 {
			break
		}
		fields := maps.Clone(prior.fields)
		for _, k := range []string{"task_id", "project", "folder", "title", "task", "rules"} {
			switch {
			case bytes.Equal(fields[k], next.fields[k]):
				delete(fields, k)
			case fields[k] == nil:
				// This field first appeared on the following run.
				fields[k] = json.RawMessage("null")
			}
		}
		var buf strings.Builder
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(fields); err != nil {
			break
		}
		if view == nil {
			view = slices.Clone(history)
		}
		view[i].Content = strings.TrimSuffix(buf.String(), "\n")
		var held string
		if json.Unmarshal(next.fields["held_report"], &held) == nil && held == reply.Content {
			view[i+1].Content = fmt.Sprintf("[See held_report in run %d.]", next.run)
		}
		next = prior
	}
	return view
}

// A blocking question occupies the entire successful final reply. An example in
// a report or a question mark in normal prose must remain ordinary report text.
func nativeFinalQuestion(text string) (string, error) {
	text = strings.TrimSpace(text)
	end := strings.IndexAny(text, " \t\n\r")
	if end < 0 {
		end = len(text)
	}
	if text[:end] != adapters.NativeQuestionMarker {
		return "", nil
	}
	var question string
	if json.Unmarshal([]byte(text[end:]), &question) != nil || strings.TrimSpace(question) == "" {
		return "", errors.New("некорректный вопрос Antigravity: после " + adapters.NativeQuestionMarker + " ожидается один непустой вопрос в формате JSON-строки")
	}
	return strings.TrimSpace(question), nil
}

func runNativeWorkspace(ctx context.Context, opts RunOptions, j *SessionJournal, history []Message, session, model string, emit func(Event)) (r RunResult, err error) {
	r.SessionID, r.Model = session, model
	defer func() {
		if err != nil {
			r.Failure = "agent_error"
			emit(Event{Type: "failed", Failure: r.Failure, Text: err.Error()})
		}
	}()
	ep := opts.Snapshot.Endpoint
	splitAntigravity := ep.Engine == "antigravity" && opts.nativeWorkspace() && !strings.HasPrefix(opts.Snapshot.Agent.ID, "team-project-")
	canAsk := splitAntigravity && opts.Sink != nil && !opts.OwnerChat
	box := NewToolbox(opts.Workspace, opts.Snapshot.Agent.ReadOnly, opts.FullAccess, false, opts.Sink, ResolveEffortProfile(opts.Snapshot).StepTimeout)
	box.outputs.spillDir = j.spillDirectory()
	defer box.outputs.close()
	user := opts.InitialUser
	var attachmentPaths []string
	if opts.Sink != nil {
		if sink, ok := opts.Sink.(nativeAttachmentSink); ok && splitAntigravity {
			user, attachmentPaths, err = sink.ReadNativeTask()
			box.attachments = sink
		} else {
			user, err = opts.Sink.ReadTask(true)
		}
		if err != nil {
			return r, err
		}
	}
	if strings.TrimSpace(user) == "" || opts.Messenger || opts.Benchmark {
		return r, errors.New("задание для сетевого агента недоступно")
	}
	box.splitWorkspace = true
	box.nativeFiles = true
	var tools []ToolDef
	allowed := map[string]bool{}
	for _, d := range box.Definitions() {
		switch d.Function.Name {
		case tasknotes.Tool, adapters.ProjectChatTool, "read_file", "edit_file", "write_file", "list_files", "grep", "run_command":
			tools = append(tools, d)
			allowed[d.Function.Name] = true
		}
	}
	// A follow-up starts a fresh official session. Only visible conversation
	// messages accompany the current receipt, never credentials or tool state.
	historyHeading := "Prior conversation (context only):"
	if opts.Sink != nil && splitAntigravity {
		if view := compactNativeHistory(history, user); view != nil {
			history = view
			historyHeading = "Prior conversation (context only; unchanged task fields match the following run):"
		}
	}
	var prior strings.Builder
	for _, m := range history {
		if m.Role == "assistant" || m.Role == "user" {
			prior.WriteString(m.Role + "\n" + m.Content + "\n")
		}
	}
	brief := user
	if opts.Sink != nil && len(user) >= 5000 {
		brief = PrioritizeTaskBrief(user)
	}
	if len(attachmentPaths) > 0 {
		// Owner inputs belong to the current run. Keep their references out of
		// the persistent journal and send file content only on an explicit read.
		paths, _ := json.Marshal(attachmentPaths)
		brief = "Owner attachments are listed under attachment_paths. Pass an exact file reference to read_file when needed.\n" + brief +
			"\n{\"attachment_paths\":" + string(paths) + "}"
	}
	if allowed[adapters.ProjectChatTool] {
		chatInstructions := adapters.ProjectChatInstructions
		if canAsk {
			chatInstructions = adapters.NativeProjectChatInstructions
		}
		brief += "\n" + chatInstructions
	}
	if canAsk {
		brief = adapters.NativeQuestionInstruction + " " + reportImagePathsInstruction + "\n" + brief
	} else if reportAttachments(opts) {
		brief = reportImageInstruction + "\n" + brief
	}
	if prior.Len() > 0 {
		brief = "Current request:\n" + brief + "\n" + historyHeading + "\n" + prior.String()
	}
	if err = j.AppendMessage(Message{Role: "user", Content: user}); err != nil {
		return r, err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	id := hex.EncodeToString(nonce[:])
	exchange := NativeExchange{Session: id, Sequence: 1, Model: model, Brief: brief, Tools: tools, Images: true}
	defer func() {
		if (!r.Completed || exchange.Sequence > 1) && !strings.HasPrefix(opts.Snapshot.Agent.ID, "team-project-") {
			stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, _ = nativeExchange(stop, ep, NativeExchange{Session: id, Stop: true})
		}
	}()
	seen := map[string]bool{}
	var timedOutSeconds string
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
			reply, e = nativeTurn(ctx, ep, exchange)
		}
		if e != nil {
			if timedOutSeconds != "" && ctx.Err() == nil {
				return r, fmt.Errorf("Истекло время выполнения команды (%s с). Возможны частичные изменения. Перед повтором проверьте состояние проекта. Передача результата не подтверждена: %w", timedOutSeconds, e)
			}
			return r, e
		}
		timedOutSeconds = ""
		exchange = NativeExchange{Session: id}
		if reply.Sequence != 0 {
			exchange.Sequence = reply.Sequence + 1
			if opts.standardTimeouts() {
				box.commandLimit = NativeCommandLimit
			}
		}
		if reply.Final != "" {
			var question string
			if canAsk {
				question, err = nativeFinalQuestion(reply.Final)
				if err != nil {
					return r, err
				}
			}
			var images []string
			if question != "" {
				reply.Final = question
			} else if reportAttachments(opts) {
				reply.Final, images, err = splitHarnessImages(reply.Final)
				if err != nil {
					return r, err
				}
			}
			if err = j.AppendMessage(Message{Role: "assistant", Content: reply.Final}); err != nil {
				return r, err
			}
			if opts.Sink != nil && !opts.OwnerChat {
				if question != "" {
					err = opts.Sink.Ask(question)
				} else {
					err = opts.Sink.Report(reply.Final, "", "", nil, images)
				}
				if err != nil {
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
		if result.image != nil && !reply.Images {
			result = ToolOutcome{IsError: true, Output: "Update Kotel on the agent computer to read images."}
		}
		exchange.Image = result.image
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
		if seconds, ok := strings.CutPrefix(result.Detail, "local:command_timeout:"); ok {
			timedOutSeconds = seconds
		}
		exchange.ResultID, exchange.Output, exchange.Failed = call.ID, result.Output, result.IsError
		exchange.NotesPending = name != tasknotes.Tool && box.taskNotesPending()
		exchange.ChatPending = name != adapters.ProjectChatTool && box.projectChatPending(ctx)
	}
}
