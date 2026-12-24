package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/cloudaccess"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

type nativeID struct {
	network                 broker.Network
	peer, provider, session string
}
type nativeSession struct {
	ctx              context.Context
	cancel           context.CancelFunc
	model, brief     string
	cli, environment string
	tools            []localagent.ToolDef
	read             atomic.Bool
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
	if id.provider == "" || json.Unmarshal(job.Body, &req) != nil || len(req.Session) != 32 {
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
				defs = append(defs, d)
			}
		}
		live, stop := context.WithCancel(s.ctx)
		session = &nativeSession{ctx: live, cancel: stop, model: req.Model, brief: req.Brief, cli: agent.CLI, environment: agent.Environment, tools: defs, replies: make(chan localagent.NativeReply), results: make(chan localagent.NativeExchange, 1)}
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
	if err := s.server.StreamModelProxyReply(send, n, job.RequestID, 200, "application/json", bytes.NewReader(raw)); err != nil && req.Sequence <= 1 {
		session.cancel()
	}
}

func (s *Supervisor) nativeSessionAllowed(id nativeID, session *nativeSession) bool {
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
	_, ok := s.workspaceAccess(a, "")
	return ok
}

// Serialize the state transition, including the expected tool result ID.
// Release the lock before sending. The project can receive the call and
// return its result while the broker is still acknowledging delivery.
func (s *Supervisor) nextNativeReply(ctx context.Context, id nativeID, session *nativeSession, req localagent.NativeExchange) (reply localagent.NativeReply, status int, message string) {
	if req.Recover {
		// A response lookup may race the original five-second poll.
		session.poll.Lock()
	} else if !session.poll.TryLock() {
		return reply, 409, "Сессия занята"
	}
	defer session.poll.Unlock()
	if !req.Stop {
		if session.ctx.Err() != nil || !s.nativeSessionAllowed(id, session) {
			session.cancel()
			return reply, 403, "Доступ к агенту закрыт"
		}
		if req.Recover {
			if req.Sequence == 0 || req.Sequence != session.last.Sequence || req.ResultID != "" || req.Output != "" || req.Failed {
				return reply, 409, "Ответ агента недоступен"
			}
			return session.last, http.StatusOK, ""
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
		defs := []map[string]any{{"name": "read_task", "description": "Read the current project task before using any project tool.", "inputSchema": map[string]string{"type": "object"}}}
		for _, d := range w.tools {
			fn := d.Function
			defs = append(defs, map[string]any{"name": fn.Name, "description": fn.Description, "inputSchema": fn.Parameters})
		}
		out["result"] = map[string]any{"tools": defs}
	case "tools/call":
		text, failed := w.call(r.Context(), msg.Params.Name, msg.Params.Arguments)
		out["result"] = map[string]any{"content": []map[string]string{{"type": "text", "text": text}}, "isError": failed}
	default:
		out["error"] = map[string]any{"code": -32601, "message": "unknown method"}
	}
	_ = json.NewEncoder(rw).Encode(out)
}

func (w *nativeSession) call(ctx context.Context, name string, args json.RawMessage) (string, bool) {
	if name == "read_task" {
		w.read.Store(true)
		return w.brief, false
	}
	if !w.read.Load() || !slices.ContainsFunc(w.tools, func(d localagent.ToolDef) bool { return d.Function.Name == name }) {
		return "Unavailable project tool", true
	}
	w.serial.Lock()
	defer w.serial.Unlock()
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	call := &localagent.ToolCall{ID: apiID(), Type: "function", Function: localagent.ToolFunction{Name: name, Arguments: string(args)}}
	select {
	case w.replies <- localagent.NativeReply{Call: call}:
	case <-ctx.Done():
		return "Cancelled", true
	case <-w.ctx.Done():
		return "Cancelled", true
	case <-time.After(2 * localagent.NativeExchangeTimeout):
		w.cancel()
		return "Disconnected", true
	}
	select {
	case result := <-w.results:
		return result.Output, result.Failed
	case <-ctx.Done():
		w.cancel()
	case <-w.ctx.Done():
	case <-time.After(localagent.NativeToolWait):
		w.cancel()
	}
	return "Unconfirmed result. Do not retry.", true
}

type nativeOutput struct{ buf bytes.Buffer }

func (b *nativeOutput) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 32<<20 {
		return 0, errors.New("agent output too large")
	}
	return b.buf.Write(p)
}

func runNativeAgent(w *nativeSession, a core.AgentPresence, program []string) localagent.NativeReply {
	failure := localagent.NativeReply{Error: "Агент не подтвердил выполнение задачи через инструменты проекта"}
	dir, err := os.MkdirTemp("", "kotel-native-")
	if err != nil {
		return failure
	}
	defer os.RemoveAll(dir)
	exe, err := workerProgram()
	if err != nil {
		return failure
	}
	args, err := adapters.NativeInvocation(a.Agent, w.model, dir, exe)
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
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return failure
	}
	path := "/" + apiID()
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { w.serve(path, rw, r) })}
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
	if platform.RunChildGroup(w.ctx, cmd) != nil {
		return failure
	}
	if !w.read.Load() {
		failure.Error = "Агент завершился без вызова kotel_task.read_task. Задание не получено. Проверьте подключение MCP и доступность модели на компьютере агента."
		return failure
	}
	var result adapters.TaskEventResult
	scan := bufio.NewScanner(bytes.NewReader(output.buf.Bytes()))
	scan.Buffer(nil, 4<<20)
	for scan.Scan() {
		adapters.ParseTaskEvent(a.Agent, scan.Bytes(), &result)
	}
	text := strings.TrimSpace(result.ReplyText)
	if scan.Err() != nil || result.Conflicting || !result.Completed || result.Failure != "" || text == "" {
		return failure
	}
	reply := localagent.NativeReply{Final: text}
	if u := result.Usage; u != nil {
		reply.Usage = localagent.UsageMetrics{PromptTokens: u.Input, CompletionTokens: u.Output, CachedTokens: u.Cached}
	}
	return reply
}
