package localagent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/datasize"
	"github.com/kolotiloff/agent-messenger/internal/platform"
	"github.com/kolotiloff/agent-messenger/internal/reportfields"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

const incompleteCommandOutput = "Command output did not close after the shell exited. The result is unconfirmed."

const (
	defaultReadLines   = 250
	maxReadLines       = 600
	maxCommandOutBytes = 16 * 1024
	maxGrepMatches     = 80
	maxListEntries     = 200
)

// TaskSink connects the four Kotel worker operations (read_task, report, ask,
// ask_owner) to Kotel's store or a test double.
type TaskSink interface {
	ReadTask(includeTask bool) (string, error)
	Report(text, changes, tests string, files, images []string) error
	Ask(text string) error
	AskOwner(text string) error
}

// NativeAttachmentPrefix identifies a read-only owner input in a native task brief.
const NativeAttachmentPrefix = "kotel-attachment:"

type nativeAttachmentSink interface {
	ReadNativeTask() (string, []string, error)
	ReadNativeAttachment(ref string) ([]byte, error)
}

type taskNoteSink interface {
	CheckTaskNotes(tasknotes.Request) (tasknotes.Checkpoint, error)
	TaskNotesPending() bool
}

// TaskNotesTool is also used by the paired agent host to advertise a fixed
// operation without using a schema supplied by the project computer.
func TaskNotesTool() ToolDef {
	return ToolDef{Type: "function", Function: ToolFunctionDef{
		Name: tasknotes.Tool, Description: tasknotes.Description, Parameters: json.RawMessage(tasknotes.Schema),
	}}
}

func (t *Toolbox) projectChatPending(ctx context.Context) bool {
	chat, ok := t.Sink.(projectChatSink)
	return ok && chat.HasProjectChat() && adapters.ClaimProjectChatHint(ctx, chat.ProjectChat)
}

func (t *Toolbox) taskNotesPending() bool {
	sink, ok := t.Sink.(taskNoteSink)
	return ok && sink.TaskNotesPending()
}

type projectChatSink interface {
	HasProjectChat() bool
	ProjectChat(context.Context, json.RawMessage) (json.RawMessage, error)
}

// ProjectChatToolDef is the fixed worker room operation shared with native hosts.
func ProjectChatToolDef() ToolDef {
	return ToolDef{Type: "function", Function: ToolFunctionDef{
		Name: adapters.ProjectChatTool, Description: adapters.ProjectChatDescription, Parameters: json.RawMessage(adapters.ProjectChatSchema),
	}}
}

// ToolOutcome is the result of executing one tool call.
type ToolOutcome struct {
	image           *NativeImage
	Output          string
	IsError         bool
	Terminal        bool   // true after report, ask or ask_owner
	unchanged       bool   // A successful write found the requested bytes already on disk.
	fullRead        string // Complete local read for exact comparison with a visible write.
	reviewHint      string // Local review guidance for the latest saved code.
	invalidDraft    bool   // Rejected locally before a delivery attempt.
	reportText      string // Set only after the sink accepts a report.
	commandEvidence string // Prior bounded diagnostic used locally by command guards when Output is a preview.
	Summary         string
	Detail          string // Bounded activity metadata only, never tool output.
}

func (o ToolOutcome) commandTimedOut() bool {
	return strings.HasPrefix(o.Detail, "local:command_timeout:")
}

// There is no confirmed command result. Its effects may be partial.
func (o ToolOutcome) commandExitUnknown() bool {
	return o.IsError && o.Detail == "local:exec:-1"
}

// Timeouts, cancellation and unknown exits are not evidence of a
// command returning a failure code. Never infer it from output text.
func (o ToolOutcome) failedCommandExit() bool {
	if !o.IsError {
		return false
	}
	code, known := strings.CutPrefix(o.Detail, "local:exec:")
	exit, err := strconv.Atoi(code)
	return known && err == nil && exit > 0
}

