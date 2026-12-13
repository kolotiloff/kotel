package localagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

const (
	defaultReadLines   = 250
	maxReadLines       = 600
	maxCommandOutBytes = 16 * 1024
	maxGrepMatches     = 80
	maxListEntries     = 200
)

// TaskSink connects the 4 Kotel worker operations (read_task, report, ask,
// ask_owner) to Kotel's store or a test double.
type TaskSink interface {
	ReadTask(includeTask bool) (string, error)
	Report(text, changes, tests string, files []string) error
	Ask(text string) error
	AskOwner(text string) error
}

// ToolOutcome is the result of executing one tool call.
type ToolOutcome struct {
	Output   string
	IsError  bool
	Terminal bool // true after report, ask or ask_owner
	Summary  string
}

// Toolbox holds workspace state and enforces read-only and path policies.
type Toolbox struct {
	Workspace      string
	ReadOnly       bool
	FullAccess     bool
	MessengerOnly  bool
	ExtraReadRoots []string
	Sink           TaskSink
	StepTimeout    time.Duration

	readFiles map[string]bool
}

// NewToolbox creates a Toolbox scoped to workspace.
func NewToolbox(workspace string, readOnly, fullAccess, messengerOnly bool, sink TaskSink, stepTimeout time.Duration) *Toolbox {
	if stepTimeout <= 0 {
		stepTimeout = 120 * time.Second
	}
	return &Toolbox{
		Workspace:     workspace,
		ReadOnly:      readOnly,
		FullAccess:    fullAccess,
		MessengerOnly: messengerOnly,
		Sink:          sink,
		StepTimeout:   stepTimeout,
		readFiles:     map[string]bool{},
	}
}

// IsMutating reports whether toolName can modify files or run external side effects.
func IsMutating(toolName string) bool {
	switch toolName {
	case "edit_file", "write_file", "run_command":
		return true
	default:
		return false
	}
}

// Definitions returns the deterministic, sorted tool list for this toolbox.
// Order is fixed so OpenAI prompt prefix KV-caching stays warm across turns.
func (t *Toolbox) Definitions() []ToolDef {
	var defs []ToolDef
	if t.Sink != nil {
		defs = append(defs,
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "read_task",
					Description: "Read your Kotel task brief, project folder and any owner notes. Call this first.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"include_task":{"type":"boolean","description":"Also return the original task text on a resumed run"}},"additionalProperties":false}`),
				},
			},
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "report",
					Description: "Finish the task and send the final report (at most 8 short lines). Ends this run.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"Concise report of what was done and verified"},"changes":{"type":"string","description":"Commit, branch or summary of changed files"},"tests":{"type":"string","description":"Tests or checks run and their outcome"},"files":{"type":"array","items":{"type":"string"},"description":"Relevant project-relative file paths"}},"required":["text"],"additionalProperties":false}`),
				},
			},
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "ask",
					Description: "Ask the coordinator a question you cannot resolve yourself. Ends this run.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"The question"}},"required":["text"],"additionalProperties":false}`),
				},
			},
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "ask_owner",
					Description: "Ask the owner directly when blocked. Ends this run.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"The question for the owner"}},"required":["text"],"additionalProperties":false}`),
				},
			},
		)
	}
	if t.MessengerOnly {
		return defs
	}
	defs = append(defs,
		ToolDef{
			Type: "function",
			Function: ToolFunctionDef{
				Name:        "list_files",
				Description: "List files and directories inside the project folder.",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Relative directory path (empty for project root)"},"max_entries":{"type":"integer","description":"Maximum entries to return"}},"additionalProperties":false}`),
			},
		},
		ToolDef{
			Type: "function",
			Function: ToolFunctionDef{
				Name:        "grep",
				Description: "Search for a text or regex pattern across files in the project.",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"pattern":{"type":"string","description":"Regex or literal search pattern"},"path":{"type":"string","description":"Optional relative subdirectory or file"},"max_matches":{"type":"integer","description":"Maximum matching lines to return"}},"required":["pattern"],"additionalProperties":false}`),
			},
		},
		ToolDef{
			Type: "function",
			Function: ToolFunctionDef{
				Name:        "read_file",
				Description: "Read numbered lines from a project file. Always read before editing.",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Relative file path"},"start_line":{"type":"integer","description":"1-based start line"},"end_line":{"type":"integer","description":"1-based end line (inclusive)"}},"required":["path"],"additionalProperties":false}`),
			},
		},
	)
	if !t.ReadOnly {
		defs = append(defs,
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "edit_file",
					Description: "Replace an exact unique text block in a file you have already read.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Relative file path"},"target":{"type":"string","description":"Exact existing text to replace (must appear once)"},"replacement":{"type":"string","description":"Replacement text"}},"required":["path","target","replacement"],"additionalProperties":false}`),
				},
			},
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "write_file",
					Description: "Create or overwrite a file in the project.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Relative file path"},"content":{"type":"string","description":"Full file contents"}},"required":["path","content"],"additionalProperties":false}`),
				},
			},
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "run_command",
					Description: "Run a shell command in the project folder (e.g. build, tests, git diff).",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string","description":"Shell command to execute"},"timeout_seconds":{"type":"integer","description":"Optional timeout in seconds"}},"required":["command"],"additionalProperties":false}`),
				},
			},
		)
	}
	return defs
}

