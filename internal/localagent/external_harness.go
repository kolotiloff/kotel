package localagent

import (
	"bufio"
	"context"
	"encoding/json"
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

// External tools are outside the built-in toolbox. Never silently weaken
// messenger-only, read-only or project-scoped permissions to run one.
func runExternalHarness(ctx context.Context, opts RunOptions, j *SessionJournal, history []Message, sessionID, model string, emit func(Event)) (RunResult, error) {
	r := RunResult{SessionID: sessionID, Model: model}
	fail := func(err error) (RunResult, error) {
		r.Failure = "harness_error"
		if ctx.Err() != nil {
			r.Failure = "cancelled"
		}
		emit(Event{Type: "failed", Failure: r.Failure, Text: err.Error()})
		return r, err
	}
	agent := opts.Snapshot.Agent
	if opts.Messenger || agent.ReadOnly || !opts.FullAccess {
		return fail(errors.New("внешний harness не поддерживает ограниченный доступ. Выберите Kotel Harness"))
	}
	version, bin := ResolveHarness(opts.HarnessRoot, agent.Harness, opts.HarnessVersion)
	if bin == "" {
		return fail(errors.New("выбранная версия harness не установлена на этом компьютере"))
	}
	user := opts.InitialUser
	if opts.Sink != nil {
		brief, err := opts.Sink.ReadTask(true)
		if err != nil {
			return fail(err)
		}
		user = brief
	}
	if strings.TrimSpace(user) == "" {
		return fail(errors.New("пустое задание для harness"))
	}
	history = append(history, Message{Role: "user", Content: user})
	prompt, err := json.Marshal(history)
	if err != nil {
		return fail(err)
	}
	home, err := os.MkdirTemp("", "kotel-harness-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(home)
	cmd, err := externalCommand(opts, model, bin, home)
	if err != nil {
		return fail(err)
	}
	cmd.Stdin = strings.NewReader(agent.Instructions + "\nRespond to the last user request in this conversation. Return your final answer as text.\n" + string(prompt))
	title := HarnessPackages[agent.Harness].Name + " " + version
	call := fmt.Sprintf("harness-%d", len(history))
	if err := j.AppendMessage(history[len(history)-1]); err != nil {
		return fail(err)
	}
	if err := j.RecordIntent(call, title, "{}"); err != nil {
		return fail(err)
	}
	emit(Event{Type: "command_start", Title: call, Text: title, Model: model})
	// External events are untrusted. Publish only a bounded number of
	// normalized steps, never tool arguments, results or model reasoning.
	count := 0
	answer, readErr, waitErr := runHarnessProcess(ctx, cmd, agent.Harness, func(step int, action string) {
		if count < 128 {
			emit(Event{Type: "command_progress", Title: call, Text: title, Description: fmt.Sprintf("local:harness:%d:%s", step, action)})
			count++
		}
	})
	if waitErr != nil && platform.NeverRan(cmd, waitErr) {
		_ = j.RecordResult(call, title, "", "not started")
		return fail(errors.New("не удалось запустить " + title))
	}
	end := Event{Type: "command_end", Title: call, Text: title, Model: model}
	if waitErr != nil || readErr != nil {
		end.Text, end.Description = "failed", title
		emit(end)
		return fail(fmt.Errorf("%s — %s", title, harnessFailure(readErr, waitErr)))
	}
	emit(end)
	text, usage := answer.Text, answer.Usage
	if err := j.AppendMessage(Message{Role: "assistant", Content: text}); err != nil {
		return fail(err)
	}
	if err := j.RecordResult(call, title, "completed", ""); err != nil {
		return fail(err)
	}
	if opts.Sink != nil && !opts.OwnerChat {
		if err := opts.Sink.Report(text, "", "", nil); err != nil {
			return fail(err)
		}
	}
	r.Completed = true
	r.Steps = answer.Steps
	r.Usage = usage
	r.FinalText = text
	emit(Event{Type: "completed", Model: model, Text: text, Usage: &usage})
	return r, nil
}

func externalCommand(opts RunOptions, model, bin, home string) (*exec.Cmd, error) {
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
	switch opts.Snapshot.Agent.Harness {
	case "opencode":
		cfg := map[string]any{"enabled_providers": []string{"kotel"}, "autoupdate": false, "share": "disabled", "provider": map[string]any{"kotel": map[string]any{
			"npm": "@ai-sdk/openai-compatible", "name": "Kotel", "options": map[string]string{"baseURL": base, "apiKey": "{env:OPENAI_API_KEY}"}, "models": map[string]any{model: map[string]string{"name": model}},
		}}}
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return nil, err
		}
		env = append(env, "OPENCODE_CONFIG_CONTENT="+string(encoded), "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_MODELS_FETCH=1")
		// The session is private and discarded. Without a title the runner
		// requests another inference just to name it.
		args = append(args, "run", "--format", "json", "--model", "kotel/"+model, "--title", "Kotel")
	case "qwen-code":
		env = append(env, "OPENAI_BASE_URL="+base, "OPENAI_MODEL="+model)
		args = append(args, "--safe-mode", "--auth-type", "openai", "--model", model, "--openai-base-url", base, "--output-format", "stream-json", "--prompt", "Use the request provided on stdin.")
	default:
		return nil, errors.New("неизвестный harness")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = opts.Workspace
	cmd.Env = append(env, "PATH="+filepath.Dir(args[0])+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

type harnessAnswer struct {
	Text  string
	Steps int
	Usage UsageMetrics
}

// Let os/exec own the pipe so WaitDelay also bounds inherited stdout.
// Parse the stream concurrently. Closing the reader on failure also unblocks
// the copier in os/exec. Always join the reader, including on a failed start.
func runHarnessProcess(ctx context.Context, cmd *exec.Cmd, id string, progress func(int, string)) (answer harnessAnswer, readErr, waitErr error) {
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
	if problem != "" {
		return problem.Error()
	}
	return "Не удалось подтвердить ответ"
}

func harnessAction(tool string) string {
	switch tool {
	case "read", "edit", "write", "grep", "glob", "bash", "list":
		return tool
	case "apply_patch":
		return "edit"
	}
	return "tool"
}

func harnessOutput(reader io.Reader, id string) (harnessAnswer, error) {
	return readHarnessOutput(reader, id, nil)
}

func readHarnessOutput(reader io.Reader, id string, progress func(int, string)) (harnessAnswer, error) {
	var text strings.Builder
	complete := false
	var result harnessAnswer
	usage := &result.Usage
	limited := &io.LimitedReader{R: reader, N: (16 << 20) + 1}
	scan := bufio.NewScanner(limited)
	scan.Buffer(make([]byte, 64<<10), 4<<20)
	for scan.Scan() {
		var ev struct {
			Type, Result, Subtype string
			IsError               bool `json:"is_error"`
			Turns                 int  `json:"num_turns"`
			Error                 json.RawMessage
			Part                  struct {
				Text, Reason, Tool string
				State              struct{ Status string }
				Tokens             struct {
					Input, Output int64
					Cache         struct{ Read, Write int64 }
				}
			}
			Usage struct {
				Input  int64 `json:"input_tokens"`
				Output int64 `json:"output_tokens"`
				Cached int64 `json:"cache_read_input_tokens"`
			}
		}
		if json.Unmarshal(scan.Bytes(), &ev) != nil {
			if strings.TrimSpace(scan.Text()) == "" {
				continue
			}
			return harnessAnswer{}, harnessProblem("Не удалось прочитать формат ответа")
		}
		if ev.Type == "" || ev.Type == "error" || ev.IsError {
			var failure struct {
				Name string
				Data struct{ StatusCode int }
			}
			_ = json.Unmarshal(ev.Error, &failure)
			if code := failure.Data.StatusCode; code >= 400 && code <= 599 {
				return harnessAnswer{}, harnessProblem(fmt.Sprintf("Сервер модели вернул ошибку HTTP %d", code))
			}
			switch failure.Name {
			case "ContextOverflowError":
				return harnessAnswer{}, harnessProblem("Запрос не поместился в контекст модели")
			case "ProviderAuthError":
				return harnessAnswer{}, harnessProblem("Сервер модели отклонил авторизацию")
			case "APIError":
				return harnessAnswer{}, harnessProblem("Не удалось получить ответ от сервера модели")
			}
			return harnessAnswer{}, harnessProblem("Агент сообщил об ошибке при выполнении задания")
		}
		if complete && (ev.Type == "step_finish" || ev.Type == "result" || ev.Type == "step_start" || ev.Type == "text" || ev.Type == "assistant" || ev.Type == "tool_use") {
			return harnessAnswer{}, harnessProblem("Получено несколько завершений одного ответа")
		}
		if id == "opencode" {
			switch ev.Type {
			case "step_start":
				text.Reset()
				if progress != nil {
					progress(result.Steps+1, "start")
				}
			case "tool_use":
				if progress != nil {
					action := harnessAction(ev.Part.Tool)
					switch ev.Part.State.Status {
					case "completed":
						progress(result.Steps+1, action)
					case "error":
						progress(result.Steps+1, action+"_error")
					}
				}
			case "text":
				text.WriteString(ev.Part.Text)
			case "step_finish":
				result.Steps++
				switch ev.Part.Reason {
				case "stop", "":
					complete = true
				case "length":
					return harnessAnswer{}, harnessProblem("Модель исчерпала лимит токенов ответа")
				case "tool-calls":
					complete = false
					text.Reset()
				default:
					return harnessAnswer{}, harnessProblem("Модель не завершила шаг")
				}
				// This runner reports uncached input separately. The shared
				// prompt count includes both reads and writes to the cache.
				tok := ev.Part.Tokens
				usage.PromptTokens += tok.Input + tok.Cache.Read + tok.Cache.Write
				usage.CachedTokens += tok.Cache.Read
				usage.CompletionTokens += tok.Output
			}
		} else if id == "qwen-code" && ev.Type == "result" {
			if ev.Subtype != "" && ev.Subtype != "success" {
				return harnessAnswer{}, harnessProblem("Агент сообщил об ошибке при выполнении задания")
			}
			complete = true
			result.Steps = ev.Turns
			text.Reset()
			text.WriteString(ev.Result)
			// The result event already includes cache reads in input_tokens.
			usage.PromptTokens, usage.CompletionTokens = ev.Usage.Input, ev.Usage.Output
			usage.CachedTokens = ev.Usage.Cached
		}
		if text.Len() > 1<<20 {
			return harnessAnswer{}, harnessProblem("Ответ превысил допустимый размер")
		}
	}
	if err := scan.Err(); err != nil {
		return harnessAnswer{}, err
	}
	if limited.N == 0 {
		return harnessAnswer{}, harnessProblem("Поток данных превысил допустимый размер")
	}
	if !complete {
		return harnessAnswer{}, incompleteAnswer
	}
	result.Text = strings.TrimSpace(text.String())
	if result.Text == "" {
		return harnessAnswer{}, harnessProblem("Модель вернула пустой ответ")
	}
	return result, nil
}
