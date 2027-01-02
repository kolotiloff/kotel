package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

type nativeID struct {
	network                 broker.Network
	peer, provider, session string
}
type nativeSession struct {
	codexWindow               int
	ctx                       context.Context
	cancel                    context.CancelFunc
	model, brief              string
	cli, environment          string
	tools                     []localagent.ToolDef
	images                    bool
	preview                   *nativeImagePreview
	initialized, listed, read atomic.Bool
	// MCP clients may submit parallel tool calls. Serialize delivery and require
	// exactly one matching result before issuing the next project action.
	lease    *time.Timer
	serial   sync.Mutex
	poll     sync.Mutex
	awaiting string
	last     localagent.NativeReply // Under poll, only the most recent response can be recovered.
	replies  chan localagent.NativeReply
	results  chan localagent.NativeExchange
}

func (s *Supervisor) nativeGrant(id nativeID, model string) (core.AgentPresence, []string) {
	if s.personalPeer(id.network, id.peer) && cloudaccess.Native(id.provider) {
		a, err := s.store.WorkspacePresence(id.provider)
		if err == nil && slices.Contains(a.Models, model) {
			if program, ok := s.workspaceLauncher(a); ok {
				return a, program
			}
		}
	}
	return core.AgentPresence{}, nil
}

func (s *Supervisor) nativeExchange(ctx context.Context, n broker.Network, job broker.ModelProxyJob, fail func(int, string)) {
	var req localagent.NativeExchange
	id := nativeID{network: n, peer: job.FromPeer}
	for _, p := range cloudaccess.NativeProviders {
		if job.EndpointID == localagent.NativeEndpoint(p, n.BrokerID) {
			id.provider = p
		}
	}
	if id.provider == "" || json.Unmarshal(job.Body, &req) != nil || len(req.Session) != 32 || ((req.Image != nil || req.NotesPending || req.ChatPending) && req.ResultID == "") {
		fail(400, "Некорректный запрос агента")
		return
	}
	if _, err := hex.DecodeString(req.Session); err != nil {
		fail(400, "Некорректная сессия")
		return
	}
	id.session = req.Session
	pool := &s.modelProxy
	pool.mu.Lock()
	session := pool.native[id]
	pool.mu.Unlock()
	if session == nil {
		if req.Recover || req.Sequence > 1 || req.Model == "" || req.Brief == "" || req.Stop || req.ResultID != "" || len(req.Tools) > 8 {
			fail(403, "Сессия агента недоступна")
			return
		}
		agent, program := s.nativeGrant(id, req.Model)
		if len(program) == 0 {
			fail(403, "Доступ к агенту закрыт")
			return
		}
		// Only expose the fixed project toolbox. No caller-chosen MCP server,
		// program, local paths, environment, shell flags or provider credentials.
		allowed := map[string]bool{}
		for _, d := range req.Tools {
			allowed[d.Function.Name] = true
		}
		var defs []localagent.ToolDef
		for _, d := range localagent.NewToolbox("", false, true, false, nil, time.Minute).Definitions() {
			if allowed[d.Function.Name] {
				if req.Images && d.Function.Name == "read_file" {
					d.Function.Description += " Open a PNG, JPEG or static WebP by project-relative path or exact attachment_paths reference. Omit line numbers. Inspect the returned preview before reporting what is visible."
				}
				defs = append(defs, d)
			}
		}
		if allowed[tasknotes.Tool] {
			defs = append(defs, localagent.TaskNotesTool())
		}
		if allowed[adapters.ProjectChatTool] {
			chat := localagent.ProjectChatToolDef()
			if id.provider == "antigravity" {
				chat.Function.Description = adapters.NativeProjectChatDescription
			}
			defs = append(defs, chat)
		}
		live, stop := context.WithCancel(s.ctx)
		session = &nativeSession{ctx: live, cancel: stop, model: req.Model, brief: req.Brief, cli: agent.CLI, environment: agent.Environment, tools: defs, images: req.Images, replies: make(chan localagent.NativeReply), results: make(chan localagent.NativeExchange, 1)}
		if id.provider == "antigravity" && req.Images && (allowed["read_file"] || allowed[adapters.ProjectChatTool]) {
			session.preview = &nativeImagePreview{}
		}
		if agent.Agent == "codex" {
			session.codexWindow = s.server.CodexWindow(ctx, session.model)
		}
		pool.mu.Lock()
		if pool.native == nil {
			pool.native = make(map[nativeID]*nativeSession)
		}
		if pool.native[id] != nil || len(pool.native) >= 8 {
			pool.mu.Unlock()
			stop()
			fail(409, "Сессия агента уже существует или агент занят")
			return
		}
		session.lease = time.AfterFunc(2*localagent.NativeExchangeTimeout, stop)
		pool.native[id] = session
		pool.mu.Unlock()
		s.bg.Add(1)
		go func() {
			defer s.bg.Done()
			defer session.lease.Stop()
			defer func() {
				stop()
				pool.mu.Lock()
				delete(pool.native, id)
				pool.mu.Unlock()
			}()
			reply := runNativeAgent(session, agent, program)
			select {
			case session.replies <- reply:
				// Keep the final reply until a negotiated worker confirms delivery.
				// No CLI is running here. A lost confirmation expires automatically.
				if req.Sequence != 0 {
					select {
					case <-live.Done():
					case <-time.After(2 * localagent.NativeExchangeTimeout):
					}
				}
			case <-live.Done():
			case <-time.After(2 * localagent.NativeExchangeTimeout):
			}
		}()
	} else if req.Model != "" || req.Brief != "" || len(req.Tools) != 0 {
		fail(409, "Повторный запуск запрещён")
		return
	}
	if req.Stop {
		session.cancel()
	}
	reply, status, message := s.nextNativeReply(ctx, id, session, req)
	if status != http.StatusOK {
		if status != 0 {
			fail(status, message)
		}
		return
	}
	raw, _ := json.Marshal(reply)
	send, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.server.StreamModelProxyReply(send, n, job.RequestID, 200, "application/json", bytes.NewReader(raw)); err != nil && req.Sequence == 0 {
		session.cancel()
	}
}