// KnownToolMap returns a lookup set of tool names permitted for this toolbox.
func (t *Toolbox) KnownToolMap() map[string]bool {
	defs := t.Definitions()
	m := make(map[string]bool, len(defs))
	for _, d := range defs {
		m[d.Function.Name] = true
	}
	return m
}

// Execute runs one validated tool call while enforcing read-only and workspace rules.
func (t *Toolbox) Execute(ctx context.Context, tc ToolCall) ToolOutcome {
	name := tc.Function.Name
	if t.ReadOnly && IsMutating(name) {
		return ToolOutcome{
			Output:  fmt.Sprintf("permission denied: tool %q is disabled for read-only agents", name),
			IsError: true,
		}
	}
	if t.MessengerOnly && !isKotelOp(name) {
		return ToolOutcome{
			Output:  fmt.Sprintf("permission denied: tool %q is unavailable in messenger-only profile", name),
			IsError: true,
		}
	}
	switch name {
	case "read_task":
		return t.execReadTask(tc.Function.Arguments)
	case "report":
		return t.execReport(tc.Function.Arguments)
	case "ask":
		return t.execAsk(tc.Function.Arguments, false)
	case "ask_owner":
		return t.execAsk(tc.Function.Arguments, true)
	case "list_files":
		return t.execListFiles(tc.Function.Arguments)
	case "grep":
		return t.execGrep(tc.Function.Arguments)
	case "read_file":
		return t.execReadFile(tc.Function.Arguments)
	case "edit_file":
		return t.execEditFile(tc.Function.Arguments)
	case "write_file":
		return t.execWriteFile(tc.Function.Arguments)
	case "run_command":
		return t.execRunCommand(ctx, tc.Function.Arguments)
	default:
		return ToolOutcome{Output: fmt.Sprintf("unknown tool %q", name), IsError: true}
	}
}

func isKotelOp(name string) bool {
	switch name {
	case "read_task", "report", "ask", "ask_owner":
		return true
	default:
		return false
	}
}

func (t *Toolbox) resolvePath(rel string) (string, error) {
	if strings.TrimSpace(t.Workspace) == "" {
		return "", errors.New("workspace folder is not set")
	}
	root, err := filepath.Abs(t.Workspace)
	if err != nil {
		return "", err
	}
	cleaned := strings.TrimSpace(rel)
	var target string
	if cleaned == "" || cleaned == "." {
		target = root
	} else if filepath.IsAbs(cleaned) {
		target = filepath.Clean(cleaned)
	} else {
		target = filepath.Clean(filepath.Join(root, cleaned))
	}
	if !t.FullAccess {
		relCheck, err := filepath.Rel(root, target)
		if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("path %q escapes workspace", rel)
		}
	}
	return target, nil
}

// resolveReadPath allows reading files inside Workspace or any explicitly
// permitted read-only root (such as discovered ~/.agents/skills directories).
func (t *Toolbox) resolveReadPath(rel string) (string, error) {
	if target, err := t.resolvePath(rel); err == nil {
		return target, nil
	}
	cleaned := strings.TrimSpace(rel)
	if cleaned == "" || !filepath.IsAbs(cleaned) {
		return t.resolvePath(rel)
	}
	target := filepath.Clean(cleaned)
	for _, extra := range t.ExtraReadRoots {
		extra = strings.TrimSpace(extra)
		if extra == "" {
			continue
		}
		absExtra, err := filepath.Abs(extra)
		if err != nil {
			continue
		}
		relCheck, err := filepath.Rel(absExtra, target)
		if err == nil && relCheck != ".." && !strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			return target, nil
		}
	}
	return "", fmt.Errorf("path %q escapes workspace", rel)
}

func (t *Toolbox) execReadTask(raw string) ToolOutcome {
	if t.Sink == nil {
		return ToolOutcome{Output: "task sink unavailable", IsError: true}
	}
	var in struct {
		IncludeTask bool `json:"include_task"`
	}
	_ = json.Unmarshal([]byte(raw), &in)
	out, err := t.Sink.ReadTask(in.IncludeTask)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	return ToolOutcome{Output: out, Summary: "read_task"}
}

