package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/datasize"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"github.com/kolotiloff/agent-messenger/internal/supervisor"
	"github.com/kolotiloff/agent-messenger/internal/tasknotes"
)

type storeTaskSink struct {
	workerRoot string
	store      *core.Store
	run        string
	receipt    string
	// Populated when the native brief is built, before its tool server starts.
	nativeFiles map[string][]byte
}

func (s *storeTaskSink) HasProjectChat() bool { return s.workerRoot != "" }

func (s *storeTaskSink) ProjectChat(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	return control.CallProjectWorkerChat(ctx, s.workerRoot, s.run, s.receipt, args)
}

func (s *storeTaskSink) SteerPending() bool {
	pending, err := s.store.SteerPending(s.run)
	return err == nil && pending
}
func (s *storeTaskSink) ClaimSteerNote() (string, string, error) {
	return s.store.ClaimSteerNote(s.run)
}
func (s *storeTaskSink) ConfirmSteerNote(id string) error { return s.store.ConfirmSteerNote(s.run, id) }

func (s *storeTaskSink) CheckTaskNotes(req tasknotes.Request) (tasknotes.Checkpoint, error) {
	return s.store.CheckTaskNotes(s.run, s.receipt, req)
}

func (s *storeTaskSink) TaskNotesPending() bool {
	return s.store.TaskNotesPending(s.run)
}

func (s *storeTaskSink) ReadTask(includeTask bool) (string, error) {
	brief, err := s.store.ReadTask(s.run, s.receipt, includeTask)
	if err != nil {
		return "", err
	}
	return encodeLocalTaskBrief(brief)
}

func (s *storeTaskSink) ReadNativeTask() (string, []string, error) {
	brief, err := s.store.ReadTask(s.run, s.receipt, true)
	if err != nil {
		return "", nil, err
	}
	raw, err := encodeLocalTaskBrief(brief)
	if err != nil {
		return "", nil, err
	}
	prefix := fmt.Sprintf("%s%d/", localagent.NativeAttachmentPrefix, brief.Run)
	files := make(map[string][]byte, len(brief.Attachments))
	var refs []string
	for _, file := range brief.Attachments {
		ref := prefix + file.Path
		if file.Dir {
			ref += "/"
		} else {
			files[ref] = file.Data
		}
		refs = append(refs, ref)
	}
	s.nativeFiles = files
	return raw, refs, nil
}

func (s *storeTaskSink) ReadNativeAttachment(ref string) ([]byte, error) {
	if err := s.store.CheckTaskReceipt(s.run, s.receipt); err != nil {
		return nil, err
	}
	data, ok := s.nativeFiles[ref]
	if !ok {
		return nil, errors.New("attachment is not a listed file for this run")
	}
	return bytes.Clone(data), nil
}

// Keep binary input out of the task JSON and the agent transcript.
func (s *storeTaskSink) ReadGenerationInput() (string, [][]byte, error) {
	brief, err := s.store.ReadTask(s.run, s.receipt, true)
	if err != nil {
		return "", nil, err
	}
	var photos [][]byte
	for _, file := range brief.CurrentAttachments {
		if file.Dir {
			return "", nil, errors.New("Выберите фотографии вместо папки")
		}
		photos = append(photos, file.Data)
	}
	raw, err := encodeLocalTaskBrief(brief)
	return raw, photos, err
}