func (s *Supervisor) nativeSessionAllowed(ctx context.Context, id nativeID, session *nativeSession) bool {
	if id.provider != "antigravity" {
		_, program := s.nativeGrant(id, session.model)
		return len(program) > 0
	}
	if !s.personalPeer(id.network, id.peer) || !cloudaccess.Native(id.provider) {
		return false
	}
	a, err := s.store.WorkspacePresence(id.provider)
	if err != nil || !slices.Contains(a.Models, session.model) || session.cli != a.CLI || session.environment != a.Environment {
		return false
	}
	check, ok := s.workspaceAccess(a, "")
	if check.rechecking != nil {
		select {
		case <-ctx.Done():
			return false
		case <-session.ctx.Done():
			return false
		case <-check.rechecking:
			// Membership and grants may have changed while waiting.
			return s.nativeSessionAllowed(ctx, id, session)
		}
	}
	return ok
}

// Serialize the state transition, including the expected tool result ID.
// Release the lock before sending. The project can receive the call and
// return its result while the broker is still acknowledging delivery.
func (s *Supervisor) nextNativeReply(ctx context.Context, id nativeID, session *nativeSession, req localagent.NativeExchange) (reply localagent.NativeReply, status int, message string) {
	if req.Sequence != 0 {
		// Serialize negotiated polls. The sequence check below rejects duplicate
		// submissions even when a cached lookup overlaps the next exchange.
		session.poll.Lock()
		if ctx.Err() != nil {
			session.poll.Unlock()
			return reply, 0, ""
		}
	} else if !session.poll.TryLock() {
		return reply, 409, "Сессия занята"
	}
	defer session.poll.Unlock()
	if !req.Stop {
		if session.ctx.Err() != nil {
			return reply, 409, "Сессия завершена"
		}
		allowed := s.nativeSessionAllowed(ctx, id, session)
		// The exchange can end while the shared login check is pending.
		// An interrupted lookup gives no evidence that the grant changed.
		if ctx.Err() != nil {
			return reply, 0, ""
		}
		if !allowed {
			session.cancel()
			return reply, 403, "Доступ к агенту закрыт"
		}
		if req.Recover {
			if req.Sequence == 0 || req.ResultID != "" || req.Output != "" || req.Image != nil || req.Failed || req.NotesPending || req.ChatPending {
				return reply, 409, "Ответ агента недоступен"
			}
			if req.Sequence == session.last.Sequence {
				return session.last, http.StatusOK, ""
			}
			if req.ExpectedResultID != nil && req.Sequence > 1 && req.Sequence == session.last.Sequence+1 &&
				*req.ExpectedResultID == session.awaiting && session.last.Final == "" && session.last.Error == "" {
				return localagent.NativeReply{Sequence: req.Sequence, TurnPending: true}, http.StatusOK, ""
			}
			return reply, 409, "Ответ агента недоступен"
		}
		if (req.Sequence != 0 || session.last.Sequence != 0) && req.Sequence != session.last.Sequence+1 {
			return reply, 409, "Неверный номер запроса"
		}
		if session.last.Final != "" || session.last.Error != "" {
			return reply, 409, "Сессия завершена"
		}
		if req.ResultID != session.awaiting {
			return reply, 409, "Неожиданный ответ инструмента"
		}
		session.lease.Reset(2 * localagent.NativeExchangeTimeout)
		if req.ResultID != "" {
			session.awaiting = ""
			session.results <- req
		}
		select {
		case reply = <-session.replies:
			if reply.Call != nil {
				session.lease.Reset(localagent.NativeToolWait)
				session.awaiting = reply.Call.ID
			}
		case <-session.ctx.Done():
			return reply, 409, "Сессия завершена"
		case <-ctx.Done():
			session.cancel()
			return reply, 0, ""
		case <-time.After(5 * time.Second):
		}
		if req.Sequence != 0 {
			reply.Sequence = req.Sequence
			session.last = reply
		}
	}
	return reply, http.StatusOK, ""
}

