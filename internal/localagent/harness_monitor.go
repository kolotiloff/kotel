package localagent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// A CLI adapter can check the framing of streamed public text without
// changing the bytes delivered to the CLI. One observer per HTTP request.
type harnessReplyObserver interface {
	delta(string)
	correction(modelText string) func(cliText string) string
}

// The CLI may buffer its first event until inference is over and report only
// whole-session usage. Observe each chat request at the worker boundary.
// Only the per-run credential is passed to the CLI. Neither the request nor
// the model's private output is logged or added to the task transcript.
type harnessMonitor struct {
	mu                  sync.Mutex
	calls               int
	adapter             harnessPackage
	ownerCommands       bool
	newReplyObserver    func() harnessReplyObserver
	correctReply        func(string) string
	pendingTools        []harnessTool
	earlyTools          []harnessTool
	scriptStep          int
	modelReady          chan struct{}
	lastTool, lastReply bool
	interruptedStream   bool
	failedShellStep     int
	shellSucceeded      bool

	abort                         context.CancelCauseFunc
	problem                       harnessProblem
	usage                         UsageMetrics
	metrics                       *sessionMetrics
	emit                          func(Event)
	journal                       *SessionJournal
	journalErr                    error
	call, title, model, workspace string
	window                        int
}

// Bound unsettled calls, not the lifetime of a task. Persisted progress
// is bounded independently in the local and paired task feeds.
const maxPendingHarnessTools = 128

type harnessTool struct {
	id, kind   string
	step, slot int
	action     string
	elapsed    time.Duration
	exitCode   *int
}

// Prefer the tool ID when provided. Some CLIs do not return it or
// assign a new one, and their turn counters can span several requests.
func takeHarnessTool(queue *[]harnessTool, id, kind string, step int) (harnessTool, bool) {
	match := -1
	for i, tool := range *queue {
		if tool.kind != kind {
			continue
		}
		if id != "" && tool.id == id {
			match = i
			break
		}
		if (id == "" || tool.id == "") && (match < 0 || tool.step == step && (*queue)[match].step != step) {
			match = i
		}
	}
	if match < 0 {
		return harnessTool{}, false
	}
	tool := (*queue)[match]
	*queue = append((*queue)[:match], (*queue)[match+1:]...)
	return tool, true
}

func (m *harnessMonitor) progress(step int, action string, elapsed time.Duration, id string, exitCode *int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if action == "start" {
		return
	}
	kind := strings.TrimSuffix(strings.TrimSuffix(action, "_error"), "_declined")
	if tool, ok := takeHarnessTool(&m.pendingTools, id, kind, step); ok {
		m.complete(tool.step, tool.slot, action, elapsed, exitCode)
		return
	}
	if step == 0 {
		step = m.calls
	}
	if step > 0 && step == m.scriptStep {
		// Code mode can run several commands per call. Each CLI result
		// is independent, not a confirmation of the wrapping script.
		m.complete(step, 0, action, elapsed, exitCode)
		return
	}
	// The CLI may receive the final frame before the proxy processes it.
	// Wait for that frame before assigning a request number and tool slot.
	if len(m.earlyTools) < maxPendingHarnessTools {
		m.earlyTools = append(m.earlyTools, harnessTool{id: id, kind: kind, step: step, action: action, elapsed: elapsed, exitCode: exitCode})
	}
}

func (m *harnessMonitor) complete(step, slot int, action string, elapsed time.Duration, exitCode *int) {
	switch action {
	case "bash_error":
		m.failedShellStep = step
	case "bash":
		m.shellSucceeded = true
	}
	// Completion text carries the optional code. Older windows only read
	// text on pending rows, so tool pairing keeps the same description.
	text := m.title
	if (action == "bash" || action == "bash_error") && exitCode != nil && *exitCode >= 0 && uint64(*exitCode) <= math.MaxUint32 {
		text = fmt.Sprintf("command_exit:%d", *exitCode)
	}
	// Preserve the old error frame for readers without a decline label.
	declined := action == "bash_declined"
	if declined {
		action = "bash_error"
	}
	if elapsed > 0 {
		action += fmt.Sprintf(":%d", elapsed.Milliseconds())
	}
	if slot > 0 || declined {
		if elapsed <= 0 {
			action += ":"
		}
		action += fmt.Sprintf(":slot=%d", slot)
	}
	if declined {
		action += ":declined"
	}
	m.sendDetail(step, action, text)
}

