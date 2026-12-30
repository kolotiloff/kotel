package localagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

// ChatRequest is one turn sent to an OpenAI-compatible chat completions server.
type ChatRequest struct {
	ToolChoice      string    `json:"tool_choice,omitempty"`
	Images          [][]byte  `json:"-"`
	ChatPictures    [][]byte  `json:"-"`
	Model           string    `json:"model"`
	Messages        []Message `json:"messages"`
	Tools           []ToolDef `json:"tools,omitempty"`
	Stream          bool      `json:"stream"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
	Temperature     *float64  `json:"temperature,omitempty"`
	StreamOptions   *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options,omitempty"`
}

// StreamCallbacks receives incremental chunks while a model turn is streaming.
type StreamCallbacks struct {
	OnTextDelta      func(delta string)
	OnReasoningDelta func(delta string)
}

// ChatResult is the completed response from one StreamChat call.
type ChatResult struct {
	// Set only on a truncated SSE stream after at least one output delta.
	// No partial text, reasoning or tool arguments leave the decoder.
	interruptedStream bool
	Text              string
	Reasoning         string
	ToolCalls         []ToolCall
	Usage             UsageMetrics
	Model             string
}

// LLMClient abstracts the model transport so the harness is decoupled from
// llama.cpp, qwen4_fast, Strata, Ollama or broker proxying.
type LLMClient interface {
	StreamChat(ctx context.Context, req ChatRequest, cb StreamCallbacks) (ChatResult, error)
	ListModels(ctx context.Context) ([]string, error)
}

// OpenAIClient talks to any OpenAI-compatible /v1/chat/completions server.
type OpenAIClient struct {
	BaseURL      string
	APIKey       string
	HTTPClient   *http.Client
	IdleTimeout  time.Duration
	StartTimeout time.Duration // Optional budget through the first response data.
	paired       bool
	apiRoute     bool
}

func (ep EndpointConfig) usesNInferRuntime() bool {
	return ep.Engine == EngineQwen4Fast && (ep.Mode == EndpointModeManaged || ep.Mode == EndpointModeNetworkProxy)
}

// NewOpenAIClient creates an OpenAI-compatible client for endpoint.
func NewOpenAIClient(endpoint EndpointConfig) *OpenAIClient {
	baseURL := strings.TrimRight(strings.TrimSpace(endpoint.BaseURL), "/")
	// The managed process exposes /health at the root, but chat lives under /v1.
	if endpoint.usesNInferRuntime() && baseURL != "" && !strings.HasSuffix(baseURL, "/v1") {
		baseURL += "/v1"
	}
	return &OpenAIClient{
		BaseURL:  baseURL,
		paired:   endpoint.Mode == EndpointModeNetworkProxy,
		apiRoute: endpoint.isOpenAIRoute(),
		APIKey:   strings.TrimSpace(endpoint.APIKey),
		HTTPClient: &http.Client{
			// No total client timeout so long streaming responses are controlled
			// strictly by ctx cancellation and step deadlines.
			Transport: http.DefaultTransport,
		},
	}
}

func (c *OpenAIClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

func (c *OpenAIClient) applyHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
}

// ModelGatewayHeader is set by Kotel's loopback model proxy only.
// Match known values without copying server text into the diagnostic.
const ModelGatewayHeader = "X-Kotel-Model-Gateway"
const ModelGatewayReasonHeader = "X-Kotel-Model-Gateway-Reason"

type modelHTTPFailure string

func (e modelHTTPFailure) Error() string { return string(e) }

func modelHTTPProblem(resp *http.Response, paired bool) modelHTTPFailure {
	if paired && resp.StatusCode == http.StatusBadGateway {
		switch resp.Header.Get(ModelGatewayHeader) {
		case "transport":
			// Do not forward response bodies or unrecognized diagnostic values.
			switch resp.Header.Get(ModelGatewayReasonHeader) {
			case "interrupted":
				return "Соединение с удалённой моделью прервано (HTTP 502)"
			case "timeout":
				return "Истекло время ожидания удалённой модели (HTTP 502)"
			case "canceled":
				return "Запрос к удалённой модели отменён (HTTP 502)"
			case "network-changed":
				return "Сеть Котла изменилась (HTTP 502)"
			case "untrusted":
				return "Не удалось подтвердить подлинность сервера (HTTP 502)"
			}
			return "Не удалось получить ответ по сети Котла (HTTP 502)"
		case "upstream":
			return "Сервер в сети Котла вернул ошибку HTTP 502"
		}
	}
	return modelHTTPFailure(fmt.Sprintf("Сервер модели вернул ошибку HTTP %d", resp.StatusCode))
}