func (w *nativeSession) serve(path string, rw http.ResponseWriter, r *http.Request) {
	var msg struct {
		ID     json.RawMessage
		Method string
		Params struct {
			ProtocolVersion, Name string
			Arguments             json.RawMessage
		}
	}
	if w.ctx.Err() != nil || r.Method != "POST" || r.URL.Path != path || r.Header.Get("Origin") != "" || json.NewDecoder(http.MaxBytesReader(rw, r.Body, 4<<20)).Decode(&msg) != nil {
		http.NotFound(rw, r)
		return
	}
	if len(msg.ID) == 0 {
		return
	}
	out := map[string]any{"jsonrpc": "2.0", "id": msg.ID}
	switch msg.Method {
	case "initialize":
		out["result"] = map[string]any{"protocolVersion": msg.Params.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "kotel_task", "version": "1.0.0"}}
	case "ping":
		out["result"] = map[string]any{}
	case "tools/list":
		defs := []map[string]any{{
			"name": "read_task", "description": "Read the current request first. If a next offset is shown, call read_task again with that offset for the remaining context.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"offset": map[string]any{"type": "integer", "minimum": 0}}},
		}}
		for _, d := range w.tools {
			fn := d.Function
			defs = append(defs, map[string]any{"name": fn.Name, "description": fn.Description, "inputSchema": fn.Parameters})
		}
		if w.preview != nil {
			defs = append(defs, previewTool())
		}
		out["result"] = map[string]any{"tools": defs}
	case "tools/call":
		if w.preview != nil && w.read.Load() && msg.Params.Name == "inspect_image" {
			out["result"] = w.preview.inspect(msg.Params.Arguments)
			break
		}
		text, im, pending, chatPending, failed := w.call(r.Context(), msg.Params.Name, msg.Params.Arguments)
		block := map[string]any{"type": "text", "text": text}
		if im != nil {
			block = map[string]any{"type": "image", "mimeType": im.MIME, "data": im.Data}
		}
		content := []map[string]any{block}
		if w.preview != nil && im != nil && len(im.Data) > inlinePictureBytes {
			content, failed = w.preview.open(im.Data)
		}
		if pending {
			content = append(content, map[string]any{"type": "text", "text": tasknotes.PendingHint})
		}
		if chatPending {
			content = append(content, map[string]any{"type": "text", "text": adapters.ProjectChatPendingHint})
		}
		out["result"] = map[string]any{"content": content, "isError": failed}
	default:
		out["error"] = map[string]any{"code": -32601, "message": "unknown method"}
	}
	if err := json.NewEncoder(rw).Encode(out); err == nil {
		switch msg.Method {
		case "initialize":
			w.initialized.Store(true)
		case "tools/list":
			w.listed.Store(true)
		}
	}
}