// Attach the diagnosis to an existing failed command. Declines, successful
// commands and a healthy or unknown sandbox need no extra progress row.
func (m *harnessMonitor) diagnoseShell(check func() string) {
	if m.failedShellStep <= 0 || m.shellSucceeded {
		return
	}
	if state := check(); state == "notConfigured" || state == "updateRequired" {
		m.send(m.failedShellStep, "workspace::"+state)
	}
}

func (m *harnessMonitor) send(step int, action string) {
	m.sendDetail(step, action, m.title)
}

func (m *harnessMonitor) sendDetail(step int, action, text string) {
	m.emit(Event{Type: "command_progress", Title: m.call, Text: text, Description: fmt.Sprintf("local:harness:%d:%s", step, action)})
}

func (m *harnessMonitor) observe(step int, result ChatResult, elapsed time.Duration, problem harnessProblem) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// The client can consume [DONE] before this handler finishes parsing.
	// Count every response, but only the newest request owns final status.
	tool := len(result.ToolCalls) > 0
	if step == m.calls {
		m.problem = problem
		m.interruptedStream = result.interruptedStream
		m.lastTool = problem == "" && tool
		m.lastReply = problem == "" && !tool
	}
	u := result.Usage
	u.RequestMs = elapsed.Milliseconds()
	action := "Ответ модели"
	if problem != "" {
		action = interruptedRequest
	} else if tool {
		slots := map[string]int{}
		for i, tc := range result.ToolCalls {
			kind, args := m.adapter.toolDetails(tc.Function)
			// A poll belongs to the original command. Never expose its input or
			// let it take a confirmation slot from the next command.
			if kind == "stdin" {
				if i == 0 {
					action = "stdin"
				}
				m.send(step, fmt.Sprintf("stdin:%d", elapsed.Milliseconds()))
				continue
			}
			if i == 0 {
				action = kind
			}
			if kind == "script" {
				m.send(step, fmt.Sprintf("script:%d", elapsed.Milliseconds()))
				if step > m.scriptStep {
					m.scriptStep = step
				}
				// stdout can beat the proxy's final frame. Drain only this
				// step, leaving ordinary tool matching intact.
				keep := m.earlyTools[:0]
				for _, early := range m.earlyTools {
					if early.step == step {
						m.complete(step, 0, early.action, early.elapsed, early.exitCode)
					} else {
						keep = append(keep, early)
					}
				}
				m.earlyTools = keep
				continue
			}
			slot := slots[kind]
			slots[kind]++
			text := m.title
			if m.ownerCommands && kind == "bash" {
				if command, hidden := ownerShellCommand(args); hidden {
					text = "command_hidden"
				} else if command != "" {
					text = "run_command " + command
				}
			}
			m.sendDetail(step, fmt.Sprintf("%s_pending:%d:%s", kind, elapsed.Milliseconds(), harnessTarget(m.workspace, kind, args)), text)
			if early, ok := takeHarnessTool(&m.earlyTools, tc.ID, kind, step); ok {
				m.complete(step, slot, early.action, early.elapsed, early.exitCode)
			} else if len(m.pendingTools) < maxPendingHarnessTools {
				m.pendingTools = append(m.pendingTools, harnessTool{id: tc.ID, kind: kind, step: step, slot: slot})
			}
		}
	} else {
		m.send(step, fmt.Sprintf("reply:%d", elapsed.Milliseconds()))
	}
	if u.PromptTokens <= 0 && u.CompletionTokens <= 0 {
		return
	}
	m.usage.Add(u)
	st, snapshot := m.metrics.observe(u, action, nil, 0, m.window)
	// No default or aggregate count is evidence of a context window.
	if problem != "" || m.window <= 0 || u.PromptTokens <= 0 {
		snapshot.Breakdown = nil
		snapshot.ContextCapacity = 0
		snapshot.ContextUsed = 0
	}
	if m.journalErr == nil {
		m.journalErr = m.journal.append(JournalEntry{Kind: "step_telemetry", StepTelemetry: &st})
	}
	m.emit(Event{Type: "usage", Model: m.model, Usage: &u, Telemetry: snapshot})
}