// ListModels queries GET {BaseURL}/models and returns sorted model IDs.
func (c *OpenAIClient) ListModels(ctx context.Context) ([]string, error) {
	if c.BaseURL == "" {
		return nil, errors.New("empty endpoint base_url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	c.applyHeaders(req)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusBadGateway {
		return nil, modelHTTPFailure("Не удалось получить список моделей. " + modelHTTPProblem(resp, c.paired))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("models endpoint returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("invalid models response: %w", err)
	}
	models := make([]string, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		if id := strings.TrimSpace(m.ID); id != "" {
			models = append(models, id)
		}
	}
	sort.Strings(models)
	return models, nil
}

// Keep a silent model connection distinct from a cancelled task or a
// benchmark that exhausted its overall budget. Do not retain endpoint URLs.
type modelIdleError struct {
	timeout       time.Duration
	beforeHeaders bool
}

func (e modelIdleError) Error() string {
	if e.beforeHeaders {
		return fmt.Sprintf("Не получено начало ответа модели за %g с", e.timeout.Seconds())
	}
	return fmt.Sprintf("Нет данных от модели в течение %g с", e.timeout.Seconds())
}

func (e modelIdleError) Unwrap() error { return context.DeadlineExceeded }

// StreamChat sends a streaming chat completion request and accumulates text,
// reasoning, structured tool calls, and token/speed telemetry.
func (c *OpenAIClient) StreamChat(ctx context.Context, req ChatRequest, cb StreamCallbacks) (result ChatResult, err error) {
	if c.BaseURL == "" {
		return ChatResult{}, errors.New("empty endpoint base_url")
	}
	// Bound stalled connections while allowing a healthy stream to run
	// longer than a single inactivity interval.
	var idle *time.Timer
	var gotHeaders, gotData bool
	if c.IdleTimeout > 0 {
		streamCtx, cancel := context.WithCancelCause(ctx)
		defer cancel(nil)
		ctx = streamCtx
		start := c.StartTimeout
		if start <= 0 {
			start = c.IdleTimeout
		}
		idleErr := modelIdleError{timeout: start}
		idle = time.AfterFunc(start, func() { cancel(idleErr) })
		defer idle.Stop()
		defer func() {
			if err != nil && context.Cause(streamCtx) == idleErr {
				// Only this goroutine observes response headers and body reads.
				budget := start
				if gotData {
					budget = c.IdleTimeout
				}
				err = modelIdleError{timeout: budget, beforeHeaders: !gotHeaders}
			}
		}()
	}
	req.Stream = true
	req.StreamOptions = &struct {
		IncludeUsage bool `json:"include_usage"`
	}{IncludeUsage: true}

	payload, err := chatPayload(req)
	if err != nil {
		return ChatResult{}, err
	}

	started := time.Now()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return ChatResult{}, err
	}
	c.applyHeaders(httpReq)

	resp, err := c.httpClient().Do(httpReq)
	if err != nil {
		return ChatResult{}, err
	}
	gotHeaders = true
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusBadGateway {
			return ChatResult{}, modelHTTPProblem(resp, c.paired)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return ChatResult{}, fmt.Errorf("chat completions returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	defer func() {
		result.Usage.RequestMs = time.Since(started).Milliseconds()
		if c.apiRoute {
			result.Usage.TokensPerSec = apiRequestSpeed(result.Usage.CompletionTokens, result.Usage.RequestMs)
		}
	}()
	var body io.Reader = resp.Body
	if idle != nil {
		body = idleReader{Reader: resp.Body, reset: func() {
			gotData = true
			idle.Reset(c.IdleTimeout)
		}}
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") && !strings.Contains(ct, "event-stream") {
		return decodeNonStreamingResponse(body, started, cb)
	}
	return decodeSSEStream(body, started, cb)
}

type idleReader struct {
	io.Reader
	reset func()
}

func (r idleReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n > 0 {
		r.reset()
	}
	return n, err
}

type sseChunk struct {
	Error   json.RawMessage `json:"error"`
	Model   string          `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		Message struct {
			Content          string     `json:"content"`
			ReasoningContent string     `json:"reasoning_content"`
			ToolCalls        []ToolCall `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		AgentMs             int64           `json:"kotel_agent_ms"`
		PromptTokens        int64           `json:"prompt_tokens"`
		CompletionTokens    int64           `json:"completion_tokens"`
		CompletionDetails   json.RawMessage `json:"completion_tokens_details"`
		PromptTokensDetails *struct {
			CachedTokens int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
	} `json:"usage"`
	Timings *struct {
		PredictedPerSecond float64 `json:"predicted_per_second"`
		CacheN             int64   `json:"cache_n"`
	} `json:"timings"`
}

// Some compatible engines signal a generation failure inside HTTP 200.
func (chunk sseChunk) chatError() error {
	if len(chunk.Error) == 0 || string(chunk.Error) == "null" {
		return nil
	}
	var detail struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(chunk.Error, &detail) == nil && detail.Message != "" {
		return errors.New(detail.Message)
	}
	return fmt.Errorf("chat completions: %.1024s", chunk.Error)
}

// A complete JSON message or the stream sentinel can stand in for an
// omitted finish reason. An explicit failure always takes precedence.
func validateChatFinish(reason string, res ChatResult, calls int) error {
	switch reason {
	case "", "stop":
	case "tool_calls":
		if calls == 0 {
			return errors.New("модель не вернула ожидаемый вызов инструмента")
		}
	case "length":
		return errors.New("ответ модели прерван из-за лимита токенов")
	default:
		return fmt.Errorf("модель не подтвердила завершение ответа (%q)", reason)
	}
	if calls == 0 && strings.TrimSpace(res.Text) == "" {
		if res.Usage.ReasoningTokens > 0 || strings.TrimSpace(res.Reasoning) != "" {
			return errors.New("модель завершила рассуждение без ответа и вызова инструмента")
		}
		return errors.New("модель вернула пустой ответ")
	}
	return nil
}

func decodeNonStreamingResponse(r io.Reader, started time.Time, cb StreamCallbacks) (ChatResult, error) {
	body, err := io.ReadAll(io.LimitReader(r, (8<<20)+1))
	if err != nil {
		return ChatResult{}, err
	}
	if len(body) > 8<<20 {
		return ChatResult{}, errors.New("слишком большой ответ модели")
	}
	var chunk sseChunk
	if err := json.Unmarshal(body, &chunk); err != nil {
		return ChatResult{}, err
	}
	var res ChatResult
	applyChunkUsage(&res.Usage, &chunk)
	if err := chunk.chatError(); err != nil {
		return ChatResult{Usage: res.Usage}, err
	}
	res.Model = chunk.Model
	if len(chunk.Choices) == 0 {
		return ChatResult{Usage: res.Usage}, errors.New("модель не вернула ответ")
	}
	choice := chunk.Choices[0]
	msg := choice.Message
	res.Text = msg.Content
	res.Reasoning = msg.ReasoningContent
	if err := validateChatFinish(choice.FinishReason, res, len(msg.ToolCalls)); err != nil {
		return ChatResult{Usage: res.Usage}, err
	}
	res.ToolCalls = msg.ToolCalls
	if res.Reasoning != "" && cb.OnReasoningDelta != nil {
		cb.OnReasoningDelta(res.Reasoning)
	}
	if res.Text != "" && cb.OnTextDelta != nil {
		cb.OnTextDelta(res.Text)
	}
	// A buffered response has no observable time to the first token.
	// The paired host measures the entire CLI invocation, including startup.
	// Never compare clocks across machines or report a buffered first token.
	if chunk.Usage != nil && chunk.Usage.AgentMs > 0 {
		elapsed := time.Since(started).Milliseconds()
		if chunk.Usage.AgentMs <= elapsed {
			res.Usage.AgentMs = chunk.Usage.AgentMs
			res.Usage.RoundTripMs = elapsed
		}
	}
	return res, nil
}

func decodeSSEStream(r io.Reader, started time.Time, cb StreamCallbacks) (ChatResult, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)

	var res ChatResult
	var textBuf, reasonBuf strings.Builder
	type callAcc struct {
		id   string
		name strings.Builder
		args strings.Builder
	}
	callsByIndex := map[int]*callAcc{}
	var firstTokenAt time.Time
	var finish string
	var done bool

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			done = true
			break
		}
		if data == "" {
			continue
		}
		var chunk sseChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return ChatResult{Usage: res.Usage}, errors.New("повреждено событие в потоке ответа модели")
		}
		applyChunkUsage(&res.Usage, &chunk)
		if err := chunk.chatError(); err != nil {
			return ChatResult{Usage: res.Usage}, err
		}
		if chunk.Model != "" && res.Model == "" {
			res.Model = chunk.Model
		}
		if len(chunk.Choices) > 0 {
			if finish != "" {
				return ChatResult{Usage: res.Usage}, errors.New("модель продолжила ответ после завершения")
			}
			finish = chunk.Choices[0].FinishReason
			delta := chunk.Choices[0].Delta
			rDelta := delta.ReasoningContent
			if rDelta == "" {
				rDelta = delta.Reasoning
			}
			if rDelta != "" {
				if firstTokenAt.IsZero() {
					firstTokenAt = time.Now()
				}
				reasonBuf.WriteString(rDelta)
				if cb.OnReasoningDelta != nil {
					cb.OnReasoningDelta(rDelta)
				}
			}
			if delta.Content != "" {
				if firstTokenAt.IsZero() {
					firstTokenAt = time.Now()
				}
				textBuf.WriteString(delta.Content)
				if cb.OnTextDelta != nil {
					cb.OnTextDelta(delta.Content)
				}
			}
			for _, tc := range delta.ToolCalls {
				if firstTokenAt.IsZero() {
					firstTokenAt = time.Now()
				}
				acc := callsByIndex[tc.Index]
				if acc == nil {
					acc = &callAcc{}
					callsByIndex[tc.Index] = acc
				}
				if tc.ID != "" {
					acc.id = tc.ID
				}
				if tc.Function.Name != "" {
					acc.name.WriteString(tc.Function.Name)
				}
				if tc.Function.Arguments != "" {
					acc.args.WriteString(tc.Function.Arguments)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return ChatResult{Usage: res.Usage, interruptedStream: !firstTokenAt.IsZero()}, err
	}

	if !done && finish == "" {
		return ChatResult{Usage: res.Usage, interruptedStream: !firstTokenAt.IsZero()}, errors.New("поток ответа модели оборвался до завершения")
	}
	res.Text = textBuf.String()
	res.Reasoning = reasonBuf.String()
	if err := validateChatFinish(finish, res, len(callsByIndex)); err != nil {
		return ChatResult{Usage: res.Usage}, err
	}
	if !firstTokenAt.IsZero() {
		res.Usage.TTFTMs = firstTokenAt.Sub(started).Milliseconds()
	}
	if res.Usage.TokensPerSec == 0 && res.Usage.CompletionTokens > 0 {
		genStart := firstTokenAt
		if genStart.IsZero() {
			genStart = started
		}
		if sec := time.Since(genStart).Seconds(); sec > 0.001 {
			res.Usage.TokensPerSec = float64(res.Usage.CompletionTokens) / sec
		}
	}

	if len(callsByIndex) > 0 {
		indices := make([]int, 0, len(callsByIndex))
		for idx := range callsByIndex {
			indices = append(indices, idx)
		}
		sort.Ints(indices)
		for _, idx := range indices {
			acc := callsByIndex[idx]
			res.ToolCalls = append(res.ToolCalls, ToolCall{
				ID:   acc.id,
				Type: "function",
				Function: ToolFunction{
					Name:      acc.name.String(),
					Arguments: acc.args.String(),
				},
			})
		}
	}
	return res, nil
}

// A malformed optional breakdown must not invalidate a usable answer.
func reportedReasoning(details json.RawMessage, output int64) int64 {
	var counts struct {
		Reasoning int64 `json:"reasoning_tokens"`
	}
	if len(details) == 0 || json.Unmarshal(details, &counts) != nil || counts.Reasoning < 0 || counts.Reasoning > output {
		return 0
	}
	return counts.Reasoning
}

func applyChunkUsage(u *UsageMetrics, chunk *sseChunk) {
	if chunk.Usage != nil {
		if chunk.Usage.PromptTokens > 0 {
			u.PromptTokens = chunk.Usage.PromptTokens
		}
		if chunk.Usage.CompletionTokens > 0 {
			u.CompletionTokens = chunk.Usage.CompletionTokens
		}
		if len(chunk.Usage.CompletionDetails) > 0 || u.ReasoningTokens > u.CompletionTokens {
			u.ReasoningTokens = reportedReasoning(chunk.Usage.CompletionDetails, u.CompletionTokens)
		}
		if chunk.Usage.PromptTokensDetails != nil && chunk.Usage.PromptTokensDetails.CachedTokens > 0 {
			u.CachedTokens = chunk.Usage.PromptTokensDetails.CachedTokens
		} else if chunk.Usage.CacheReadInputTokens > 0 {
			u.CachedTokens = chunk.Usage.CacheReadInputTokens
		}
	}
	if chunk.Timings != nil {
		if chunk.Timings.PredictedPerSecond > 0 {
			u.TokensPerSec = chunk.Timings.PredictedPerSecond
		}
		if chunk.Timings.CacheN > 0 && u.CachedTokens == 0 {
			u.CachedTokens = chunk.Timings.CacheN
		}
	}
}

// RuntimeModel resolves a managed server's live model ID for both the
// tool loop and direct requests such as a tool-free benchmark judge.
func (c *OpenAIClient) RuntimeModel(ctx context.Context, endpoint EndpointConfig, requested string) (string, error) {
	if !endpoint.usesNInferRuntime() {
		return requested, nil
	}
	// Only label our discovery deadline. A shorter parent task or a
	// failed transport must not be reported as a 20-second lookup.
	const lookupTimeout modelHTTPFailure = "NInfer не вернул список моделей за 20 секунд"
	listCtx, cancel := context.WithTimeoutCause(ctx, 20*time.Second, lookupTimeout)
	defer cancel()
	models, err := c.ListModels(listCtx)
	if err != nil {
		if context.Cause(listCtx) == lookupTimeout && errors.Is(err, context.DeadlineExceeded) {
			return "", lookupTimeout
		}
		return "", err
	}
	return selectNInferModel(requested, models)
}

// NInfer serves one artifact under its own ID. The saved file stem and
// agent override can both predate the running server. Never guess between IDs.
func selectNInferModel(requested string, models []string) (string, error) {
	switch {
	case len(models) == 0:
		return "", modelHTTPFailure("NInfer не вернул список загруженных моделей")
	case len(models) == 1:
		return models[0], nil
	case slices.Contains(models, requested):
		return requested, nil
	default:
		return "", modelHTTPFailure("NInfer вернул несколько моделей, укажите точный ID модели")
	}
}

// ProbeEndpoint tests the selected model with its native request format.
func ProbeEndpoint(ctx context.Context, endpoint EndpointConfig) ProbeResult {
	client := NewOpenAIClient(endpoint)
	models, err := client.ListModels(ctx)
	if err != nil {
		return ProbeResult{Error: err.Error()}
	}
	model := strings.TrimSpace(endpoint.Model)
	if endpoint.usesNInferRuntime() {
		model, err = selectNInferModel(model, models)
		if err != nil {
			return ProbeResult{Models: models, Error: err.Error()}
		}
	} else if model == "" && len(models) > 0 {
		model = models[0]
	}
	res := ProbeResult{
		Models:        models,
		SelectedModel: model,
	}
	if model == "" {
		res.Error = "server returned no models"
		return res
	}

	if IsDustModel(model) {
		turn, err := generateDust(ctx, client, dustRequest(model, "A solid cube with 50 mm sides."))
		res.TTFTMs, res.TokensPerSec = turn.Usage.TTFTMs, turn.Usage.TokensPerSec
		res.OK = err == nil
		if err != nil {
			res.Error = err.Error()
		}
		return res
	}

	probeTool := ToolDef{
		Type: "function",
		Function: ToolFunctionDef{
			Name:        "kotel_probe_ping",
			Description: "Return a short pong token to confirm tool calling works.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"value":{"type":"string"}},"required":["value"],"additionalProperties":false}`),
		},
	}
	known := map[string]bool{"kotel_probe_ping": true}

	msgs := []Message{
		{Role: "system", Content: "You are a connection probe. Call the tool kotel_probe_ping with value \"ok\" immediately."},
		{Role: "user", Content: "Run the probe now."},
	}
	turn1, err := client.StreamChat(ctx, ChatRequest{
		Model:    model,
		Messages: msgs,
		Tools:    []ToolDef{probeTool},
	}, StreamCallbacks{})
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.TTFTMs = turn1.Usage.TTFTMs
	res.TokensPerSec = turn1.Usage.TokensPerSec

	parsed := ParseAssistantOutput(turn1.Text, turn1.Reasoning, turn1.ToolCalls, known, endpoint.AllowTextToolCalls)
	if len(parsed.ToolCalls) == 0 {
		res.OK = strings.TrimSpace(turn1.Text) != ""
		if !res.OK {
			res.Error = "модель вернула пустой ответ"
		}
		return res
	}
	tc := parsed.ToolCalls[0]
	msgs = append(msgs,
		Message{Role: "assistant", Content: parsed.Text, ToolCalls: []ToolCall{tc}},
		Message{Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name, Content: `{"pong":"ok"}`},
	)
	turn2, err := client.StreamChat(ctx, ChatRequest{
		Model:    model,
		Messages: msgs,
		Tools:    []ToolDef{probeTool},
	}, StreamCallbacks{})
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if turn2.Usage.TokensPerSec > 0 {
		res.TokensPerSec = turn2.Usage.TokensPerSec
	}
	res.OK = strings.TrimSpace(turn2.Text) != "" || len(turn2.ToolCalls) > 0
	if !res.OK {
		res.Error = "модель вернула пустой ответ после вызова инструмента"
	}
	res.ToolCallingOK = strings.TrimSpace(turn2.Text) != ""
	return res
}