// Record only responses from this worker's own MCP endpoint. A model's
// description of the tools it saw is not evidence of discovery or delivery.
func (w *nativeSession) unreadReason() string {
	const base = "Задание не получено через kotel_task.read_task. "
	switch {
	case w.listed.Load():
		return "[mcp_tools_listed] " + base + "Котёл отправил список инструментов с read_task. Успешного чтения нет."
	case w.initialized.Load():
		return "[mcp_initialized] " + base + "Есть подключение MCP, но Котёл не зафиксировал отправку списка инструментов."
	default:
		return "[mcp_unconfirmed] " + base + "Котёл не зафиксировал подключение к MCP этой задачи."
	}
}

func (w *nativeSession) call(ctx context.Context, name string, args json.RawMessage) (string, *localagent.NativeImage, bool, bool, bool) {
	if name == "read_task" {
		var page struct{ Offset int }
		if len(args) > 0 && json.Unmarshal(args, &page) != nil || page.Offset < 0 || page.Offset > len(w.brief) || page.Offset < len(w.brief) && !utf8.RuneStart(w.brief[page.Offset]) {
			return "Invalid read_task offset", nil, false, false, true
		}
		if page.Offset == 0 {
			w.read.Store(true)
		} else if !w.read.Load() {
			return "Read the first page first", nil, false, false, true
		}
		return nativeBriefPage(w.brief, page.Offset), nil, false, false, false
	}
	if !w.read.Load() || !slices.ContainsFunc(w.tools, func(d localagent.ToolDef) bool { return d.Function.Name == name }) {
		return "Unavailable project tool", nil, false, false, true
	}
	if name == "read_file" && !w.images {
		var in struct{ Path string }
		if json.Unmarshal(args, &in) == nil && localagent.NativeImagePath(in.Path) {
			return "Image reading requires an updated paired project computer.", nil, false, false, true
		}
	}
	var chatAction struct{ Action string }
	chatImage := name == adapters.ProjectChatTool && json.Unmarshal(args, &chatAction) == nil && chatAction.Action == "images"
	mayReturnImage := name == "read_file" || chatImage
	w.serial.Lock()
	defer w.serial.Unlock()
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	call := &localagent.ToolCall{ID: apiID(), Type: "function", Function: localagent.ToolFunction{Name: name, Arguments: string(args)}}
	select {
	case w.replies <- localagent.NativeReply{Call: call, Images: w.images && mayReturnImage}:
	case <-ctx.Done():
		return "Cancelled", nil, false, false, true
	case <-w.ctx.Done():
		return "Cancelled", nil, false, false, true
	case <-time.After(2 * localagent.NativeExchangeTimeout):
		w.cancel()
		return "Disconnected", nil, false, false, true
	}
	select {
	case result := <-w.results:
		if result.Image != nil && (!w.images || !mayReturnImage || result.Failed || result.Output != "" || !result.Image.Valid()) {
			return "Invalid project image result.", nil, false, false, true
		}
		return result.Output, result.Image, result.NotesPending, result.ChatPending, result.Failed
	case <-ctx.Done():
		w.cancel()
	case <-w.ctx.Done():
	case <-time.After(localagent.NativeToolWait):
		w.cancel()
	}
	return "Unconfirmed result. Do not retry.", nil, false, false, true
}

// Budget the serialized text field, including the offset hint. The native MCP
// relay forwards the JSON-RPC response as encoded here. Reserve space for its
// envelope and request ID on top of the text field.
func nativeBriefPage(brief string, offset int) string {
	const wireBudget = 5000
	const textBudget = wireBudget - 128
	end := min(len(brief), offset+textBudget-2)
	if end < len(brief) {
		end -= 64 // Leave space for the offset hint before measuring the candidate.
	}
	for {
		for end < len(brief) && !utf8.RuneStart(brief[end]) {
			end--
		}
		text := brief[offset:end]
		if end < len(brief) {
			text += fmt.Sprintf("\n[Continue with read_task({\"offset\":%d})]", end)
		}
		encoded, _ := json.Marshal(text)
		if len(encoded) <= textBudget {
			return text
		}
		end = offset + (end-offset)*(textBudget-32)/len(encoded)
	}
}

type nativeOutput struct{ buf bytes.Buffer }