func (t *Toolbox) execReport(raw string) ToolOutcome {
	if t.Sink == nil {
		return ToolOutcome{Output: "task sink unavailable", IsError: true}
	}
	var in struct {
		Text    string   `json:"text"`
		Changes string   `json:"changes"`
		Tests   string   `json:"tests"`
		Files   []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return ToolOutcome{Output: "invalid report arguments: " + err.Error(), IsError: true}
	}
	if strings.TrimSpace(in.Text) == "" {
		return ToolOutcome{Output: "report text is required", IsError: true}
	}
	if err := t.Sink.Report(in.Text, in.Changes, in.Tests, in.Files); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	return ToolOutcome{Output: `{"ok":true}`, Terminal: true, Summary: "report"}
}

func (t *Toolbox) execAsk(raw string, owner bool) ToolOutcome {
	if t.Sink == nil {
		return ToolOutcome{Output: "task sink unavailable", IsError: true}
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Text) == "" {
		return ToolOutcome{Output: "question text is required", IsError: true}
	}
	var err error
	if owner {
		err = t.Sink.AskOwner(in.Text)
	} else {
		err = t.Sink.Ask(in.Text)
	}
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	return ToolOutcome{Output: `{"ok":true}`, Terminal: true, Summary: "ask"}
}

func (t *Toolbox) execListFiles(raw string) ToolOutcome {
	var in struct {
		Path       string `json:"path"`
		MaxEntries int    `json:"max_entries"`
	}
	_ = json.Unmarshal([]byte(raw), &in)
	target, err := t.resolveReadPath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	limit := in.MaxEntries
	if limit <= 0 || limit > maxListEntries {
		limit = maxListEntries
	}
	var entries []string
	truncated := false
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if p == target {
			return nil
		}
		name := d.Name()
		if d.IsDir() && (name == ".git" || name == "node_modules" || name == "Library") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(target, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			rel += "/"
		}
		if len(entries) >= limit {
			truncated = true
			return fs.SkipAll
		}
		entries = append(entries, rel)
		return nil
	})
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	sort.Strings(entries)
	out := strings.Join(entries, "\n")
	if truncated {
		out += fmt.Sprintf("\n... (truncated at %d entries; pass a narrower path)", limit)
	}
	if out == "" {
		out = "(empty directory)"
	}
	return ToolOutcome{Output: out, Summary: fmt.Sprintf("list_files %s", in.Path)}
}

