package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// Match the technical ID, including repository paths and common weight suffixes.
// A user-defined display name containing "Dust" must not change the protocol.
var dustID = regexp.MustCompile(`(?i)(^|[/\\])(dust-research-v1-(2|4|9)b)([._:-](gguf|bf16|f16|fp16|f32|fp32|i?q[0-9][a-z0-9_-]*))*$`)

func IsDustModel(model string) bool { return dustID.MatchString(strings.TrimSpace(model)) }

// DustFamily identifies the weight family shared by a model and its projector.
func DustFamily(model string) string {
	match := dustID.FindStringSubmatch(strings.TrimSpace(model))
	if match == nil {
		return ""
	}
	return strings.ToLower(match[2])
}

// Dust Research v1 generates a single Sand3D program. The server supplies the
// chat template. Even a previous answer or a tool schema changes this protocol.
func dustRequest(model, description string) ChatRequest {
	const header = `{"task":"generate","lang":"sand3d","version":"1.x.x","form":"parts","joints":false}`
	return ChatRequest{Model: model, Temperature: new(float64), Messages: []Message{
		{Role: "system", Content: "You are a Sandflow 3D model."},
		{Role: "user", Content: header + "\n\n" + description},
	}}
}

func generateDust(ctx context.Context, client LLMClient, req ChatRequest) (ChatResult, error) {
	turn, err := client.StreamChat(ctx, req, StreamCallbacks{})
	if err != nil {
		if len(req.Images) > 0 {
			reason := strings.ToLower(err.Error())
			if strings.Contains(reason, "mmproj") || strings.Contains(reason, "image input is not supported") {
				return turn, errors.New("Сервер Dust не принимает фотографии. На компьютере модели подключите совместимый mmproj и перезапустите модель")
			}
		}
		return turn, err
	}
	if ctx.Err() != nil {
		return turn, ctx.Err()
	}
	if len(turn.ToolCalls) != 0 || strings.TrimSpace(turn.Text) == "" {
		return turn, errors.New("Dust не вернула код Sand3D. Опишите один объект и укажите размеры")
	}
	return turn, nil
}

type generationInput interface {
	ReadGenerationInput() (string, [][]byte, error)
}

func dustInput(opts RunOptions) (string, [][]byte, error) {
	if text := strings.TrimSpace(opts.InitialUser); text != "" {
		return text, nil, nil
	}
	if opts.Sink != nil {
		var raw string
		var err error
		if source, ok := opts.Sink.(generationInput); ok {
			var files [][]byte
			raw, files, err = source.ReadGenerationInput()
			if err == nil && len(files) > 0 {
				photos, e := dustImages(files)
				return "", photos, e
			}
		} else {
			raw, err = opts.Sink.ReadTask(true)
		}
		if err != nil {
			return "", nil, err
		}
		var brief struct {
			Task     string
			FollowUp string `json:"follow_up"`
			Answer   string
			Notes    string `json:"owner_notes"`
		}
		if err := json.Unmarshal([]byte(raw), &brief); err != nil {
			return "", nil, err
		}
		for _, field := range []string{brief.Notes, brief.FollowUp, brief.Answer, brief.Task} {
			if text := strings.TrimSpace(field); text != "" {
				return text, nil, nil
			}
		}
	}
	return "", nil, errors.New("Опишите объект или прикрепите до четырёх фотографий")
}

func runDust(ctx context.Context, opts RunOptions, client LLMClient, j *SessionJournal, prev []StepTelemetry, sessionID, model string, emit func(Event)) (RunResult, error) {
	r := RunResult{SessionID: sessionID, Model: model}
	fail := func(kind string, err error) (RunResult, error) {
		r.Failure = kind
		emit(Event{Type: "failed", Failure: kind, Text: err.Error()})
		return r, err
	}
	if h := opts.Snapshot.Agent.Harness; h != "" && h != "kotel" {
		return fail("unsupported_harness", errors.New("Для Dust выберите Kotel Harness в режиме Sand3D"))
	}
	if err := ctx.Err(); err != nil {
		return fail("cancelled", err)
	}
	text, photos, err := dustInput(opts)
	if err != nil {
		return fail("read_task", err)
	}
	entry := text
	if len(photos) > 0 {
		entry = "Генерация Sand3D по фотографиям"
	}
	if err := j.AppendMessage(Message{Role: "user", Content: entry}); err != nil {
		return fail("journal_error", err)
	}
	var answer string
	switch strings.TrimRight(strings.ToLower(text), " ?!.？") {
	case "что ты умеешь", "что ты можешь", "what can you do", "/help":
		answer = "Dust создаёт код Python для Sand3D по описанию одного объекта. Прикрепите до четырёх фотографий или укажите форму и размеры, например «Сплошной куб со стороной 50 мм». Каждое описание обрабатывается отдельно. Котёл показывает код без запуска."
	default:
		req := dustRequest(model, text)
		req.Images = photos
		r.Steps = 1
		turn, err := generateDust(ctx, client, req)
		r.Usage = turn.Usage
		if err == nil || turn.Usage.PromptTokens > 0 || turn.Usage.CompletionTokens > 0 {
			action := "Генерация кода Sand3D"
			if err != nil {
				action = interruptedRequest
			}
			step, snapshot := newSessionMetrics(prev).observe(r.Usage, action, req.Messages, 0, opts.Snapshot.Endpoint.ContextWindow)
			snapshot.RunSteps = 1
			if e := j.append(JournalEntry{Kind: "step_telemetry", StepTelemetry: &step}); e != nil {
				return fail("journal_error", e)
			}
			emit(Event{Type: "usage", Model: model, Usage: &r.Usage, Telemetry: snapshot})
		}
		if ctx.Err() != nil {
			return fail("cancelled", ctx.Err())
		}
		if err != nil {
			return fail("provider_error", err)
		}
		answer = strings.TrimSpace(turn.Text)
		if !strings.HasPrefix(answer, "```") {
			answer = "```python\n" + answer + "\n```"
		}
	}
	if err := j.AppendMessage(Message{Role: "assistant", Content: answer}); err != nil {
		return fail("journal_error", err)
	}
	if opts.Sink != nil && !opts.OwnerChat {
		if err := opts.Sink.Report(answer, "", "", nil, nil); err != nil {
			return fail("report_error", err)
		}
	}
	r.FinalText, r.Completed = answer, true
	emit(Event{Type: "completed", Model: model, Text: answer, Usage: &r.Usage})
	return r, nil
}