// Keep the compact description usable by older clients and non-owner feeds.
// Only a direct owner's progress item can carry the command in its text,
// like the built-in runner. Never include stdin, tool JSON or command output.
// Suppress the whole preview for credential-bearing or opaque invocations.
var sensitiveInvocation = regexp.MustCompile(`(?i)(?:` +
	`token|secret|password|passwd|api[_-]?key|access[_-]?key|private[_-]?key|authorization|bearer|cookie|credential|` +
	`://|sk-|gh[pousr]_|[.$]env\b|os\.environ|\bgetenv\b|\bbase64\b|-(?:encodedcommand|enc)\b|` +
	`(?:^|\s)(?:--(?:proxy-)?user(?:=|\s)|-u\s*(?:["']|[^\s:]*:))|` +
	`(?:^|[;&|\r\n]|(?:^|\s|[;&|])(?:export|env)\s)\s*[A-Z_][A-Z_0-9]*=)`)

func ownerShellCommand(raw string) (preview string, hidden bool) {
	var args struct{ Command, Cmd string }
	if json.Unmarshal([]byte(raw), &args) != nil {
		return "", false
	}
	command := args.Command
	if command == "" {
		command = args.Cmd
	}
	command = strings.TrimSpace(command)
	if len(command) > 64*1024 || sensitiveInvocation.MatchString(command) || strings.ContainsAny(command, "\x00\x1b") {
		return "", true
	}
	return command, false
}

// The summary contains only normalized workspace targets and known verbs.
func harnessTarget(workspace, action, raw string) string {
	var args struct {
		Path, FilePath, Command, Cmd, DirPath string
		File                                  string `json:"file_path"`
		Dir                                   string `json:"dir_path"`
	}
	if json.Unmarshal([]byte(raw), &args) != nil {
		return ""
	}
	if action == "bash" {
		if args.Command == "" {
			args.Command = args.Cmd
		}
		parts := strings.Fields(args.Command)
		if len(parts) == 0 {
			return ""
		}
		name := filepath.Base(strings.TrimLeft(parts[0], "("))
		// Check before stripping directories. A URL or assignment can end in a secret.
		if strings.Contains(parts[0], "=") || sensitiveInvocation.MatchString(parts[0]) {
			return ""
		}
		if name == "." || strings.ContainsAny(name, "=;&|$<>\"'\x60\\:") || len(name) > 50 {
			return ""
		}
		if name == "python" || name == "python3" || name == "python.exe" {
			for _, flag := range parts[1:] {
				if flag == "-c" {
					return name + " -c"
				}
				if flag != "-I" && flag != "-B" && flag != "-S" && flag != "-u" {
					break
				}
			}
		}
		if len(parts) > 1 && (name == "git" || name == "cm" || name == "go" || name == "npm") {
			switch parts[1] {
			case "find", "log", "status", "diff", "show", "test", "run", "build", "rev-parse", "ls-files":
				name += " " + parts[1]
			}
		}
		return name
	}
	if action != "read" && action != "list" && action != "write" && action != "edit" && action != "grep" && action != "glob" {
		return ""
	}
	for _, path := range []string{args.FilePath, args.File, args.Path, args.DirPath, args.Dir} {
		if path == "" {
			continue
		}
		if filepath.IsAbs(path) {
			var err error
			path, err = filepath.Rel(workspace, path)
			if err != nil {
				return ""
			}
		}
		if !filepath.IsLocal(path) || strings.ContainsAny(path, "\r\n\t?=:") {
			return ""
		}
		path = filepath.ToSlash(filepath.Clean(path))
		if len([]rune(path)) > 120 {
			path = filepath.Base(path)
			if len([]rune(path)) > 120 {
				return ""
			}
		}
		return path
	}
	return ""
}

type harnessStream struct{ http.ResponseWriter }

