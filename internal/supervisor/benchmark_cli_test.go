//go:build unix

package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/control"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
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
IFS= read -r input || :
printf '%s' "$input" > input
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
	for _, judge := range []bool{false, true} {
		private := in
		private.BenchmarkID = "hle-full~2500~fixture"
		private.Prompt = "private data"
		private.Judge = judge
		if !judge {
			private.Image = "question.png"
		}
		if got := s.executeCloudBenchmarkTrial(context.Background(), private); got.Err != nil {
			t.Fatal(got.Err)
		}
		raw, e := os.ReadFile(filepath.Join(in.Workspace, "argv"))
		body, err := os.ReadFile(filepath.Join(in.Workspace, "input"))
		argv := string(raw)
		if e != nil || err != nil || strings.Contains(argv, private.Prompt) || string(body) != private.Prompt || strings.Contains(argv, "--image=") == judge || strings.Contains(argv, "read-only") != judge || strings.Contains(argv, "features.shell_tool=false") != judge {
			t.Fatal("incorrect private solver or judge invocation", e, err)
		}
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
printf '%s' '{"answer":"g"}' >answer.json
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
	if e = store.SaveLocalEndpoint(localagent.EndpointConfig{ID: "fixture", Name: "Local fixture", Model: "fixture", ReasoningLevels: "low,medium,high", BaseURL: endpoint.URL}); e != nil {
		t.Fatal(e)
	}
	eps, e := store.LocalEndpointStates()
	if e != nil || len(eps) != 1 || eps[0].ID != "fixture" || eps[0].BaseURL != "" {
		t.Fatal(eps, e)
	}
	var ids []string
	luna := map[string]string{}
	for _, p := range s.discoverBenchmarkParticipants() {
		if p.Provider == "codex" {
			if p.Choice == nil || p.Choice.Name != "gpt-6-luna" || p.Choice.Additional != (p.Choice.Level != "high") {
				t.Fatalf("unexpected model option: %+v", p)
			}
			luna[p.Choice.Level] = p.ID
			if p.Choice.Additional {
				continue
			}
		}
		if p.Provider == "codex" || p.Local && p.Effort == "High" && p.Harness == "" {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	payload, _ := json.Marshal(benchmarks.StartRunRequest{ParticipantIDs: ids, TaskLimit: 1, BenchmarkIDs: []string{"crux"}})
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
	if luna["high"] == "" || luna["low"] == "" || luna["medium"] == "" {
		t.Fatal("missing effort settings", luna)
	}
	pair, _ := json.Marshal(benchmarks.StartRunRequest{ParticipantIDs: []string{luna["low"], luna["high"]}, TaskLimit: 1, BenchmarkIDs: []string{"crux"}, SaveProfile: true})
	if _, e = s.BenchmarksStart(pair); e != nil {
		t.Fatal(e)
	}
	s.benchRunner.Wait()
	runs, e = s.benchStore.ListRuns(1, true)
	if e != nil || len(runs) != 1 || len(runs[0].Trials) != 2 || len(runs[0].Scores["crux"]) != 2 {
		t.Fatal("missing comparison", runs, e)
	}
	for _, level := range []string{"low", "high"} {
		if runs[0].Scores["crux"][luna[level]] != 100 {
			t.Fatal("missing score for", level)
		}
	}
	profiles, e := s.benchStore.ListProfiles()
	if e != nil || len(profiles) != 1 || strings.Join(profiles[0].Participants, ",") != luna["low"]+","+luna["high"] {
		t.Fatal("profile lost levels", profiles, e)
	}
	agents, e := store.ComputerAgents()
	if e != nil || len(agents) != 1 || strings.Join(agents[0].Models, ",") != "gpt-6-luna[effort=high]" {
		t.Fatal("benchmark changed the configured selections")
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

// The detached owner survives closing a view. Only the explicit desktop
// command should stop the supervisor and its private control listener.
func TestDesktopQuitAcknowledgesAndStopsListener(t *testing.T) {
	h := newTaskHarness(t, "report", AdapterLauncher{AllowTasks: true})
	defer h.cancel()
	r, err := control.Call(h.root, control.Request{Cmd: "benchmarks-progress"})
	if err != nil || !r.OK || string(r.Overview) != `{"active":null}` {
		t.Fatal(err, string(r.Overview))
	}
	if _, err := os.Stat(filepath.Join(h.root, "benchmarks.sqlite")); !os.IsNotExist(err) {
		t.Fatal("idle probe created the benchmark database", err)
	}
	r, err = control.Call(h.root, control.Request{Cmd: "desktop-quit"})
	if err != nil || !r.OK {
		t.Fatal(err, r.Error)
	}
	select {
	case err = <-h.errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("client still running")
	}
	if socketAccepts(h.root) {
		t.Fatal("listener still active")
	}
}

func TestBenchmarkProgressAfterWindowLeaves(t *testing.T) {
	root := t.TempDir()
	store, err := benchmarks.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	finish := make(chan struct{})
	runner := benchmarks.NewRunner(store, root, func(ctx context.Context, in benchmarks.TrialInput) benchmarks.TrialOutput {
		select {
		case <-ctx.Done():
			return benchmarks.TrialOutput{Err: ctx.Err()}
		case <-finish:
		}
		return benchmarks.TrialOutput{Reply: "no artifact"}
	})
	s := &Supervisor{benchStore: store, benchRunner: runner}
	defer s.closeBenchmarks()
	run, err := runner.Start(benchmarks.StartRunRequest{Participants: []benchmarks.Participant{{ID: "a"}}, TaskLimit: 1, BenchmarkIDs: []string{"crux"}})
	if err != nil {
		t.Fatal(err)
	}
	progress := s.activeBenchmark()
	if progress == nil || progress.RunID != run.ID || progress.TotalTrials != 1 {
		t.Fatal(progress)
	}
	progress.DoneTrials = 15
	if s.activeBenchmark().DoneTrials != 0 {
		t.Fatal("reader mutated runner state")
	}
	close(finish)
	runner.Wait()
	if s.activeBenchmark() != nil {
		t.Fatal("completed runner remained active")
	}
	result, ok, err := store.GetRun(run.ID)
	if !ok || err != nil || result.Status != "completed" || len(result.Trials) != 1 || result.Trials[0].Status != "failed" {
		t.Fatal(result, ok, err)
	}
}