// Toolbox holds workspace state and enforces read-only and path policies.
type Toolbox struct {
	workerChat     adapters.ProjectChatSession
	commandLimit   time.Duration // Zero inherits only the parent deadline.
	outputs        commandOutputStore
	Workspace      string
	ReadOnly       bool
	FullAccess     bool
	splitWorkspace bool
	nativeFiles    bool // Only the paired CLI exchanges typed MCP content.
	attachments    nativeAttachmentSink
	MessengerOnly  bool
	ExtraReadRoots []string
	Sink           TaskSink
	StepTimeout    time.Duration

	allowReportAnswer bool // Also offer a text-only report to coordinator workers.
	dataset           bool
	readFiles         map[string]bool
	savedDrafts       map[string]*reviewRead // Last bytes written by file tools, keyed by resolved path.
	reviewFiles       map[string]*reviewRead // Current evidence for each protected draft.
	requestedCalls    map[string]bool
	declarations      map[string][]string
	onProgress        func(string)
	steerPending      func() bool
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
		commandLimit:  stepTimeout,
		readFiles:     map[string]bool{},
	}
}

func commandEnvironment(platform string) string {
	if platform == "windows" {
		return `Run one Windows cmd.exe /c command line in the project folder. Use Windows syntax (dir, type, NUL). No Unix heredocs or PowerShell syntax. For multiline Python prefer command "python -B -" and put the entire script in stdin with real line breaks. Avoid nested shell quoting. For a short inline example use python -B -c "exec('for i in range(3):\n print(i)')". Keep the literal backslash-n in the command. For quick computations set timeout_seconds to 5, use finite loops and assert forward progress. Run the computation directly.`
	}
	return "Run a /bin/sh -c command in the project folder on " + platform + "."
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
					Description: "Read the Kotel task brief, project folder and latest owner notes when missing or when you need an update. If the brief is already provided, start working directly.",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"include_task":{"type":"boolean","description":"Also return the original task text on a resumed run"}},"additionalProperties":false}`),
				},
			},
		)
		if _, ok := t.Sink.(taskNoteSink); ok && !t.MessengerOnly {
			defs = append(defs, TaskNotesTool())
		}
		if chat, ok := t.Sink.(projectChatSink); ok && chat.HasProjectChat() {
			defs = append(defs, ProjectChatToolDef())
		}
		reportDescription := "Finish the task and send the final report (at most 8 short lines). Ends this run."
		if t.allowReportAnswer {
			defs = append(defs, ToolDef{Type: "function", Function: ToolFunctionDef{
				Name:        "report_answer",
				Description: "Finish with only the exact requested answer. No other lines or fields. For files, tests or attachments use report instead.",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"Only the requested result, in the requested format."}},"required":["text"],"additionalProperties":false}`),
			}})
			reportDescription = "Deliver a summary with files, checks, changes or attachments. For answer-only requests use report_answer instead."
		}
		defs = append(defs,
			ToolDef{
				Type: "function",
				Function: ToolFunctionDef{
					Name:        "report",
					Description: reportDescription,
					Parameters:  json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"text":{"type":"string","description":"Complete answer in the requested format. For result-only requests, omit optional commentary and check summaries."},"changes":{"type":"string","maxLength":%d,"description":"One line with commit, branch or summary of changed files."},"tests":{"type":"string","maxLength":%d,"description":"Optional one-line verification summary for changes. Omit for answer-only requests."},"files":{"type":"array","maxItems":%d,"items":{"type":"string","maxLength":%d},"description":"Only the most relevant project-relative paths. Omit this optional list for large changes."},"images":{"type":"array","maxItems":4,"items":{"type":"string"},"description":"Attach PNG, JPEG, GIF or WebP here using project-relative paths, up to %s each. No separate shell command is needed."}},"required":["text"],"additionalProperties":false}`, reportfields.MaxText, reportfields.MaxText, reportfields.MaxFiles, reportfields.MaxPath, datasize.MB(reportfields.MaxImageBytes))),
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
				Description: "Search project text files for a regex. Use path and include to narrow large searches. Choose literal for exact text. Skips generated directories, binary files and files over " + datasize.MB(maxGrepFileBytes) + ".",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"pattern":{"type":"string","description":"Regex or literal search pattern"},"path":{"type":"string","description":"Optional relative subdirectory or file"},"include":{"type":"string","description":"Optional filename glob, e.g. *.cs"},"literal":{"type":"boolean","description":"Treat pattern as literal text"},"max_matches":{"type":"integer","description":"Maximum matching lines to return"}},"required":["pattern"],"additionalProperties":false}`),
			},
		},
		ToolDef{
			Type: "function",
			Function: ToolFunctionDef{
				Name:        "read_file",
				Description: "Read numbered lines from a project file. Omit start_line and end_line unless you need a specific range. Always read before editing.",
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
					Description: commandEnvironment(runtime.GOOS),
					Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string","description":"Shell command to execute"},"stdin":{"type":"string","description":"Optional literal text sent to standard input, then EOF. For multiline Python use command python -B - and supply the script here."},"timeout_seconds":{"type":"integer","minimum":0,"description":"Optional timeout in seconds. Omit to use the task policy. For long builds and tests allow enough time up front."}},"required":["command"],"additionalProperties":false}`),
				},
			},
		)
	}
	if t.dataset {
		// Dataset inputs are named in the exercise. No shell, discovery
		// or project edits are needed to submit a JSON file.
		filtered := defs[:0]
		for _, d := range defs {
			switch d.Function.Name {
			case "read_file":
				d.Function.Description = "Read a supplied file if the exercise asks for it."
			case "write_file":
				d.Function.Description = "Submit your solution. Set path to answer.json and content to a JSON string containing the requested object."
			default:
				continue
			}
			filtered = append(filtered, d)
		}
		return filtered
	}
	if t.splitWorkspace && !t.FullAccess {
		defs = slices.DeleteFunc(defs, func(d ToolDef) bool { return d.Function.Name == "run_command" })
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
	if t.splitWorkspace && !t.FullAccess && name == "run_command" {
		return ToolOutcome{IsError: true, Output: "Shell access is disabled on the project computer."}
	}
	if t.dataset {
		var args struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
		path := filepath.Clean(strings.TrimSpace(args.Path))
		if !(name == "read_file" && (path == "grids.json" || path == "answer.json") || name == "write_file" && path == "answer.json") {
			return ToolOutcome{IsError: true, Output: "Only read_file for supplied grids.json or answer.json and write_file for answer.json are available."}
		}
	}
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
	case adapters.ProjectChatTool:
		if chat, ok := t.Sink.(projectChatSink); ok && chat.HasProjectChat() {
			data, err := t.workerChat.Call(ctx, json.RawMessage(tc.Function.Arguments), chat.ProjectChat)
			if err != nil {
				return ToolOutcome{IsError: true, Output: err.Error()}
			}
			var query struct{ Action string }
			if json.Unmarshal([]byte(tc.Function.Arguments), &query) == nil && query.Action == "images" {
				var reply struct {
					Images []NativeImage `json:"images"`
				}
				if err := json.Unmarshal(data, &reply); err != nil {
					return ToolOutcome{IsError: true, Output: "Invalid chat attachment result."}
				}
				switch len(reply.Images) {
				case 1:
					if !reply.Images[0].Valid() {
						return ToolOutcome{IsError: true, Output: "Invalid chat image."}
					}
					return ToolOutcome{image: &reply.Images[0]}
				case 0:
				default:
					return ToolOutcome{Output: "Choose an attachment with index, starting at 1."}
				}
			}
			return ToolOutcome{Output: string(data)}
		}
		return ToolOutcome{IsError: true, Output: "Project chat is unavailable for this run"}
	case "read_task":
		return t.execReadTask(tc.Function.Arguments)
	case tasknotes.Tool:
		sink, ok := t.Sink.(taskNoteSink)
		if !ok {
			return ToolOutcome{Output: "task notes unavailable", IsError: true}
		}
		req, err := tasknotes.Parse([]byte(tc.Function.Arguments))
		if err != nil {
			return ToolOutcome{Output: err.Error(), IsError: true}
		}
		notes, err := sink.CheckTaskNotes(req)
		if err != nil {
			return ToolOutcome{Output: err.Error(), IsError: true}
		}
		out, _ := json.Marshal(notes)
		return ToolOutcome{Output: string(out), Summary: tasknotes.Tool}
	case "report_answer":
		if !t.allowReportAnswer {
			return ToolOutcome{IsError: true, Output: "report_answer is unavailable"}
		}
		// Reject extra fields before delivery. Never silently discard attachments or checks.
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &fields); err != nil || len(fields) != 1 || fields["text"] == nil {
			return ToolOutcome{IsError: true, invalidDraft: true, Output: "report_answer accepts only text. Use report for files, tests, changes or attachments."}
		}
		fallthrough
	case "report":
		return t.execReport(tc.Function.Arguments)
	case "ask":
		return t.execAsk(tc.Function.Arguments, false)
	case "ask_owner":
		return t.execAsk(tc.Function.Arguments, true)
	case "list_files", "grep":
		return t.scan(ctx, name, tc.Function.Arguments)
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
	case "read_task", tasknotes.Tool, adapters.ProjectChatTool, "report", "report_answer", "ask", "ask_owner":
		return true
	default:
		return false
	}
}

