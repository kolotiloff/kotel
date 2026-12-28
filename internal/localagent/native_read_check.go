//go:build kotel_harness_check

package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// This acceptance build runs a closed workload only on an explicit fresh
// owner request. No task-supplied paths, arguments or commands are accepted.
func init() { nativeReadCheck = compareNativeReads }

const readCheckCommand = "/harness-check qwen3 read"
const absoluteReadCheck = "/harness-check qwen3 absolute"
const nInferReadCheck = "/harness-check qwen4 ninfer read"
const nInferAbsoluteReadCheck = "/harness-check qwen4 ninfer absolute"
const readCheckPrompt = "Use the file read tool to read alpha.txt in the current directory. What is the code in the file? Do not change any files. /no_think"

func acceptsReadEndpoint(ep EndpointConfig, model string, ninfer bool) bool {
	u, err := url.Parse(ep.BaseURL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/v1") || ep.APIKey != "" || ep.Mode != EndpointModeManaged {
		return false
	}
	if ninfer {
		return ep.Engine == EngineQwen4Fast && ep.Model == "Qwen4-35B-A3B-UD-IQ4_XS-ninfer-v3" && strings.EqualFold(model, "qwen4-35b-a3b")
	}
	return ep.Engine == EngineLlamaCpp && model == "Qwen3-4B-Q4_K_M" && ep.Model == model
}

func compareNativeReads(ctx context.Context, opts RunOptions, journal *SessionJournal, session, model, user string, emit func(Event)) (RunResult, bool, error) {
	r := RunResult{SessionID: session, Model: model}
	var brief struct{ Task string }
	if json.Unmarshal([]byte(user), &brief) != nil {
		return r, false, nil
	}
	if brief.Task == windowCheckCommand && NativeCheckWindow(opts.Snapshot.Endpoint) == 131072 {
		result, err := checkLongWindow(ctx, opts, journal, r, user, emit)
		return result, true, err
	}
	if f, ok := projectCases[brief.Task]; ok {
		result, err := runProject(ctx, opts, journal, r, user, emit, f)
		return result, true, err
	}
	if h := opts.Snapshot.Agent.Harness; h == "" || h == "kotel" {
		return r, false, nil
	}
	ninfer := brief.Task == nInferReadCheck || brief.Task == nInferAbsoluteReadCheck
	if !ninfer && brief.Task != readCheckCommand && brief.Task != absoluteReadCheck {
		return r, false, nil
	}
	if _, ok := initialOwnerPrompt(user); !ok || !opts.FullAccess || opts.Snapshot.Agent.ReadOnly || !filepath.IsAbs(opts.JournalPath) {
		return r, true, errors.New("Для проверки нужна новая задача с полным доступом")
	}
	if !acceptsReadEndpoint(opts.Snapshot.Endpoint, model, ninfer) {
		return r, true, errors.New("Для проверки нужна выбранная локальная модель с указанным движком")
	}
	root, err := os.MkdirTemp(filepath.Dir(opts.JournalPath), "read-check-")
	if err != nil {
		return r, true, errors.New("Не удалось подготовить проверку")
	}
	defer os.RemoveAll(root)
	work := filepath.Join(root, "fixture")
	if err = os.Mkdir(work, 0700); err != nil {
		return r, true, errors.New("Не удалось подготовить папку проверки")
	}
	const call = "read-check"
	const title = "Проверка скорости чтения"
	if err = journal.append(JournalEntry{Kind: "message", Message: &Message{Role: "user", Content: user}}, JournalEntry{Kind: "intent", CallID: call, Tool: title, Args: "{}"}); err != nil {
		return r, true, err
	}
	emit(Event{Type: "command_start", Title: call, Text: title, Model: model})
	var report strings.Builder
	fmt.Fprintf(&report, "%s %s, %s, ctx %d\n", opts.Snapshot.Agent.Harness, opts.HarnessVersion, model, opts.Snapshot.Endpoint.ContextWindow)
	start := time.Now()
	for i, marker := range []string{"LIME538", "JADE810", "DOVE673", "PINE205"} {
		file := filepath.Join(work, "alpha.txt")
		if i > 0 && os.Remove(file) != nil {
			return r, true, errors.New("Не удалось сменить тестовый файл")
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return r, true, errors.New("Не удалось создать тестовый файл")
		}
		_, err = f.WriteString(marker + "\n")
		if f.Close() != nil || err != nil {
			return r, true, errors.New("Не удалось подготовить файл проверки")
		}
		for j := 0; j < 2; j++ {
			direct := (i+j)%2 == 0
			path := "kotel"
			if direct {
				path = "direct"
			}
			// Every invocation has a new home and journal. Only the synthetic
			// project and model process are shared between the two paths.
			id := fmt.Sprintf("%d-%s", i+1, path)
			trial := RunOptions{Snapshot: opts.Snapshot, Workspace: work, OwnerChat: true, FullAccess: opts.FullAccess,
				HarnessRoot: opts.HarnessRoot, HarnessVersion: opts.HarnessVersion, InitialUser: readCheckPrompt, JournalPath: filepath.Join(root, id+".jsonl")}
			if brief.Task == absoluteReadCheck || brief.Task == nInferAbsoluteReadCheck {
				trial.InitialUser = strings.Replace(readCheckPrompt, "alpha.txt in the current directory", filepath.ToSlash(file), 1)
			}
			t := time.Now()
			sub, cancel := context.WithTimeout(ctx, 60*time.Second)
			result, phases, read, e := runReadTrial(sub, trial, direct)
			cancel()
			wall := time.Since(t).Milliseconds()
			r.Usage.Add(result.Usage)
			r.Steps += result.Steps
			hit := strings.Contains(result.FinalText, marker)
			fmt.Fprintf(&report, "%s %dms read=%t value=%t in=%d out=%d cached=%d ttft=%d %s\n", id, wall, read, hit, result.Usage.PromptTokens, result.Usage.CompletionTokens, result.Usage.CachedTokens, result.Usage.TTFTMs, phases)
			if e != nil {
				emit(Event{Type: "command_end", Title: call, Text: "failed", Model: model})
				return r, true, fmt.Errorf("Проверка прервана, %s", report.String())
			}
		}
	}
	fmt.Fprintf(&report, "total=%dms", time.Since(start).Milliseconds())
	r.FinalText = report.String()
	if err = journal.append(JournalEntry{Kind: "message", Message: &Message{Role: "assistant", Content: r.FinalText}}, JournalEntry{Kind: "tool_result", CallID: call, Tool: title, Output: "completed"}); err != nil {
		return r, true, err
	}
	emit(Event{Type: "command_end", Title: call, Text: title, Model: model})
	r.Completed = true
	emit(Event{Type: "completed", Model: model, Text: r.FinalText, Usage: &r.Usage})
	return r, true, nil
}