// This JSON is model input. Keep operators like <= and && readable
// inside the brief, including when a worker refreshes it with read_task.
func encodeLocalTaskBrief(brief core.TaskBrief) (string, error) {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(brief); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func (s *storeTaskSink) Report(text, changes, tests string, files, images []string) error {
	parts := core.ReportParts{
		Text:    strings.TrimSpace(text),
		Changes: strings.TrimSpace(changes),
		Tests:   strings.TrimSpace(tests),
		Files:   files,
	}
	encoded, err := parts.Compose()
	if err != nil {
		return err
	}
	var attachments []core.TaskImageFile
	if len(images) > 0 {
		folder, err := s.store.RunImageFolder(s.run)
		if err != nil {
			return err
		}
		attachments, err = reportImages(folder, images)
		if err != nil {
			return err
		}
	}
	return s.store.RecordDispositionImages(s.run, s.receipt, core.DispositionReport, encoded, attachments)
}

// Only explicit attachments go through the project-confined preview reader.
// A report's ordinary file references must never cause a file upload.
func reportImages(folder string, paths []string) ([]core.TaskImageFile, error) {
	if len(paths) > core.MaxTaskImages {
		return nil, fmt.Errorf("at most %d report images", core.MaxTaskImages)
	}
	var out []core.TaskImageFile
	for i, path := range paths {
		if !filepath.IsLocal(path) {
			return nil, fmt.Errorf("image %d requires a project-relative path", i+1)
		}
		v, err := supervisor.ReadTaskFileForProject(context.Background(), folder, folder, false, path, "preview")
		if err != nil || v.Format != "image" {
			return nil, fmt.Errorf("image %d must be a readable project image up to %s", i+1, datasize.MB(core.MaxTaskImage))
		}
		out = append(out, core.TaskImageFile{Name: v.Name, Data: v.Data})
	}
	return out, nil
}

func (s *storeTaskSink) Ask(text string) error {
	return s.store.RecordDispositionImages(s.run, s.receipt, core.DispositionAsk, strings.TrimSpace(text), nil)
}

func (s *storeTaskSink) AskOwner(text string) error {
	return s.store.RecordDispositionImages(s.run, s.receipt, core.DispositionAskOwner, strings.TrimSpace(text), nil)
}

func runLocalWorker(args []string) error {
	fs := flag.NewFlagSet("local-worker", flag.ContinueOnError)
	var dbPath, machineDBPath, runID, receipt, sessionID, modelOverride string
	var endpointURL, apiKey, workspace, promptText, engine string
	waitSession := fs.Bool("wait-session", false, "wait for supervisor session acknowledgement on stdin")
	var resume, fullAccess, ownerChat, messengerOnly, readOnly, allowTextCalls, benchmark bool
	var effort string
	var workerRoot string

	fs.StringVar(&dbPath, "db", "", "path to Kotel SQLite database")
	fs.StringVar(&machineDBPath, "machine-db", "", "optional machine-level Kotel SQLite database for local snapshots")
	fs.StringVar(&workerRoot, "worker-root", "", "Kotel data directory for project chat")
	fs.StringVar(&runID, "run", "", "task run ID")
	fs.StringVar(&receipt, "receipt", "", "task run receipt")
	fs.StringVar(&sessionID, "session", "", "session ID")
	fs.StringVar(&modelOverride, "model", "", "model override")
	fs.StringVar(&endpointURL, "endpoint-url", "", "direct OpenAI-compatible base URL (for standalone tests)")
	fs.StringVar(&apiKey, "api-key", "", "optional Bearer API key")
	fs.StringVar(&engine, "engine", "", "inference engine label (llama.cpp, qwen4_fast, strata, ollama, custom)")
	fs.StringVar(&workspace, "workspace", "", "project folder override")
	fs.StringVar(&promptText, "prompt", "", "initial user prompt (for standalone tests)")
	fs.StringVar(&effort, "effort", "", "reasoning effort override (low, medium, high)")
	fs.BoolVar(&resume, "resume", false, "resume existing session")
	fs.BoolVar(&fullAccess, "full-access", false, "allow access outside workspace")
	fs.BoolVar(&ownerChat, "owner-chat", false, "direct owner chat mode")
	fs.BoolVar(&messengerOnly, "messenger-only", false, "Kotel tools only")
	fs.BoolVar(&readOnly, "read-only", false, "strict read-only mode")
	fs.BoolVar(&allowTextCalls, "allow-text-tool-calls", false, "allow opt-in <tool_call> text parsing")
	fs.BoolVar(&benchmark, "benchmark", false, "run endpoint speed and tool-calling benchmark and print JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var snap localagent.TaskSnapshot
	var sink localagent.TaskSink
	var journalPath string

	if dbPath != "" && runID != "" {
		store, cfg, err := core.OpenLocalTaskRun(ctx, dbPath, runID)
		if err != nil {
			return err
		}
		defer store.Close()

		snap = cfg.Snapshot
		dust := localagent.IsDustModel(snap.EffectiveModel())
		sink = &storeTaskSink{store: store, run: runID, receipt: receipt, workerRoot: workerRoot}
		if !dust && !strings.HasPrefix(snap.Agent.ID, "team-project-") && snap.Endpoint.Engine != "codex" && !benchmark && !messengerOnly && (snap.Agent.Harness == "" || snap.Agent.Harness == "kotel") {
			if err := store.EnableLocalSteer(runID, receipt); err != nil {
				return err
			}
		}
		if workspace == "" {
			workspace = cfg.Folder
		}
		if sessionID == "" {
			sessionID = "local-" + runID
		}
		journalPath = filepath.Join(filepath.Dir(dbPath), "local-sessions", sessionID+".jsonl")
	}

	if endpointURL == "" && sink == nil {
		endpointURL = strings.TrimSpace(os.Getenv("KOTEL_LOCAL_ENDPOINT_URL"))
	}
	if endpointURL != "" {
		snap.Endpoint.BaseURL = endpointURL
	}
	if snap.Endpoint.BaseURL == "" {
		if peer, remoteEP, ok := localagent.ParseNetworkEndpointID(snap.Endpoint.ID); ok {
			if proxyURL := strings.TrimRight(strings.TrimSpace(os.Getenv("KOTEL_MODEL_PROXY_URL")), "/"); proxyURL != "" {
				snap.Endpoint.BaseURL = proxyURL + "/proxy/" + peer + "/" + remoteEP
				if proxyTok := strings.TrimSpace(os.Getenv("KOTEL_MODEL_PROXY_TOKEN")); proxyTok != "" {
					snap.Endpoint.APIKey = proxyTok
				}
			}
		}
	}
	if apiKey != "" {
		snap.Endpoint.APIKey = apiKey
	}
	if engine != "" {
		snap.Endpoint.Engine = engine
	}
	if modelOverride != "" {
		effort = applyLocalWorkerModelOverride(&snap, modelOverride, effort)
	}
	if readOnly {
		snap.Agent.ReadOnly = true
	}
	if effort != "" {
		snap.Agent.Effort = effort
	}
	if allowTextCalls {
		snap.Endpoint.AllowTextToolCalls = true
	}
	if benchmark {
		if snap.Endpoint.BaseURL == "" {
			return errors.New("local-worker --benchmark requires --endpoint-url")
		}
		res := localagent.BenchmarkEndpoint(ctx, snap.Endpoint, nil)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		if !res.OK {
			return fmt.Errorf("benchmark failed: %s", res.Error)
		}
		return nil
	}
	if workspace == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspace = cwd
		}
	}
	if snap.Endpoint.BaseURL == "" {
		return errors.New("local-worker requires an endpoint URL (via task snapshot or --endpoint-url)")
	}
	if sessionID == "" {
		sessionID = "local-standalone"
	}

	if machineDBPath == "" {
		machineDBPath = dbPath
	}
	var wait func(context.Context) error
	if *waitSession {
		wait = func(ctx context.Context) error { return waitForSession(ctx, os.Stdin) }
	}
	enc := json.NewEncoder(os.Stdout)
	res, err := localagent.Run(ctx, localagent.RunOptions{
		WaitSession: wait,
		TeamRun:     supervisor.RunTeamAgent,
		HarnessRoot: filepath.Join(filepath.Dir(machineDBPath), "harnesses"),
		SessionID:   sessionID,
		Snapshot:    snap,
		Workspace:   workspace,
		FullAccess:  fullAccess,
		OwnerChat:   ownerChat,
		Messenger:   messengerOnly,
		InitialUser: promptText,
		JournalPath: journalPath,
		Sink:        sink,
		Emit:        func(ev localagent.Event) { _ = enc.Encode(ev) },
	})
	if err != nil {
		return fmt.Errorf("local-worker failed (%s): %w", res.Failure, err)
	}
	return nil
}

