package localagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"golang.org/x/sys/cpu"
)

var openCodePackage = harnessPackage{
	Name:              "OpenCode",
	Pkg:               "opencode-ai",
	Bin:               "opencode",
	nativePackage:     NativeHarnessPackage,
	nativePlaceholder: "bin/opencode.exe",
	ProbeEnv:          []string{"OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_MODELS_FETCH=1"},
	lineLimit:         4 << 20,
	harnessAdapter:    openCodeAdapter{},
}

type openCodeAdapter struct{}

func (openCodeAdapter) newDecoder() harnessDecoder { return &openCodeDecoder{} }

func (openCodeAdapter) exercise(user string) (string, string) {
	return "write", "Create exactly one file named answer.json in the current working directory. The exercise below specifies its contents.\n<exercise>\n" + user +
		"\n</exercise>\nUse the write tool now. Put the absolute path to answer.json in filePath and the serialized JSON object in content. Do not answer with JSON in chat. After the write succeeds reply only Done."
}

func (openCodeAdapter) configure(l *harnessLaunch) error {
	home, base, model, opts := l.home, l.base, l.model, l.opts

	// A fresh OpenCode config otherwise downloads its optional plugin
	// dependencies on every run. Scope npm's offline setting to that
	// directory only. Project commands must keep their own npm settings.
	configDir := filepath.Join(home, "opencode")
	if err := os.Mkdir(configDir, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(configDir, ".npmrc"), []byte("offline=true\n"), 0600); err != nil {
		return err
	}
	if opts.Benchmark || opts.OwnerChat {
		// Changing HOME alone does not stop ancestor skill discovery.
		// Ordinary chats get the bounded project catalog above.
		l.env = append(l.env, "OPENCODE_DISABLE_EXTERNAL_SKILLS=1")
	}
	cfg := map[string]any{"enabled_providers": []string{"kotel"}, "autoupdate": false, "share": "disabled", "provider": map[string]any{"kotel": map[string]any{
		"npm": "@ai-sdk/openai-compatible", "name": "Kotel", "options": map[string]string{"baseURL": base, "apiKey": "{env:OPENAI_API_KEY}"}, "models": map[string]any{model: map[string]string{"name": model}},
	}}}
	if compactDatasetHarness(opts, "1.19.6") {
		const prompt = "You are a file submission agent. Create the single requested JSON file using the write tool. For filePath use the absolute path in your current working directory. Put serialized JSON in content. The exercise only describes what goes into the file. Never execute simulated functions. Submit the file, then reply Done."
		cfg["agent"] = map[string]any{"build": map[string]string{"prompt": prompt}}
		// OpenCode groups write and edit under its edit permission.
		cfg["permission"] = map[string]string{"*": "deny", "read": "allow", "edit": "allow", "external_directory": "deny"}
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	l.env = append(l.env, "OPENCODE_CONFIG_CONTENT="+string(encoded), "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_MODELS_FETCH=1")
	// The session is private and discarded. Without a title the runner
	// requests another inference just to name it.
	l.args = append(l.args, "run", "--format", "json", "--model", "kotel/"+model, "--title", "Kotel")
	return nil
}

// NativeHarnessPackage selects the same platform archive at download and
// launch. Recent packages ship a placeholder in the wrapper. Do not run
// lifecycle scripts to replace it.
func NativeHarnessPackage() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	name := "opencode-" + runtime.GOOS + "-" + arch
	if arch == "x64" && !cpu.X86.HasAVX2 {
		name += "-baseline"
	}
	if runtime.GOOS == "linux" {
		loader := map[string]string{"x64": "x86_64", "arm64": "aarch64"}[arch]
		if _, err := os.Stat("/lib/ld-musl-" + loader + ".so.1"); err == nil {
			name += "-musl"
		}
	}
	return name
}

type openCodeEvent struct {
	Type    string
	IsError bool `json:"is_error"`
	Error   json.RawMessage
	Part    struct {
		Text, Reason, Tool, CallID string
		State                      struct {
			Status string
			Time   struct{ Start, End int64 }
		}
		Tokens struct {
			Input, Output int64
			Cache         struct{ Read, Write int64 }
		}
	}
}

type openCodeDecoder struct {
	event openCodeEvent
}

func (d *openCodeDecoder) consume(line []byte, out *harnessOutputState) error {
	ev := &d.event
	if decodeHarnessLine(line, ev) != nil {
		return malformedEvent
	}
	if err := out.checkEvent(ev.Type, ev.IsError, ev.Error); err != nil {
		return err
	}
	switch ev.Type {
	case "step_start":
		out.text.Reset()
		if out.progress != nil {
			out.progress(out.Steps+1, "start", 0, "", nil)
		}
	case "tool_use":
		if out.progress != nil {
			action := harnessAction(ev.Part.Tool)
			var elapsed time.Duration
			if span := ev.Part.State.Time; span.Start > 0 && span.End > span.Start && span.End-span.Start <= 86400000 {
				elapsed = time.Duration(span.End-span.Start) * time.Millisecond
			}
			switch ev.Part.State.Status {
			case "completed":
				out.progress(out.Steps+1, action, elapsed, ev.Part.CallID, nil)
			case "error":
				out.progress(out.Steps+1, action+"_error", elapsed, ev.Part.CallID, nil)
			}
		}
	case "text":
		out.text.WriteString(ev.Part.Text)
	case "step_finish":
		out.Steps++
		switch ev.Part.Reason {
		case "stop", "":
			out.finished = true
		case "length":
			return harnessProblem("Модель исчерпала лимит токенов ответа")
		case "tool-calls":
			out.finished = false
			out.text.Reset()
		default:
			return harnessProblem("Модель не завершила шаг")
		}
		// This runner reports uncached input separately. The shared
		// prompt count includes both reads and writes to the cache.
		tok := ev.Part.Tokens
		out.Usage.PromptTokens += tok.Input + tok.Cache.Read + tok.Cache.Write
		out.Usage.CachedTokens += tok.Cache.Read
		out.Usage.CompletionTokens += tok.Output
	}
	return nil
}