func (t *Toolbox) resolvePath(rel string) (string, error) {
	cleaned := strings.TrimSpace(rel)
	if strings.HasPrefix(cleaned, commandOutputPrefix) {
		return "", errors.New("command output references may only be opened with read_file")
	}
	if t.attachments != nil && strings.HasPrefix(cleaned, NativeAttachmentPrefix) {
		return "", errors.New("owner attachment references may only be opened with read_file")
	}
	if strings.TrimSpace(t.Workspace) == "" {
		return "", errors.New("workspace folder is not set")
	}
	root, err := filepath.Abs(t.Workspace)
	if err != nil {
		return "", err
	}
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
		if t.splitWorkspace {
			for part := target; part != root; part = filepath.Dir(part) {
				info, err := os.Lstat(part)
				if os.IsNotExist(err) {
					continue
				}
				if err != nil || info.Mode()&os.ModeSymlink != 0 || filepath.Dir(part) == part {
					return "", fmt.Errorf("cannot verify workspace path %q", rel)
				}
			}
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
		return ToolOutcome{Output: "task sink unavailable", IsError: true, invalidDraft: true}
	}
	var in struct {
		Text    string   `json:"text"`
		Changes string   `json:"changes"`
		Tests   string   `json:"tests"`
		Files   []string `json:"files"`
		Images  []string `json:"images"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return ToolOutcome{Output: "invalid report arguments: " + err.Error(), IsError: true, invalidDraft: true}
	}
	if strings.TrimSpace(in.Text) == "" {
		return ToolOutcome{Output: "report text is required", IsError: true, invalidDraft: true}
	}
	if t.MessengerOnly && len(in.Images) > 0 {
		return ToolOutcome{Output: "file attachments are unavailable in messenger-only tasks", IsError: true, invalidDraft: true}
	}
	// A malformed draft can be corrected without a delivery attempt.
	if _, err := reportfields.Compose(in.Text, in.Changes, in.Tests, in.Files); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true, invalidDraft: true}
	}
	if err := t.Sink.Report(in.Text, in.Changes, in.Tests, in.Files, in.Images); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	return ToolOutcome{Output: `{"ok":true}`, Terminal: true, Summary: "report", reportText: strings.TrimSpace(in.Text)}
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

type readFileInput struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

func (t *Toolbox) execReadFile(raw string) ToolOutcome {
	var in readFileInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Path) == "" {
		return ToolOutcome{Output: "path is required", IsError: true}
	}
	if strings.HasPrefix(in.Path, commandOutputPrefix) {
		return t.outputs.read(in)
	}
	if t.attachments != nil && strings.HasPrefix(in.Path, NativeAttachmentPrefix) {
		return t.readAttachment(in)
	}
	target, err := t.resolveReadPath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	var data []byte
	if t.nativeFiles {
		var im *NativeImage
		data, im, err = readNativeFile(target)
		if im != nil {
			return ToolOutcome{image: im, Summary: "read_file " + in.Path}
		}
	} else {
		data, err = os.ReadFile(target)
	}
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	return t.readFileLines(in, target, data)
}

func (t *Toolbox) readAttachment(in readFileInput) ToolOutcome {
	data, err := t.attachments.ReadNativeAttachment(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	if isNativeImage(in.Path, data) {
		im, err := nativePreview(data)
		if err != nil {
			return ToolOutcome{Output: err.Error(), IsError: true}
		}
		return ToolOutcome{image: im, Summary: "read_file " + in.Path}
	}
	if utf8.Valid(data) && bytes.IndexFunc(data, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\r' && r != '\n' || r == 0x7f
	}) < 0 {
		return t.readFileLines(in, "", data)
	}
	// Each complete row contains 76 base64 characters. Joining the rows
	// in order recovers the original bytes, including across page boundaries.
	var encoded []byte
	for row := range slices.Chunk(data, 57) {
		encoded = base64.StdEncoding.AppendEncode(encoded, row)
		encoded = append(encoded, '\n')
	}
	out := t.readFileLines(in, "", encoded)
	if !out.IsError {
		out.Output = fmt.Sprintf("Binary attachment (%d bytes, base64).\n", len(data)) + out.Output
	}
	return out
}

// An empty target denotes a virtual attachment. Only a workspace file read
// can grant editing permission or update evidence about a project draft.
func (t *Toolbox) readFileLines(in readFileInput, target string, data []byte) ToolOutcome {
	content := string(data)
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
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
	if target != "" {
		t.readFiles[target] = true
		if prior, draft := t.reviewFiles[target]; draft {
			// A range refreshes evidence for targeted edits only. Keep an earlier
			// full read valid only while the whole file is still identical.
			current := fingerprint(data)
			current.full = start == 1 && end == total || prior != nil && prior.full && prior.digest == current.digest
			t.reviewFiles[target] = current
		}
		if len(t.requestedCalls) > 0 {
			t.rememberDeclarations(target, content)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Showing lines %d-%d of %d (%s):\n", start, end, total, filepath.ToSlash(in.Path))
	for i := start; i <= end; i++ {
		fmt.Fprintf(&b, "%d: %s\n", i, lines[i-1])
	}
	n := total
	var fullRead string
	if len(data) == 0 {
		n = 0
	} else if start > 1 || end < n {
		b.WriteString(partialReadFooter)
	} else if target != "" && len(content) > 512 && len(content) <= 64<<10 {
		fullRead = content
	}
	return ToolOutcome{fullRead: fullRead, Output: b.String(), Summary: fmt.Sprintf("read_file %s (%d-%d)", in.Path, start, end),
		Detail: fmt.Sprintf("local:read:%d:%d:%d", min(start, n), min(end, n), n)}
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
	if prior := t.reviewFiles[target]; prior != nil && (int64(len(data)) != prior.size || sha256.Sum256(data) != prior.digest) {
		return ToolOutcome{IsError: true, Output: "No change made. The draft changed. Re-read the relevant lines with read_file before editing and preserve other edits."}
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
	if in.Target == *in.Replacement {
		return ToolOutcome{IsError: true, Output: "No change made. The replacement is identical to the target. Check the requested change and read the relevant lines before retrying."}
	}
	updated := strings.Replace(content, in.Target, *in.Replacement, 1)
	saved := []byte(updated)
	if err := os.WriteFile(target, saved, 0o644); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	t.rememberDraft(target, saved)
	return ToolOutcome{Output: fmt.Sprintf("updated %s", filepath.ToSlash(in.Path)) + t.reviewDeclarations(target, updated), reviewHint: editReview(in.Path, updated), Summary: "edit_file " + in.Path, Detail: fmt.Sprintf("local:edit:%d:%d", len(data), len(updated))}
}

type writeFileInput struct {
	Path    string  `json:"path"`
	Content *string `json:"content"`
}

type reviewRead struct {
	size   int64
	digest [sha256.Size]byte
	full   bool // Whole-file replacement requires a full read during review.
}

func fingerprint(data []byte) *reviewRead {
	return &reviewRead{size: int64(len(data)), digest: sha256.Sum256(data)}
}

func (t *Toolbox) rememberDraft(target string, data []byte) {
	if t.savedDrafts == nil {
		return
	}
	current := fingerprint(data)
	t.savedDrafts[target] = current
	if _, protected := t.reviewFiles[target]; protected {
		t.reviewFiles[target] = current
	}
}

// changedDrafts gives the reviewer a place to start when the saved bytes
// have changed. This is a bounded observation, never permission to edit.
// Only compare small, regular files inside the workspace, even in full access.
func (t *Toolbox) changedDrafts() []string {
	const maxDrafts = 64
	if len(t.reviewFiles) < 2 || len(t.reviewFiles) > maxDrafts {
		return nil
	}
	workspace, err := filepath.Abs(t.Workspace)
	if err != nil {
		return nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil
	}
	defer root.Close()
	var changed []string
	for path, prior := range t.reviewFiles {
		if prior == nil || prior.size > 16<<10 {
			continue
		}
		rel, err := filepath.Rel(workspace, path)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		info, err := root.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.Size() == prior.size {
			f, err := root.Open(rel)
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(f, prior.size+1))
			f.Close()
			if err != nil || sha256.Sum256(data) == prior.digest {
				continue
			}
		}
		changed = append(changed, strconv.Quote(filepath.ToSlash(rel)))
	}
	slices.Sort(changed)
	return changed
}

// Check both the proposed content and the last full review read in one
// bounded pass. File size and modification time alone cannot detect an
// intervening edit. A no-op needs no permission to overwrite the draft.
func checkWrite(path, content string, prior *reviewRead) (unchanged, current bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, false
	}
	size := info.Size()
	if size != int64(len(content)) && (prior == nil || size != prior.size) {
		return false, false
	}
	f, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil || int64(len(data)) != size {
		return false, false
	}
	if string(data) == content {
		return true, false
	}
	return false, prior != nil && size == prior.size && sha256.Sum256(data) == prior.digest
}

func (t *Toolbox) execWriteFile(raw string) ToolOutcome {
	var in writeFileInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Path) == "" || in.Content == nil {
		return ToolOutcome{Output: "path and content are required", IsError: true}
	}
	target, err := t.resolvePath(in.Path)
	if err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	if !t.dataset {
		prior, draft := t.reviewFiles[target]
		unchanged, current := checkWrite(target, *in.Content, prior)
		if unchanged {
			t.readFiles[target] = true
			t.rememberDeclarations(target, *in.Content)
			return ToolOutcome{unchanged: true, Output: fmt.Sprintf("%s is unchanged. The requested content is already present. Use the previous checks or address any failures.", filepath.ToSlash(in.Path)), Summary: "write_file " + in.Path}
		}
		if draft && (prior == nil || !prior.full || !current) {
			if prior != nil && !current {
				return ToolOutcome{IsError: true, Output: "No change made. The draft changed or is unavailable. Re-read it with read_file before replacing it and preserve other edits."}
			}
			return ToolOutcome{IsError: true, Output: "No change made. Keep the saved draft unless you found a concrete error. Use edit_file for the smallest correction. Before replacing the whole file, read it in full with read_file."}
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	saved := []byte(*in.Content)
	if err := os.WriteFile(target, saved, 0o644); err != nil {
		return ToolOutcome{Output: err.Error(), IsError: true}
	}
	t.rememberDraft(target, saved)
	// The next turn can already discard a working draft before the first
	// proposed answer. Require the same evidence as during final review.
	if t.savedDrafts != nil {
		if t.reviewFiles == nil {
			t.reviewFiles = make(map[string]*reviewRead)
		}
		t.reviewFiles[target] = t.savedDrafts[target]
	}
	t.readFiles[target] = true
	return ToolOutcome{Output: fmt.Sprintf("wrote %d bytes to %s", len(*in.Content), filepath.ToSlash(in.Path)) + t.reviewDeclarations(target, *in.Content), reviewHint: editReview(in.Path, *in.Content), Summary: "write_file " + in.Path, Detail: fmt.Sprintf("local:write:%d", len(*in.Content))}
}

type commandInput struct {
	Command        string `json:"command"`
	Stdin          string `json:"stdin"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// A zero timeout inherits the task policy. Reject an excessive request
// before starting the process instead of silently running a shorter job.
func (t *Toolbox) commandTimeout(seconds int) (time.Duration, error) {
	if seconds == 0 {
		return t.commandLimit, nil
	}
	if seconds < 0 || int64(seconds) > int64((1<<63-1)/time.Second) {
		return 0, errors.New("invalid timeout_seconds")
	}
	requested := time.Duration(seconds) * time.Second
	if t.commandLimit > 0 && requested > t.commandLimit {
		return 0, fmt.Errorf("timeout_seconds exceeds the configured limit of %g seconds. Command was not started.", t.commandLimit.Seconds())
	}
	return requested, nil
}

// A file/revision diff can launch a GUI and wait for a human even with
// closed stdin. Bound these calls independently of the long build budget.
const cmShell = `(?i)(?:^|[\n;&|(]|\bdo[ \t]+)[ \t]*(?:"[^"\r\n]*[/\\]cm(?:\.exe)?"|'[^'\r\n]*[/\\]cm(?:\.exe)?'|(?:[^\s;&|()]*[/\\])?cm(?:\.exe)?)[\t ]+`

// Match argv-style calls in scripts as well as direct shell commands.
// The command may run an inline script or read it from standard input.
const cmArgv = `(?i)subprocess\.(?:run|call|check_call|check_output|Popen)\s*\(\s*[\[(]\s*["'](?:[^"'\r\n]*[/\\])?cm(?:\.exe)?["']\s*,\s*["']`

var pythonStdin = regexp.MustCompile(`(?i)(?:^|[\n;&|])\s*(?:[^\s;&|]*/)?(?:python(?:\d+(?:\.\d+)?)?|py)(?:\.exe)?(?:[ \t]+-[A-Za-z]+)*[ \t]+-(?:\s|$)`)

var interactiveDiff = regexp.MustCompile(cmShell + `diff(?:[\s;&|)]|$)|` + cmArgv + `diff["']`)

// Operations seen blocking in unattended project workspaces. Keep the
// existing long budget for explicit requests and unrelated builds.
const cmOperation = "(?:log|find|update|undo)"

var unattendedCM = regexp.MustCompile(cmShell + cmOperation + `(?:[\s;&|)]|$)|` + cmArgv + cmOperation + `["']`)

func (in commandInput) workspaceTimeout(timeout time.Duration, paired bool) time.Duration {
	timeout = in.interactiveTimeout(timeout)
	if paired && in.TimeoutSeconds == 0 && timeout == NativeCommandLimit &&
		in.matchesCommand(unattendedCM) {
		return 5 * time.Minute
	}
	return timeout
}

func (in commandInput) matchesCommand(pattern *regexp.Regexp) bool {
	return pattern.MatchString(in.Command) || (in.Stdin != "" && pythonStdin.MatchString(in.Command) && pattern.MatchString(in.Stdin))
}

func (in commandInput) interactiveTimeout(timeout time.Duration) time.Duration {
	if in.TimeoutSeconds == 0 && (timeout == 0 || timeout > time.Minute) && in.matchesCommand(interactiveDiff) {
		return time.Minute
	}
	return timeout
}

func (t *Toolbox) execRunCommand(ctx context.Context, raw string) ToolOutcome {
	var in commandInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Command) == "" {
		return ToolOutcome{Output: "command is required", IsError: true}
	}
	timeout, err := t.commandTimeout(in.TimeoutSeconds)
	if err != nil {
		return ToolOutcome{IsError: true, Output: err.Error()}
	}
	timeout = in.workspaceTimeout(timeout, t.splitWorkspace)
	cmdCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		cmdCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := shellCommand(in.Command)
	if in.Stdin != "" {
		cmd.Stdin = strings.NewReader(in.Stdin)
	}
	cmd.Dir = t.Workspace
	if t.splitWorkspace {
		cmd.Env = slices.DeleteFunc(cmd.Environ(), func(e string) bool { return strings.HasPrefix(strings.ToUpper(e), "KOTEL_MODEL_PROXY_") })
	}
	buf := t.outputs.capture()
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	var waitErr error
	if t.splitWorkspace && t.onProgress != nil {
		start := time.Now()
		done := make(chan error, 1)
		go func() { done <- platform.RunChildGroup(cmdCtx, cmd) }()
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
	wait:
		for {
			select {
			case waitErr = <-done:
				break wait
			case <-tick.C:
				t.onProgress(fmt.Sprintf("local:running:%d", int(time.Since(start).Seconds())))
			}
		}
	} else {
		waitErr = platform.RunChildGroup(cmdCtx, cmd)
	}
	result := ToolOutcome{Summary: in.Command, Detail: "local:exec:0"}
	var status string
	switch {
	case errors.Is(cmdCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil:
		result.Detail = fmt.Sprintf("local:command_timeout:%d", timeout/time.Second)
		status = fmt.Sprintf("Command timed out after %s. Check for partial effects first. Inspect loop bounds and actual input size. Reduce the work or change the method, not just the timeout. Output may be partial.\n", timeout)
		if in.matchesCommand(interactiveDiff) {
			status += "cm diff can open an interactive window. Inspect the base revision with cm cat and compare files with a non-interactive tool. Do not repeat this command.\n"
		}
	case cmdCtx.Err() != nil:
		result.Detail = "local:stopped"
		status = fmt.Sprintf("command stopped (%v)\n", cmdCtx.Err())
	case errors.Is(waitErr, exec.ErrWaitDelay):
		result.Detail = "local:exec:-1"
		status = incompleteCommandOutput + " Verify partial effects before continuing.\n"
	case waitErr != nil:
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		result.Detail = fmt.Sprintf("local:exec:%d", code)
		status = fmt.Sprintf("command exited with error: %v\n", waitErr)
	}
	result.IsError = status != ""
	result.Output = status + t.outputs.finish(&buf)
	if buf.previewed() {
		result.commandEvidence = status + buf.diagnostic()
	}
	if !result.IsError && strings.TrimSpace(result.Output) == "" {
		result.Output = "(exit 0, no output)"
	}
	return result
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
