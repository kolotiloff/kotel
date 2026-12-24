package localagent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// The launcher owns the isolated environment, cancellation, child group and
// pipe lifetime. An adapter only adds its own settings, flags and files.
type harnessAdapter interface {
	configure(*harnessLaunch) error
	exercise(user string) (tool, prompt string)
	newDecoder() harnessDecoder
}

type shellProbe interface {
	shellReadiness(context.Context, RunOptions, string, string) string
}

type harnessLaunch struct {
	opts              RunOptions
	home, base, model string
	args, env         []string
	outputWait        time.Duration
}

func externalCommand(opts RunOptions, model, bin, home string) (*exec.Cmd, error) {
	adapter, ok := HarnessPackages[opts.Snapshot.Agent.Harness]
	if !ok {
		return nil, unknownHarness
	}
	ep := opts.Snapshot.Endpoint
	base := NewOpenAIClient(ep).BaseURL
	if base == "" || model == "" || strings.ContainsAny(model, "\x00\r\n") {
		return nil, errors.New("не указан сервер или ID модели")
	}
	key := ep.APIKey
	if key == "" {
		key = "kotel-local"
	}
	// Do not inherit cloud credentials, MCP receipts or user CLI preferences.
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "XDG_CONFIG_HOME=" + home, "XDG_DATA_HOME=" + home, "XDG_CACHE_HOME=" + home, "APPDATA=" + home, "LOCALAPPDATA=" + home, "NO_COLOR=1", "CI=1", "OPENAI_API_KEY=" + key}
	for _, name := range []string{"SystemRoot", "WINDIR", "PATHEXT", "ComSpec", "TMP", "TEMP", "TMPDIR", "LANG", "LC_ALL"} {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	args := HarnessProgram(opts.HarnessRoot, opts.Snapshot.Agent.Harness, bin)
	if len(args) == 0 {
		return nil, errors.New("для запуска harness требуется Node.js")
	}
	launch := harnessLaunch{opts: opts, home: home, base: base, model: model, args: args, env: env}
	if err := adapter.configure(&launch); err != nil {
		return nil, err
	}
	args, env = launch.args, launch.env
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = opts.Workspace
	cmd.Env = append(env, "PATH="+filepath.Dir(args[0])+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.WaitDelay = launch.outputWait // zero uses the common child group limit
	return cmd, nil
}

// os/exec copies each output independently and joins both before Wait
// returns. A forced close during WaitDelay is different from clean EOF.
// Keep only the affected stream names, never a copy of the process output.
type harnessOutputPipe struct {
	io.Writer
	interrupted bool
	cancelCtx   context.Context
}

func (s *harnessOutputPipe) ReadFrom(src io.Reader) (int64, error) {
	// An exited parent may no longer be identifiable on cancellation.
	// Stop reading our own pipe without signalling an unverified child.
	if pipe, ok := src.(io.Closer); ok && s.cancelCtx != nil {
		stop := context.AfterFunc(s.cancelCtx, func() { _ = pipe.Close() })
		defer stop()
	}
	n, err := io.Copy(s.Writer, src)
	s.interrupted = errors.Is(err, os.ErrClosed)
	return n, err
}

const outputTimeout = "Программа завершилась, но потоки вывода не закрылись вовремя"

// Only expose fixed categories of known helpers. A job may also contain
// project-specific programs whose names must stay private.
func (h harnessPackage) childRoles(members []platform.Member) string {
	seen := make(map[string]bool)
	var roles []string
	for _, member := range members {
		role := h.childNames[strings.ToLower(member.Name)]
		if role != "" && !seen[role] {
			roles = append(roles, role)
			seen[role] = true
		}
	}
	return strings.Join(roles, ", ")
}

func (h harnessPackage) describeOutputTimeout(pid int, stdout, stderr bool) harnessProblem {
	var streams []string
	if stdout {
		streams = append(streams, "stdout")
	}
	if stderr {
		streams = append(streams, "stderr")
	}
	reason := outputTimeout
	if len(streams) > 0 {
		reason += " (" + strings.Join(streams, ", ") + ")"
	}
	// A live group is evidence of a remaining process, not ownership of
	// either handle. Do not signal it or infer that the answer is usable.
	if empty, err := platform.GroupEmpty(pid); err == nil && !empty {
		reason += ". Дочерний процесс ещё работает"
		if len(h.childNames) > 0 {
			members, _ := platform.GroupMembers(pid)
			if roles := h.childRoles(members); roles != "" {
				reason += " (" + roles + ")"
			}
		}
	}
	return harnessProblem(reason)
}

// Let os/exec own the pipe so WaitDelay also bounds inherited stdout.
// Parse the stream concurrently. Closing the reader on failure also unblocks
// the copier in os/exec. Always join the reader, including on a failed start.
func runHarnessProcess(parent context.Context, cmd *exec.Cmd, id string, progress harnessProgress) (answer harnessAnswer, readErr, waitErr error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	reader, writer := io.Pipe()
	stdout := harnessOutputPipe{Writer: writer}
	stderr := harnessOutputPipe{Writer: cmd.Stderr}
	if cmd.WaitDelay > 0 {
		stdout.cancelCtx, stderr.cancelCtx = ctx, ctx
	}
	cmd.Stdout = &stdout
	if _, file := cmd.Stderr.(*os.File); cmd.Stderr != nil && !file {
		cmd.Stderr = &stderr
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer reader.Close()
		answer, readErr = readHarnessOutput(reader, id, progress)
		if readErr != nil {
			cancel()
		}
	}()
	waitErr = platform.RunChildGroup(ctx, cmd)
	_ = writer.Close()
	<-done
	// Closing the pipes and receiving cancellation can race with Wait.
	if parent.Err() != nil {
		waitErr = parent.Err()
	} else if errors.Is(waitErr, exec.ErrWaitDelay) {
		waitErr = fmt.Errorf("%w: %w", waitErr, HarnessPackages[id].describeOutputTimeout(cmd.Process.Pid, stdout.interrupted, stderr.interrupted))
	}
	return
}

// Only locally assigned descriptions and numeric status codes may leave
// the parser. Provider messages, stderr and HTTP bodies can contain secrets.
type harnessProblem string

const incompleteAnswer harnessProblem = "Ответ прервался до завершения работы"

func (p harnessProblem) Error() string { return string(p) }

func harnessFailure(readErr, waitErr error) string {
	var problem harnessProblem
	if errors.As(readErr, &problem) && problem != incompleteAnswer {
		return problem.Error()
	}
	var exit *exec.ExitError
	if errors.As(waitErr, &exit) && exit.ExitCode() > 0 {
		return fmt.Sprintf("Программа завершилась с кодом %d без подтверждённого ответа", exit.ExitCode())
	}
	if problem == incompleteAnswer {
		return "Ответ прервался до завершения работы. Проверьте последний шаг и доступность модели"
	}
	if problem != "" {
		return problem.Error()
	}
	// A CLI can emit a complete turn and exit while a child still holds a
	// pipe. Never accept that answer or expose paths and raw process errors.
	switch {
	case errors.Is(waitErr, exec.ErrWaitDelay):
		if errors.As(waitErr, &problem) {
			return problem.Error()
		}
		return outputTimeout
	case readErr != nil:
		return "Не удалось прочитать поток событий агента"
	case waitErr != nil:
		return "Не удалось подтвердить завершение программы"
	}
	return "Не удалось подтвердить ответ"
}

// Only store a category or a prefix of a fixed marker. Child stderr can
// contain credentials, project contents and provider payloads.
type harnessDiagnostics struct {
	problem harnessProblem
	prefix  string
}

var harnessDiagnosticMarkers = []struct {
	marker  string
	problem harnessProblem
}{
	{"context_length_exceeded", "Запрос не поместился в контекст модели"},
	{"contextoverflowerror", "Запрос не поместился в контекст модели"},
	{"und_err_headers_timeout", "Истекло время ожидания заголовков ответа модели"},
	{"und_err_body_timeout", "Поток ответа модели прерван из-за долгой паузы"},
	{"request timed out", "Истекло время ожидания ответа модели"},
	{"econnrefused", "Не удалось подключиться к модели. Проверьте доступность сервера"},
	{"econnreset", "Не удалось подключиться к модели. Проверьте доступность сервера"},
	{"socket hang up", "Не удалось подключиться к модели. Проверьте доступность сервера"},
	{"heap out of memory", "Агенту не хватило памяти. Закройте лишние приложения и повторите запуск"},
}

func (d *harnessDiagnostics) Write(p []byte) (int, error) {
	if d.problem != "" || len(p) == 0 {
		return len(p), nil
	}
	line := d.prefix + strings.ToLower(string(p))
	d.prefix = ""
	for _, m := range harnessDiagnosticMarkers {
		if strings.Contains(line, m.marker) {
			d.problem = m.problem
			d.prefix = ""
			break
		}
		// A pipe can split a marker at any byte. Retain the longest
		// possible prefix from the constant table, never a slice of line.
		for n := min(len(m.marker)-1, len(line)); n > len(d.prefix); n-- {
			if strings.HasSuffix(line, m.marker[:n]) {
				d.prefix = m.marker[:n]
				break
			}
		}
	}
	return len(p), nil
}
