package localagent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

type harnessAnswer struct {
	Text  string
	Steps int
	Usage UsageMetrics
}

// The last argument is used only to correlate local events. It never
// becomes part of the activity text or network payload.
type harnessProgress func(step int, action string, elapsed time.Duration, callID string)

func (p harnessPackage) toolDetails(f ToolFunction) (string, string) {
	if p.classifyTool != nil {
		return p.classifyTool(f)
	}
	return harnessAction(f.Name), f.Arguments
}

// Shared aliases are normalized to the fixed activity vocabulary. Never
// forward an unrecognized tool name as a public action.
func harnessAction(tool string) string {
	switch tool {
	case "read", "edit", "write", "grep", "glob", "bash", "list", "skill":
		return tool
	case "find":
		return "glob"
	case "tool_search":
		return "lookup"
	case "read_file", "read_many_files":
		return "read"
	case "write_file":
		return "write"
	case "apply_patch", "edit_file", "replace":
		return "edit"
	case "ls", "list_directory":
		return "list"
	case "grep_search", "search_file_content":
		return "grep"
	case "run_shell_command", "powershell", "exec_command", "shell_command":
		return "bash"
	}
	return "tool"
}

func harnessOutput(reader io.Reader, id string) (harnessAnswer, error) {
	return readHarnessOutput(reader, id, nil)
}

const (
	unknownHarness harnessProblem = "неизвестный harness"
	malformedEvent harnessProblem = "Не удалось прочитать формат ответа"
	failedEvent    harnessProblem = "Агент сообщил об ошибке при выполнении задания"
)

// A decoder consumes a single borrowed JSON line. The stream owns the
// public answer and enforces the same completion policy for every CLI.
type harnessDecoder interface {
	consume([]byte, *harnessOutputState) error
}

type harnessOutputState struct {
	harnessAnswer
	text     strings.Builder
	finished bool
	progress harnessProgress
}

// Reuse one typed event per stream. Missing fields must never inherit an
// earlier call ID, error flag or exit code.
func decodeHarnessLine[T any](line []byte, dst *T) error {
	var zero T
	*dst = zero
	return json.Unmarshal(line, dst)
}

func readHarnessOutput(reader io.Reader, id string, progress harnessProgress) (harnessAnswer, error) {
	adapter, ok := HarnessPackages[id]
	if !ok {
		return harnessAnswer{}, unknownHarness
	}
	decoder := adapter.newDecoder()
	out := harnessOutputState{progress: progress}
	// Each CLI permits up to four maximum-size lines in total. Read one
	// extra byte to distinguish exhaustion from a real EOF.
	limited := &io.LimitedReader{R: reader, N: int64(adapter.lineLimit)*4 + 1}
	scan := bufio.NewScanner(limited)
	scan.Buffer(make([]byte, 16<<10), adapter.lineLimit)
	for scan.Scan() {
		line := scan.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if err := decoder.consume(line, &out); err != nil {
			return harnessAnswer{}, err
		}
		if out.text.Len() > 1<<20 {
			return harnessAnswer{}, harnessProblem("Ответ превысил допустимый размер")
		}
	}
	if err := scan.Err(); err != nil {
		return harnessAnswer{}, err
	}
	if limited.N == 0 {
		return harnessAnswer{}, harnessProblem("Поток данных превысил допустимый размер")
	}
	if !out.finished {
		return harnessAnswer{}, incompleteAnswer
	}
	out.Text = strings.TrimSpace(out.text.String())
	if out.Text == "" {
		return out.harnessAnswer, harnessProblem("Модель вернула пустой ответ")
	}
	return out.harnessAnswer, nil
}

func harnessEventFailure(raw json.RawMessage) error {
	var failure struct {
		Name string
		Data struct{ StatusCode int }
	}
	_ = json.Unmarshal(raw, &failure)
	if code := failure.Data.StatusCode; code >= 400 && code <= 599 {
		return harnessProblem(fmt.Sprintf("Сервер модели вернул ошибку HTTP %d", code))
	}
	switch failure.Name {
	case "ContextOverflowError":
		return harnessProblem("Запрос не поместился в контекст модели")
	case "ProviderAuthError":
		return harnessProblem("Сервер модели отклонил авторизацию")
	case "APIError":
		return harnessProblem("Не удалось получить ответ от сервера модели")
	}
	return failedEvent
}

// These streams may end with bookkeeping events. Reject any new work
// or a second result after the terminal event.
func (out *harnessOutputState) checkEvent(kind string, failed bool, raw json.RawMessage) error {
	if kind == "" || kind == "error" || failed {
		return harnessEventFailure(raw)
	}
	if out.finished {
		switch kind {
		case "step_finish", "result", "step_start", "text", "assistant", "tool_use":
			return harnessProblem("Получено несколько завершений одного ответа")
		}
	}
	return nil
}