func (b *nativeOutput) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 32<<20 {
		return 0, errors.New("agent output too large")
	}
	return b.buf.Write(p)
}

const nativeFailure = "Агент не подтвердил выполнение задачи через инструменты проекта"

func runNativeAgent(w *nativeSession, a core.AgentPresence, program []string) localagent.NativeReply {
	failure := localagent.NativeReply{Error: nativeFailure}
	dir, err := os.MkdirTemp("", "kotel-native-")
	if err != nil {
		return failure
	}
	defer os.RemoveAll(dir)
	exe, err := workerProgram()
	if err != nil {
		return failure
	}
	args, err := adapters.NativeInvocation(a.Agent, w.model, dir, exe, w.codexWindow)
	if err != nil {
		return failure
	}
	if a.Agent == "antigravity" {
		profile, e := defaultProfileDir(a.Agent)
		if e != nil || adapters.EnsureAntigravityTaskServer(profile, exe) != nil {
			return failure
		}
	}
	if a.Agent == "cursor" && ensureCursorTaskServer(exe, a.Environment) != nil {
		return failure
	}
	for attempt := 0; ; attempt++ {
		reply, retry := runNativeAttempt(w, a, program, args, dir)
		if !retry || attempt != 0 || w.ctx.Err() != nil {
			return reply
		}
		// The first listener has drained and the whole CLI group exited.
		// A fresh capability keeps delayed clients out of the next attempt.
		w.initialized.Store(false)
		w.listed.Store(false)
	}
}

func runNativeAttempt(w *nativeSession, a core.AgentPresence, program, args []string, dir string) (reply localagent.NativeReply, retry bool) {
	failure := localagent.NativeReply{Error: nativeFailure}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return failure, false
	}
	path := "/" + apiID()
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.serve(path, rw, r)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	cmd := exec.Command(program[0], append(slices.Clone(program[1:]), args...)...)
	cmd.Dir = dir
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case teamRunEnv, "KOTEL_MODEL_PROXY_URL", "KOTEL_MODEL_PROXY_TOKEN", adapters.TaskEnvVariable, adapters.WorkerRunVariable:
			return true
		}
		return false
	})
	cmd.Env = ProfileEnvironment(env, a.Agent, a.Environment)
	if a.Agent == "cursor" {
		cmd.Env = append(cmd.Env, adapters.CursorProgramEnv(program[0])...)
	}
	cmd.Env = append(cmd.Env, adapters.WorkerRunVariable+"=native", adapters.TaskEnvVariable+"=native:http://"+ln.Addr().String()+path)
	var output nativeOutput
	cmd.Stdout = &output
	empty, runErr := platform.RunChildGroupChecked(w.ctx, cmd)
	if !w.read.Load() {
		var exitErr *exec.ExitError
		exited := runErr == nil || errors.As(runErr, &exitErr)
		if exited && w.ctx.Err() == nil {
			failure.Error = w.unreadReason()
		}
		if a.Agent == "antigravity" && w.listed.Load() && exited && empty && w.ctx.Err() == nil &&
			cmd.ProcessState != nil && cmd.ProcessState.Exited() && (cmd.ProcessState.ExitCode() == 0 || cmd.ProcessState.ExitCode() == 1) {
			// Only discovery was possible. Drain in-flight requests before
			// deciding that no read_task could have released this assignment.
			drain, cancel := context.WithTimeout(w.ctx, 2*time.Second)
			defer cancel()
			if srv.Shutdown(drain) == nil && !w.read.Load() {
				return failure, true
			}
		}
		return failure, false
	}
	if runErr != nil {
		return failure, false
	}
	var result adapters.TaskEventResult
	scan := bufio.NewScanner(bytes.NewReader(output.buf.Bytes()))
	scan.Buffer(nil, 4<<20)
	for scan.Scan() {
		adapters.ParseTaskEvent(a.Agent, scan.Bytes(), &result)
	}
	text := strings.TrimSpace(result.ReplyText)
	if scan.Err() != nil || result.Conflicting || !result.Completed || result.Failure != "" || text == "" {
		return failure, false
	}
	reply = localagent.NativeReply{Final: text}
	if u := result.Usage; u != nil {
		reply.Usage = localagent.UsageMetrics{PromptTokens: u.Input, CompletionTokens: u.Output, CachedTokens: u.Cached}
	}
	return reply, false
}