func (t *Toolbox) execGrep(raw string) ToolOutcome {
	var in struct {
		Pattern    string `json:"pattern"`
		Path       string `json:"path"`
		MaxMatches int    `json:"max_matches"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Pattern) == "" {
		return ToolOutcome{Output: "pattern is required", IsError: true}
	}
	re, err := regexp.Compile(in.Pattern)
	if err != nil {
		return ToolOutcome{Output: "invalid regex: " + err.Error(), IsError: true}
	}
	target, err := t.resolveReadPath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	limit := in.MaxMatches
	if limit <= 0 || limit > maxGrepMatches {
		limit = maxGrepMatches
	}
	root, _ := filepath.Abs(t.Workspace)
	var matches []string
	truncated := false

	_ = filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "Library" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 2<<20 {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 32<<10), 512<<10)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := sc.Text()
			if re.MatchString(line) {
				if len(line) > 240 {
					line = line[:240] + "..."
				}
				matches = append(matches, fmt.Sprintf("%s:%d: %s", rel, lineNo, line))
				if len(matches) >= limit {
					truncated = true
					return fs.SkipAll
				}
			}
		}
		return nil
	})

	if len(matches) == 0 {
		return ToolOutcome{Output: "(no matches)", Summary: "grep " + in.Pattern}
	}
	out := strings.Join(matches, "\n")
	if truncated {
		out += fmt.Sprintf("\n... (truncated at %d matches)", limit)
	}
	return ToolOutcome{Output: out, Summary: "grep " + in.Pattern}
}

func (t *Toolbox) execReadFile(raw string) ToolOutcome {
	var in struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Path) == "" {
		return ToolOutcome{Output: "path is required", IsError: true}
	}
	target, err := t.resolveReadPath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	lines := strings.Split(string(data), "\n")
	total := len(lines)
	start := in.StartLine
	if start < 1 {
		start = 1
	}
	end := in.EndLine
	if end < start {
		end = start + defaultReadLines - 1
	}
	if end-start+1 > maxReadLines {
		end = start + maxReadLines - 1
	}
	if start > total {
		return ToolOutcome{Output: fmt.Sprintf("file has only %d lines", total), IsError: true}
	}
	if end > total {
		end = total
	}
	t.readFiles[target] = true

	var b strings.Builder
	fmt.Fprintf(&b, "Showing lines %d-%d of %d (%s):\n", start, end, total, filepath.ToSlash(in.Path))
	for i := start; i <= end; i++ {
		fmt.Fprintf(&b, "%d: %s\n", i, lines[i-1])
	}
	return ToolOutcome{Output: b.String(), Summary: fmt.Sprintf("read_file %s (%d-%d)", in.Path, start, end)}
}

func (t *Toolbox) execEditFile(raw string) ToolOutcome {
	var in struct {
		Path        string  `json:"path"`
		Target      string  `json:"target"`
		Replacement *string `json:"replacement"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Path) == "" || in.Target == "" || in.Replacement == nil {
		return ToolOutcome{Output: "path, non-empty target and replacement are required", IsError: true}
	}
	target, err := t.resolvePath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	if !t.readFiles[target] {
		return ToolOutcome{
			Output:  fmt.Sprintf("read %q with read_file before editing it", in.Path),
			IsError: true,
		}
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	content := string(data)
	count := strings.Count(content, in.Target)
	if count == 0 {
		return ToolOutcome{
			Output:  fmt.Sprintf("target text not found in %q; re-read the relevant lines with read_file and copy exact text", in.Path),
			IsError: true,
		}
	}
	if count > 1 {
		return ToolOutcome{
			Output:  fmt.Sprintf("target text matched %d times in %q; include more surrounding lines to make it unique", count, in.Path),
			IsError: true,
		}
	}
	updated := strings.Replace(content, in.Target, *in.Replacement, 1)
	if err := os.WriteFile(target, []byte(updated), 0o644); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	return ToolOutcome{Output: fmt.Sprintf("updated %s", filepath.ToSlash(in.Path)), Summary: "edit_file " + in.Path}
}

func (t *Toolbox) execWriteFile(raw string) ToolOutcome {
	var in struct {
		Path    string  `json:"path"`
		Content *string `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Path) == "" || in.Content == nil {
		return ToolOutcome{Output: "path and content are required", IsError: true}
	}
	target, err := t.resolvePath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	if err := os.WriteFile(target, []byte(*in.Content), 0o644); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	t.readFiles[target] = true
	return ToolOutcome{Output: fmt.Sprintf("wrote %d bytes to %s", len(*in.Content), filepath.ToSlash(in.Path)), Summary: "write_file " + in.Path}
}

func (t *Toolbox) execRunCommand(ctx context.Context, raw string) ToolOutcome {
	var in struct {
		Command        string `json:"command"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Command) == "" {
		return ToolOutcome{Output: "command is required", IsError: true}
	}
	timeout := t.StepTimeout
	// A tool request may shorten the agent's command timeout, never extend it.
	if in.TimeoutSeconds > 0 && int64(in.TimeoutSeconds) <= int64(timeout/time.Second) {
		timeout = time.Duration(in.TimeoutSeconds) * time.Second
	}
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", "/c", in.Command)
	} else {
		cmd = exec.Command("/bin/sh", "-c", in.Command)
	}
	cmd.Dir = t.Workspace
	var buf commandOutput
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	waitErr := platform.RunChildGroup(cmdCtx, cmd)
	out := buf.String()
	if cmdCtx.Err() != nil {
		return ToolOutcome{
			Output:  fmt.Sprintf("command stopped (%v)\n%s", cmdCtx.Err(), out),
			IsError: true,
			Summary: in.Command,
		}
	}
	if waitErr != nil {
		return ToolOutcome{
			Output:  fmt.Sprintf("command exited with error: %v\n%s", waitErr, out),
			IsError: true,
			Summary: in.Command,
		}
	}
	if strings.TrimSpace(out) == "" {
		out = "(exit 0, no output)"
	}
	return ToolOutcome{Output: out, Summary: in.Command}
}

// Keep both ends of diagnostics without retaining an unbounded build log.
// os/exec serializes writes when stdout and stderr have the same writer.
type commandOutput struct {
	head, tail []byte
	total      int
}

func (b *commandOutput) Write(p []byte) (int, error) {
	const half = maxCommandOutBytes / 2
	n := len(p)
	b.total += n
	first := min(half-len(b.head), n)
	b.head = append(b.head, p[:first]...)
	p = p[first:]
	if len(p) >= half {
		b.tail = append(b.tail[:0], p[len(p)-half:]...)
	} else {
		if drop := len(b.tail) + len(p) - half; drop > 0 {
			b.tail = b.tail[:copy(b.tail, b.tail[drop:])]
		}
		b.tail = append(b.tail, p...)
	}
	return n, nil
}

func (b *commandOutput) String() string {
	gap := ""
	if b.total > maxCommandOutBytes {
		gap = fmt.Sprintf("\n... (%d bytes truncated) ...\n", b.total-maxCommandOutBytes)
	}
	return string(b.head) + gap + string(b.tail)
}