func runReadTrial(ctx context.Context, o RunOptions, direct bool) (RunResult, string, bool, error) {
	var r RunResult
	var phases []string
	var read bool
	if !direct {
		o.Emit = func(e Event) {
			if e.Type != "command_progress" {
				return
			}
			fields := strings.Split(e.Description, ":")
			if len(fields) < 4 || fields[0] != "local" || fields[1] != "harness" {
				return
			}
			if fields[3] == "read" {
				read = true
			}
			if fields[3] == "read_pending" {
				phases = append(phases, fmt.Sprintf("target=%t", len(fields) == 6 && fields[5] == "alpha.txt"))
			}
			// Exclude the file path and any later fields.
			phases = append(phases, strings.Join(fields[2:min(5, len(fields))], ":"))
		}
		res, err := Run(ctx, o)
		return res, strings.Join(phases, ","), read, err
	}
	h := o.Snapshot.Agent.Harness
	_, bin := ResolveHarness(o.HarnessRoot, h, o.HarnessVersion)
	if bin == "" {
		return r, "", false, errors.New("harness unavailable")
	}
	home, err := os.MkdirTemp("", "kotel-harness-")
	if err != nil {
		return r, "", false, err
	}
	defer os.RemoveAll(home)
	// Include fresh model discovery on both paths. The NInfer runtime ID
	// can differ from the configured filename.
	ep := o.Snapshot.Endpoint
	model, err := NewOpenAIClient(ep).RuntimeModel(ctx, ep, o.Snapshot.EffectiveModel())
	if err != nil || !acceptsReadEndpoint(ep, model, ep.usesNInferRuntime()) {
		return r, "", false, errors.New("не подтверждена модель для проверки")
	}
	cmd, err := externalCommand(o, model, bin, home)
	if err != nil {
		return r, "", false, err
	}
	prompt, err := externalPrompt(o, nil, o.InitialUser)
	if err != nil {
		return r, "", false, err
	}
	cmd.Stdin = strings.NewReader(prompt)
	answer, re, we := runHarnessProcess(ctx, cmd, h, func(step int, action string, d time.Duration, _ string, _ *int) {
		if action == "read" {
			read = true
		}
		phases = append(phases, fmt.Sprintf("%d:%s:%d", step, action, d.Milliseconds()))
	})
	r.Usage, r.FinalText, r.Steps = answer.Usage, answer.Text, answer.Steps
	return r, strings.Join(phases, ","), read, errors.Join(re, we)
}
