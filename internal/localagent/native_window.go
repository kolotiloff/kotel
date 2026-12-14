//go:build kotel_harness_check

package localagent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const windowCheckCommand = "/harness-check qwen4 ninfer window"

func checkLongWindow(ctx context.Context, o RunOptions, j *SessionJournal, r RunResult, brief string, emit func(Event)) (RunResult, error) {
	ep := o.Snapshot.Endpoint
	if _, ok := initialOwnerPrompt(brief); !ok || !o.OwnerChat || o.Benchmark || o.Messenger || !o.FullAccess || o.Snapshot.Agent.ReadOnly || !acceptsReadEndpoint(ep, r.Model, true) || (o.Snapshot.Agent.Harness != "" && o.Snapshot.Agent.Harness != "kotel") {
		return r, errors.New("Для проверки нужна отдельная задача Qwen 4 через NInfer")
	}
	var nonce [9]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return r, e
	}
	a, b, c := hex.EncodeToString(nonce[:3]), hex.EncodeToString(nonce[3:6]), hex.EncodeToString(nonce[6:])
	block := strings.Repeat(" blue red gold green", 15000)
	text := "Remember the three codes. FIRST=" + a + "\n" + block + "\nSECOND=" + b + "\n" + block + "\nTHIRD=" + c + "\nReturn only the FIRST, SECOND and THIRD codes in order, separated by spaces. /no_think"
	const call = "window-check"
	const title = "Проверка длинного контекста"
	if err := j.append(JournalEntry{Kind: "message", Message: &Message{Role: "user", Content: brief}}, JournalEntry{Kind: "intent", CallID: call, Tool: title, Args: "{}"}); err != nil {
		return r, err
	}
	emit(Event{Type: "command_start", Title: call, Text: title, Model: r.Model})
	sub, cancel := context.WithTimeout(ctx, 300*time.Second)
	defer cancel()
	start := time.Now()
	ans, e := NewOpenAIClient(ep).StreamChat(sub, ChatRequest{Model: r.Model, Messages: []Message{{Role: "user", Content: text}}}, StreamCallbacks{})
	elapsed := time.Since(start).Milliseconds()
	r.Steps = 1
	r.Usage = ans.Usage
	if e != nil {
		emit(Event{Type: "command_end", Title: call, Text: "failed", Model: r.Model})
		return r, errors.New("Не удалось получить ответ на длинный запрос")
	}
	bits := ""
	for _, key := range []string{a, b, c} {
		if strings.Contains(ans.Text, key) {
			bits += "1"
		} else {
			bits += "0"
		}
	}
	report, _ := json.Marshal(map[string]any{"case": "window", "harness": "kotel", "model": r.Model, "context": NativeCheckWindow(ep), "steps": 1, "elapsed_ms": elapsed, "usage": r.Usage, "checks": bits, "exact": strings.TrimSpace(ans.Text) == a+" "+b+" "+c, "completed": true})
	r.FinalText = string(report)
	if err := j.append(JournalEntry{Kind: "message", Message: &Message{Role: "assistant", Content: r.FinalText}}, JournalEntry{Kind: "tool_result", CallID: call, Tool: title, Output: "completed"}); err != nil {
		return r, err
	}
	emit(Event{Type: "command_end", Title: call, Text: title, Model: r.Model})
	r.Completed = true
	emit(Event{Type: "completed", Model: r.Model, Text: r.FinalText, Usage: &r.Usage})
	return r, nil
}