// Supervised workers must never access task tools before the run is bound.
func waitForSession(ctx context.Context, in io.Reader) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ready := make(chan bool, 1)
	go func() {
		var ack [1]byte
		_, err := io.ReadFull(in, ack[:])
		ready <- err == nil && ack[0] == 1
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case ok := <-ready:
		if !ok {
			return errors.New("Котёл не подтвердил запуск сессии")
		}
		return ctx.Err()
	}
}

// applyLocalWorkerModelOverride preserves the endpoint's real LLM model name
// when Kotel passes the local agent+effort selector (e.g. "la-xxx[effort=high]")
// via --model for a task run, while still allowing direct model overrides in
// standalone CLI invocations.
func applyLocalWorkerModelOverride(snap *localagent.TaskSnapshot, modelOverride, effort string) string {
	modelOverride = strings.TrimSpace(modelOverride)
	if modelOverride == "" || snap == nil {
		return effort
	}
	if snap.Agent.ID != "" {
		selAgent, selEffort := localagent.ParseAgentEffortSelector(modelOverride)
		if selAgent == snap.Agent.ID || strings.HasPrefix(modelOverride, "la-") {
			if selEffort != "" && effort == "" {
				return selEffort
			}
			return effort
		}
	}
	snap.Agent.Model = modelOverride
	if snap.Endpoint.Model == "" {
		snap.Endpoint.Model = modelOverride
	}
	return effort
}