func (s harnessStream) Write(b []byte) (int, error) {
	n, err := s.ResponseWriter.Write(b)
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

func (m *harnessMonitor) decodeStream(source io.Reader, started time.Time, step int) (ChatResult, error) {
	if m.newReplyObserver == nil {
		return decodeSSEStream(source, started, StreamCallbacks{})
	}
	observer := m.newReplyObserver()
	result, err := decodeSSEStream(source, started, StreamCallbacks{OnTextDelta: observer.delta})
	if err == nil && len(result.ToolCalls) == 0 {
		correct := observer.correction(result.Text)
		m.mu.Lock()
		if step == m.calls {
			m.correctReply = correct
		}
		m.mu.Unlock()
	}
	return result, err
}

func (m *harnessMonitor) start(ctx context.Context, ep *EndpointConfig) (func(), error) {
	paired := ep.Mode == EndpointModeNetworkProxy
	openAI := ep.isOpenAIRoute()
	model, effort := ep.Model, ep.ReasoningLevels
	ready := time.Now()
	upstream := NewOpenAIClient(*ep)
	var key [24]byte
	if _, err := rand.Read(key[:]); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(key[:])
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	route := "/chat/completions"
	if m.adapter.responses {
		route = "/responses"
	}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1"+route || r.Header.Get("Authorization") != "Bearer "+token {
			http.NotFound(w, r)
			return
		}
		if ctx.Err() != nil {
			http.Error(w, "request cancelled", http.StatusServiceUnavailable)
			return
		}
		var body io.Reader = r.Body
		length := r.ContentLength
		if m.modelReady != nil {
			select {
			case <-m.modelReady:
			case <-r.Context().Done():
				return
			}
			id := m.model
			if id == "" || ctx.Err() != nil {
				http.Error(w, "model not ready", http.StatusServiceUnavailable)
				return
			}
			raw, err := pairedHarnessBody(r.Body, id)
			if err != nil {
				http.Error(w, "invalid model request", http.StatusBadRequest)
				return
			}
			body, length = bytes.NewReader(raw), int64(len(raw))
		} else if openAI {
			raw, err := openAIHarnessBody(body, model, effort, m.adapter.responses)
			if err != nil {
				http.Error(w, "invalid OpenAI request", 400)
				return
			}
			body, length = bytes.NewReader(raw), int64(len(raw))
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstream.BaseURL+route, body)
		if err != nil {
			http.Error(w, "invalid model endpoint", 400)
			return
		}
		// Keep CLI inference single-use even when the body is buffered.
		req.GetBody = nil
		req.ContentLength = length
		upstream.applyHeaders(req)
		m.mu.Lock()
		m.calls++
		m.correctReply = nil
		m.interruptedStream = false
		step := m.calls
		action := "start"
		if step == 1 {
			// The worker clock is shared by the launcher and its loopback
			// listener. Paired clients may receive the two events together.
			action += fmt.Sprintf(":%d", time.Since(ready).Milliseconds())
		}
		m.send(step, action)
		m.mu.Unlock()
		started := time.Now()
		resp, err := upstream.httpClient().Do(req)
		if err != nil {
			const problem harnessProblem = "Не удалось подключиться к модели. Проверьте доступность сервера"
			m.observe(step, ChatResult{}, 0, problem)
			if m.abort != nil {
				m.abort(problem)
			}
			http.Error(w, "model unavailable", 502)
			return
		}
		defer resp.Body.Close()
		ct := resp.Header.Get("Content-Type")
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(resp.StatusCode)
		dest := harnessStream{w}
		if resp.StatusCode/100 != 2 {
			problem := harnessProblem(modelHTTPProblem(resp, paired))
			m.observe(step, ChatResult{}, 0, problem)
			if m.abort != nil && resp.StatusCode >= 500 {
				m.abort(problem)
				return
			}
			_, _ = io.Copy(dest, resp.Body)
			return
		}
		// Tee, without replaying or re-encoding bytes, including tool arguments.
		source := io.TeeReader(resp.Body, dest)
		var result ChatResult
		if m.adapter.responses {
			result, err = decodeHarnessResponses(source, started)
		} else if strings.Contains(strings.ToLower(ct), "application/json") {
			result, err = decodeNonStreamingResponse(source, started, StreamCallbacks{})
		} else {
			result, err = m.decodeStream(source, started, step)
		}
		var problem harnessProblem
		if err != nil {
			problem = "Сервер модели не подтвердил конец ответа. Проверьте соединение и лимит контекста"
		}
		// A disconnected request followed by an unrelated CLI timeout
		// is not evidence that the deadline interrupted model output.
		result.interruptedStream = result.interruptedStream && ctx.Err() == context.DeadlineExceeded
		elapsed := time.Since(started)
		if openAI {
			result.Usage.TokensPerSec = apiRequestSpeed(result.Usage.CompletionTokens, elapsed.Milliseconds())
		}
		m.observe(step, result, elapsed, problem)
		// A valid SSE response ends at [DONE]. Waiting for upstream EOF
		// here can stall a CLI that reads the response body to completion.
		// If our observer could not parse the stream, keep passing it through.
		if err != nil {
			_, _ = io.Copy(dest, resp.Body)
		}
	})
	ep.BaseURL = "http://" + listener.Addr().String() + "/v1"
	ep.APIKey = token

	go srv.Serve(listener)
	return sync.OnceFunc(func() {
		end, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if srv.Shutdown(end) != nil {
			_ = srv.Close()
		}
	}), nil
}
