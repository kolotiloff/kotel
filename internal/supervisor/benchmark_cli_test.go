//go:build unix

package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestBenchmarkRegisteredCLIWithoutPath(t *testing.T) {
	isolateUser(t)
	root := t.TempDir()
	st, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Supervisor{root: root, store: st}
	cli := filepath.Join(root, "fixture CLI")
	script := `#!/bin/sh
printf '%s\n' "$@" > argv
echo '{"type":"thread.started","thread_id":"fixture"}'
echo '{"type":"item.completed","item":{"type":"agent_message","text":"reply"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":42,"cached_input_tokens":10,"output_tokens":3}}'
`
	if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err := st.SetComputerAgent("codex", cli, "", "worker"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	in := benchmarks.TrialInput{TrialID: "fixture", Workspace: t.TempDir(), Prompt: "work", Participant: benchmarks.Participant{Provider: "codex", Model: "gpt-6-luna[effort=high]"}}
	result := s.executeCloudBenchmarkTrial(context.Background(), in)
	if result.Err != nil || result.Reply != "reply" || result.InputTokens != 42 || result.CachedInputTokens != 10 || result.OutputTokens != 3 {
		t.Fatalf("%+v", result)
	}
	raw, err := os.ReadFile(filepath.Join(in.Workspace, "argv"))
	if err != nil {
		t.Fatal(err)
	}
	args := string(raw)
	if strings.Contains(args, "--full-auto") || strings.Contains(args, "[effort=") || !strings.Contains(args, "model=\"gpt-6-luna\"") || !strings.Contains(args, "model_reasoning_effort=\"high\"") || !strings.Contains(args, "--ephemeral") {
		t.Fatal(args)
	}
	if err := os.WriteFile(cli, []byte("#!/bin/sh\necho '{}'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := s.executeCloudBenchmarkTrial(context.Background(), in); got.Err == nil {
		t.Fatal("incomplete response accepted")
	}
	if err := os.Remove(cli); err != nil {
		t.Fatal(err)
	}
	if got := s.executeCloudBenchmarkTrial(context.Background(), in); got.Err == nil {
		t.Fatal("missing CLI accepted")
	}
}

func TestDesktopQuitStopsOwnedWorker(t *testing.T) {
	s := &Supervisor{}
	cmd := exec.Command("/bin/sleep", "30")
	if err := platform.SetNewGroup(cmd); err != nil {
		t.Fatal(err)
	}
	if err := platform.StartGroup(cmd); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	obs, err := platform.ReadObservation(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.desktopQuit.Store(true)
	start := time.Now()
	_, _, detached := s.waitWorker(ctx, obs, func() (int, error) { err := cmd.Wait(); return cmd.ProcessState.ExitCode(), err })
	if detached || time.Since(start) > 5*time.Second {
		t.Fatal("worker not observed exiting on quit")
	}
	if empty, e := platform.GroupEmpty(obs.PGID); !empty || e != nil {
		t.Fatal(empty, e)
	}
}

func TestMixedBenchmarkEndToEnd(t *testing.T) {
	isolateUser(t)
	root := t.TempDir()
	store, e := core.Open(filepath.Join(root, dbName))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	s := &Supervisor{root: root, store: store, launcher: AdapterLauncher{AllowTasks: true}}
	defer s.closeBenchmarks()
	cli := filepath.Join(root, "fixture-cli")
	script := `#!/bin/sh
printf '# Release Brief\n- first\n- second\n- third\nSTATUS: READY\n' >brief.md
echo '{"type":"item.completed","item":{"type":"agent_message","text":"written"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":3,"output_tokens":1}}'
`
	if e = os.WriteFile(cli, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	if e = store.SetComputerAgent("codex", cli, "", "worker"); e != nil {
		t.Fatal(e)
	}
	if e = store.SetAgentModels("codex", []string{"gpt-6-luna[effort=high]"}); e != nil {
		t.Fatal(e)
	}
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"no file"},"finish_reason":"stop"}]}`)
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer endpoint.Close()
	if e = store.SaveLocalEndpoint(localagent.EndpointConfig{ID: "fixture", Name: "Local fixture", Model: "fixture", BaseURL: endpoint.URL}); e != nil {
		t.Fatal(e)
	}
	eps, e := store.LocalEndpointStates()
	if e != nil || len(eps) != 1 || eps[0].ID != "fixture" || eps[0].BaseURL != "" {
		t.Fatal(eps, e)
	}
	var ids []string
	for _, p := range s.discoverBenchmarkParticipants() {
		if p.Provider == "codex" || p.Local && p.Effort == "High" && p.Harness == "" {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	payload, _ := json.Marshal(benchmarks.StartRunRequest{ParticipantIDs: ids, BenchmarkIDs: []string{"ifbench"}})
	if _, e = s.BenchmarksStart(payload); e != nil {
		t.Fatal(e)
	}
	s.benchRunner.Wait()
	runs, e := s.benchStore.ListRuns(1, true)
	if e != nil || len(runs) != 1 || len(runs[0].Trials) != 2 {
		t.Fatal(runs, e)
	}
	for _, trial := range runs[0].Trials {
		if trial.Provider == "codex" && trial.Status != "passed" || trial.Local && trial.Status != "failed" {
			t.Fatalf("%+v", trial)
		}
	}
	if e = os.Remove(cli); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BenchmarksStart(payload); e == nil {
		t.Fatal("stale cloud agent accepted")
	}
}

func TestDesktopQuitEscalatesOnlyForObservedGroup(t *testing.T) {
	s := &Supervisor{}
	ready := filepath.Join(t.TempDir(), "ready")
	cmd := exec.Command("/bin/sh", "-c", `trap '' TERM; echo ready >"$1"; exec /bin/sleep 25`, "fixture", ready)
	if err := platform.SetNewGroup(cmd); err != nil {
		t.Fatal(err)
	}
	if err := platform.StartGroup(cmd); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	for deadline := time.Now().Add(time.Second * 5); ; {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fixture startup")
		}
		time.Sleep(10 * time.Millisecond)
	}
	obs, err := platform.ReadObservation(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	mismatch := obs
	mismatch.StartToken += "changed"
	if platform.ForceOwnedGroup(mismatch) == nil {
		t.Fatal("accepted stale identity")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.desktopQuit.Store(true)
	old := taskGroupWait
	taskGroupWait = 250 * time.Millisecond
	defer func() { taskGroupWait = old }()
	_, _, detached := s.waitWorker(ctx, obs, func() (int, error) { err := cmd.Wait(); return cmd.ProcessState.ExitCode(), err })
	if detached {
		t.Fatal("lost worker")
	}
	if empty, e := platform.GroupEmpty(obs.PGID); !empty || e != nil {
		t.Fatal(empty, e)
	}
}
