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
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

// Let os/exec own the pipe so WaitDelay also bounds inherited stdout.
// Parse the stream concurrently. Closing the reader on failure also unblocks
// the copier in os/exec. Always join the reader, including on a failed start.
func runHarnessProcess(ctx context.Context, cmd *exec.Cmd, id string, progress harnessProgress) (answer harnessAnswer, readErr, waitErr error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	cmd.Stdout = writer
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
		return "Программа завершилась, но потоки вывода не закрылись вовремя"
	case readErr != nil:
		return "Не удалось прочитать поток событий агента"
	case waitErr != nil:
		return "Не удалось подтвердить завершение программы"
	}
	return "Не удалось подтвердить ответ"
}

// Keep fixed diagnostic categories only. Child stderr can contain credentials,
// project contents and provider payloads.
type harnessDiagnostics struct{ problem harnessProblem }

func (d *harnessDiagnostics) Write(p []byte) (int, error) {
	if d.problem == "" {
		line := strings.ToLower(string(p))
		switch {
		case strings.Contains(line, "context_length_exceeded"), strings.Contains(line, "contextoverflowerror"):
			d.problem = "Запрос не поместился в контекст модели"
		case strings.Contains(line, "econnrefused"), strings.Contains(line, "econnreset"), strings.Contains(line, "socket hang up"):
			d.problem = "Не удалось подключиться к модели. Проверьте доступность сервера"
		case strings.Contains(line, "heap out of memory"):
			d.problem = "Агенту не хватило памяти. Закройте лишние приложения и повторите запуск"
		}
	}
	return len(p), nil
}
