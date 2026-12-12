package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

type storeTaskSink struct {
	store   *core.Store
	run     string
	receipt string
}

func (s *storeTaskSink) ReadTask(includeTask bool) (string, error) {
	brief, err := s.store.ReadTask(s.run, s.receipt, includeTask)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(brief)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *storeTaskSink) Report(text, changes, tests string, files []string) error {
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
	return s.store.RecordDispositionImages(s.run, s.receipt, core.DispositionReport, encoded, nil)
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
	var resume, fullAccess, ownerChat, messengerOnly, readOnly, allowTextCalls, benchmark bool
	var effort string

	fs.StringVar(&dbPath, "db", "", "path to Kotel SQLite database")
	fs.StringVar(&machineDBPath, "machine-db", "", "optional machine-level Kotel SQLite database for local snapshots")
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
	var taskStore *core.Store

	if dbPath != "" && runID != "" {
		store, err := core.OpenTaskRunStore(ctx, dbPath, runID)
		if err != nil {
			return err
		}
		defer store.Close()
		taskStore = store

		sink = &storeTaskSink{store: store, run: runID, receipt: receipt}
		taskID, folder, err := store.TaskRunMeta(runID)
		if err == nil {
			if workspace == "" {
				workspace = folder
			}
			if storedSnap, ok, err := store.TaskLocalSnapshot(taskID); err == nil && ok {
				snap = storedSnap
			} else if machineDBPath != "" && machineDBPath != dbPath {
				if mStore, mErr := core.Open(machineDBPath); mErr == nil {
					if mSnap, ok, sErr := mStore.TaskLocalSnapshot(taskID); sErr == nil && ok {
						snap = mSnap
					}
					_ = mStore.Close()
				}
			}
			// Enforce live AutoLoadBlocked and pick up live managed BaseURL if reloaded.
			if snap.Endpoint.ID != "" {
				checkStore := store
				var closeCheck func()
				if machineDBPath != "" && machineDBPath != dbPath {
					if mStore, mErr := core.Open(machineDBPath); mErr == nil {
						checkStore = mStore
						closeCheck = func() { _ = mStore.Close() }
					}
				}
				if liveEP, ok, lErr := checkStore.LocalEndpoint(snap.Endpoint.ID); lErr == nil && ok {
					if liveEP.AutoLoadBlocked {
						if closeCheck != nil {
							closeCheck()
						}
						return fmt.Errorf("локальная модель %q выгружена для освобождения VRAM (автозагрузка приостановлена)", liveEP.Name)
					}
					if liveEP.BaseURL != "" {
						snap.Endpoint.BaseURL = liveEP.BaseURL
					}
				}
				if closeCheck != nil {
					closeCheck()
				}
			}
		}
		if sessionID == "" {
			sessionID = "local-" + runID
		}
		journalPath = filepath.Join(filepath.Dir(dbPath), "local-sessions", sessionID+".jsonl")
	}

	if endpointURL == "" {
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
	enc := json.NewEncoder(os.Stdout)
	res, err := localagent.Run(ctx, localagent.RunOptions{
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
		Emit: func(ev localagent.Event) {
			if ev.Telemetry != nil && taskStore != nil {
				_ = taskStore.NoteTaskTelemetry(runID, ev.Telemetry)
			}
			_ = enc.Encode(ev)
		},
	})
	if err != nil {
		return fmt.Errorf("local-worker failed (%s): %w", res.Failure, err)
	}
	return nil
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
