package localagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

func TestExternalHarnessAdapters(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX node fixture")
	}
	for id, h := range HarnessPackages {
		t.Run(id, func(t *testing.T) {
			root := t.TempDir()
			pkg := filepath.Join(root, id, "1.2.3", "node_modules", h.Pkg)
			if err := os.MkdirAll(pkg, 0700); err != nil {
				t.Fatal(err)
			}
			write := func(path, body string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(pkg, "package.json"), fmt.Sprintf(`{"name":%q,"version":"1.2.3","bin":{%q:"tool.js"}}`, h.Pkg, h.Bin))
			write(filepath.Join(pkg, "tool.js"), "")
			write(filepath.Join(root, id, "current"), "1.2.4")
			if _, path := ResolveHarness(root, id, ""); path != "" {
				t.Fatal("silently used wrong version")
			}
			write(filepath.Join(root, "node"), `#!/bin/sh
set -eu
[ "${#OPENAI_API_KEY}" = 48 ] && [ -z "${UNRELATED_KEY:-}" ] || exit 2
input=$(/bin/cat)
case "$input" in *brief*) ;; *) exit 3;; esac
case "$1" in
 */opencode-ai/tool.js)
   case "$OPENCODE_CONFIG_CONTENT" in *127.0.0.1:*/v1*) ;; *) exit 4;; esac
   [ "$2" = run ] && [ "$6" = kotel/local-model ] || exit 5
   [ "$7" = --title ] && [ "$8" = Kotel ] || exit 8
   echo '{"type":"step_start"}'
   echo '{"type":"tool_use","part":{"tool":"read","state":{"status":"completed","output":"PRIVATE"}}}'
   echo '{"type":"step_finish","part":{"reason":"tool-calls"}}'
   echo '{"type":"step_start"}'
   echo '{"type":"text","part":{"text":"answer"}}'
   echo '{"type":"step_finish","part":{"tokens":{"input":4,"output":2}}}' ;;
 */pi-coding-agent/tool.js)
   [ "$PI_CODING_AGENT_DIR" = "$HOME" ] && [ -f "$HOME/models.json" ] || exit 11
   case "$(/bin/cat "$HOME/models.json")" in *127.0.0.1:*/v1*local-model*) ;; *) exit 12;; esac
   echo '{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"text","text":"answer"}],"usage":{"input":3,"cacheRead":1,"output":2}}}'
   echo '{"type":"agent_settled","aborted":false}' ;;
 */codex/tool.js)
   [ "$CODEX_HOME" = "$HOME" ] && [ "$2" = exec ] || exit 13
   case "$*" in *--ephemeral*--ignore-user-config*--json*local-model*127.0.0.1:*/v1*responses*) ;; *) exit 14;; esac
   echo '{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}'
   echo '{"type":"turn.completed","usage":{"input_tokens":4,"output_tokens":2}}' ;;
 */qwen-code/tool.js)
   [ "$2" = --safe-mode ] && [ "$3" = --approval-mode ] && [ "$4" = auto-edit ] || exit 9
   case " $* " in *" --prompt "*|*" -p "*|*" brief "*) exit 10;; esac
   [ "$OPENAI_MODEL" = local-model ] && [ "${OPENAI_BASE_URL#http://127.0.0.1:}" != "$OPENAI_BASE_URL" ] || exit 6
   echo '{"type":"result","subtype":"success","result":"answer","usage":{"input_tokens":4,"output_tokens":2}}' ;;
 *) exit 7 ;;
esac
`)
			t.Setenv("PATH", root)
			t.Setenv("UNRELATED_KEY", "do-not-forward")
			sink := &fakeSink{taskText: "brief"}
			opts := RunOptions{HarnessRoot: root, HarnessVersion: "1.2.3", Workspace: t.TempDir(), JournalPath: filepath.Join(root, "journal"), Sink: sink,
				Snapshot: TaskSnapshot{Endpoint: EndpointConfig{BaseURL: "http://localhost:7000/v1", Model: "local-model", APIKey: "fixture"}, Agent: AgentConfig{Harness: id}}}
			ctx := context.Background()
			if _, err := Run(ctx, opts); err == nil {
				t.Fatal("ran without full access")
			}
			opts.FullAccess = true
			opts.Snapshot.Agent.ReadOnly = true
			if _, err := Run(ctx, opts); err == nil {
				t.Fatal("ran in read-only mode")
			}
			opts.Snapshot.Agent.ReadOnly = false
			var progress []string
			opts.Emit = func(e Event) {
				if e.Type == "command_end" && e.Text != "failed" {
					j, err := OpenJournal(opts.JournalPath)
					if err != nil {
						t.Fatal(err)
					}
					msgs, pending, err := j.Load()
					if err != nil || pending != nil || len(msgs) != 2 || msgs[0].Content != "brief" || msgs[1].Content != "answer" {
						t.Fatal("external completion missing from journal")
					}
				}
				if e.Type == "command_progress" {
					progress = append(progress, e.Description)
				}
			}
			res, err := Run(ctx, opts)
			if id == "opencode" && strings.Join(progress, ",") != "local:harness:1:read" {
				t.Fatal(progress)
			}
			if err != nil || !res.Completed || res.FinalText != "answer" || sink.reported != "answer" || res.Usage.PromptTokens != 4 || res.Usage.CompletionTokens != 2 {
				t.Fatalf("%+v %v", res, err)
			}
			write(filepath.Join(root, "node"), "#!/missing/interpreter-for-test\n")
			broken := opts
			broken.JournalPath = filepath.Join(root, "broken-journal")
			var events []string
			broken.Emit = func(e Event) {
				switch e.Type {
				case "command_start", "failed":
					events = append(events, e.Type)
				case "command_end":
					events = append(events, e.Type+":"+e.Text)
				}
			}
			if _, err := Run(ctx, broken); err == nil || strings.Join(events, ",") != "command_start,command_end:failed,failed" {
				t.Fatalf("startup failure left the command open: %v, %v", events, err)
			}
			write(filepath.Join(root, "node"), "#!/bin/sh\nexec /bin/sleep 5\n")
			timeoutOpts := opts
			timeoutOpts.JournalPath = filepath.Join(root, "timeout-journal")
			deadline, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
			timed, err := Run(deadline, timeoutOpts)
			cancel()
			if !errors.Is(err, context.DeadlineExceeded) || timed.Failure != "cancelled" {
				t.Fatalf("deadline misreported: %+v %v", timed, err)
			}
			write(filepath.Join(root, "node"), "#!/bin/sh\nexit 1\n")
			if _, err := Run(ctx, opts); err == nil {
				t.Fatal("failed invocation reported success")
			}
			if r, err := Run(ctx, opts); err == nil || r.Failure != "uncertain_tool_outcome" {
				t.Fatalf("retried uncertain action: %+v %v", r, err)
			}
		})
	}
}

func TestExternalHarnessRejectsBadOutput(t *testing.T) {
	for _, s := range []string{`{"type":"result","is_error":true,"result":"bad"}`, `{"type":"error"}`, `{"type":"assistant","text":"partial"}`, "not json"} {
		if _, err := harnessOutput(strings.NewReader(s), "qwen-code"); err == nil {
			t.Fatal(s)
		}
	}
}

func TestHarnessNeedsFinalStep(t *testing.T) {
	for _, stream := range []string{
		"{\"type\":\"text\",\"part\":{\"text\":\"draft\"}}",
		"{\"type\":\"text\",\"part\":{\"text\":\"draft\"}}\n{\"type\":\"step_finish\",\"part\":{\"reason\":\"tool-calls\"}}",
	} {
		if _, err := harnessOutput(strings.NewReader(stream), "opencode"); err == nil {
			t.Fatal("incomplete answer accepted")
		}
	}
}

func TestNativeHarnessUsesMatchingArchiveWithoutLifecycleScripts(t *testing.T) {
	root := t.TempDir()
	put := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	pkg := filepath.Join(root, "node_modules", "opencode-ai")
	put(filepath.Join(pkg, "package.json"), `{"name":"opencode-ai","version":"1.19.6","bin":{"opencode":"bin/opencode.exe"}}`)
	put(filepath.Join(pkg, "bin", "opencode.exe"), "placeholder")
	native := NativeHarnessPackage()
	dir := filepath.Join(root, "node_modules", native)
	bin := filepath.Join(dir, "bin", "opencode")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	put(bin, "fixture")
	for _, version := range []string{"1.19.5", "1.19.6"} {
		put(filepath.Join(dir, "package.json"), fmt.Sprintf(`{"name":%q,"version":%q}`, native, version))
		v, path := InspectHarness(root, "opencode")
		if version != "1.19.6" {
			if v != "" || path != "" {
				t.Fatal("mismatched native archive accepted")
			}
			continue
		}
		if v != version || path != bin {
			t.Fatal(v, path)
		}
		if program := HarnessProgram("", "opencode", path); len(program) != 1 || program[0] != bin {
			t.Fatal(program)
		}
	}
}

func TestHarnessOnlyFinalStepAndBoundedInput(t *testing.T) {
	stream := `{"type":"text","part":{"text":"draft"}}
{"type":"step_finish","part":{"reason":"tool-calls","tokens":{"input":12,"output":3}}}
{"type":"step_start"}
{"type":"text","part":{"text":"fi"}}
{"type":"text","part":{"text":"nal"}}
{"type":"step_finish","part":{"reason":"stop","tokens":{"input":9,"output":4}}}
`
	answer, err := harnessOutput(strings.NewReader(stream), "opencode")
	if err != nil || answer.Text != "final" || answer.Steps != 2 || answer.Usage.PromptTokens != 21 || answer.Usage.CompletionTokens != 7 {
		t.Fatal(answer, err)
	}
	for _, tail := range []string{"{", strings.Repeat(strings.Repeat(" ", 32767)+"\n", 512)} {
		if _, err := harnessOutput(strings.NewReader(stream+tail), "opencode"); err == nil {
			t.Fatal("accepted corrupt or excessive output")
		}
	}
}

func TestHarnessCachedUsageAndStepCounts(t *testing.T) {
	streams := map[string]string{
		"opencode": `{"type":"step_finish","part":{"reason":"tool-calls","tokens":{"input":5,"output":2,"cache":{"read":4,"write":1}}}}
{"type":"step_start"}
{"type":"text","part":{"text":"final"}}
{"type":"step_finish","part":{"reason":"stop","tokens":{"input":6,"output":2,"cache":{"read":4}}}}`,
		"qwen-code": `{"type":"result","subtype":"success","result":"final","num_turns":2,"usage":{"input_tokens":20,"output_tokens":4,"cache_read_input_tokens":8}}`,
	}
	for id, body := range streams {
		answer, err := harnessOutput(strings.NewReader(body), id)
		if err != nil || answer.Steps != 2 || answer.Text != "final" || answer.Usage != (UsageMetrics{PromptTokens: 20, CompletionTokens: 4, CachedTokens: 8}) {
			t.Fatalf("%s: %+v, %v", id, answer, err)
		}
		for _, extra := range []string{body, "null", `{"type":"error"}`} {
			if _, err := harnessOutput(strings.NewReader(body+"\n"+extra), id); err == nil {
				t.Fatalf("%s accepted invalid events after completion", id)
			}
		}
	}
}

func TestHarnessProcessFailuresAreSpecificAndPrivate(t *testing.T) {
	for _, tc := range []struct {
		read, wait error
		want       string
	}{
		{nil, fmt.Errorf("private: %w", exec.ErrWaitDelay), "потоки вывода"},
		{errors.New("private event"), context.Canceled, "прочитать поток"},
		{nil, errors.New("private process"), "завершение программы"},
		{harnessProblem("ошибка формата"), exec.ErrWaitDelay, "ошибка формата"},
		{incompleteAnswer, nil, "прервался"},
	} {
		if got := harnessFailure(tc.read, tc.wait); !strings.Contains(got, tc.want) || strings.Contains(got, "private") {
			t.Errorf("expected %q in safe status, got %q", tc.want, got)
		}
	}
}

// Use the test binary as both a CLI and its helper so Windows exercises
// real inherited handles and the same job setup as a normal harness.
func TestHarnessExitWithOpenOutput(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHarnessExitWithOpenOutput$")
	switch os.Getenv("KOTEL_TEST_PIPE_ROLE") {
	case "holder":
		switch os.Getenv("KOTEL_TEST_HOLD") {
		case "brief":
			time.Sleep(100 * time.Millisecond)
			os.Exit(0)
		case "delayed":
			time.Sleep(2400 * time.Millisecond)
			os.Exit(0)
		case "invalid":
			time.Sleep(200 * time.Millisecond)
			fmt.Println(`{"type":"error"}`)
			os.Exit(0)
		case "cancel":
			if os.WriteFile("ready", nil, 0600) != nil {
				os.Exit(4)
			}
		}
		// Bound the helper even if the test process itself exits unexpectedly.
		for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); {
			if _, err := os.Stat("release"); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		os.Exit(0)
	case "cli":
		cmd.Env = append(os.Environ(), "KOTEL_TEST_PIPE_ROLE=holder")
		switch os.Getenv("KOTEL_TEST_PIPE_STREAM") {
		case "stdout":
			cmd.Stdout = os.Stdout
		case "stderr":
			cmd.Stderr = os.Stderr
		case "stdout, stderr":
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		default:
			os.Exit(3)
		}
		if err := cmd.Start(); err != nil {
			os.Exit(2)
		}
		fmt.Println(`{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}`)
		fmt.Println(`{"type":"turn.completed"}`)
		os.Exit(0)
	}
	for _, stream := range []string{"stdout", "stderr", "stdout, stderr"} {
		t.Run(stream, func(t *testing.T) {
			checkInheritedOutput(t, exe, stream, "timeout")
		})
	}
	for _, hold := range []string{"brief", "delayed", "invalid", "cancel"} {
		t.Run(hold, func(t *testing.T) {
			checkInheritedOutput(t, exe, "stdout, stderr", hold)
		})
	}
}

func TestHarnessChildDiagnostics(t *testing.T) {
	members := []platform.Member{{Name: "pwsh.exe"}, {Name: "PowerShell.EXE"}, {Name: "private-project.exe"}, {Name: "node.exe"}}
	if got := codexPackage.childRoles(members); got != "PowerShell, Node.js" {
		t.Fatal(got)
	}
	if got := piPackage.childRoles(members); got != "" {
		t.Fatal(got)
	}
	var l harnessLaunch
	if err := (codexAdapter{}).configure(&l); err != nil || (l.outputWait == codexWindowsOutputWait) != (runtime.GOOS == "windows") {
		t.Fatalf("wait %v, error %v", l.outputWait, err)
	}
}

func checkInheritedOutput(t *testing.T, exe, stream, hold string) {
	cmd := exec.Command(exe, "-test.run=^TestHarnessExitWithOpenOutput$")
	cmd.Dir = t.TempDir()
	cmd.Stderr = &harnessDiagnostics{}
	cmd.Env = append(os.Environ(), "KOTEL_TEST_PIPE_ROLE=cli", "KOTEL_TEST_PIPE_STREAM="+stream, "KOTEL_TEST_HOLD="+hold, "GORACE=atexit_sleep_ms=0")
	cmd.WaitDelay = codexWindowsOutputWait
	if hold == "timeout" {
		cmd.WaitDelay = 100 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if hold == "cancel" {
		ready := filepath.Join(cmd.Dir, "ready")
		cancelled := make(chan struct{})
		go func() {
			defer close(cancelled)
			for ctx.Err() == nil {
				if _, err := os.Stat(ready); err == nil {
					time.Sleep(300 * time.Millisecond)
					cancel()
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		}()
		defer func() { cancel(); <-cancelled }()
	}
	start := time.Now()
	answer, readErr, waitErr := runHarnessProcess(ctx, cmd, "codex-cli", nil)
	elapsed := time.Since(start)
	if err := os.WriteFile(filepath.Join(cmd.Dir, "release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	// Do not remove the fixture directory while the helper still uses it.
	deadline := time.Now().Add(10 * time.Second)
	if cmd.Process != nil {
		for {
			empty, err := platform.GroupEmpty(cmd.Process.Pid)
			if err != nil || time.Now().After(deadline) {
				t.Fatalf("helper did not exit: %v", err)
			}
			if empty {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	switch hold {
	case "brief", "delayed":
		if readErr != nil || waitErr != nil || answer.Text != "ok" || elapsed >= codexWindowsOutputWait {
			t.Fatalf("clean close %v: answer %q read %v wait %v", elapsed, answer.Text, readErr, waitErr)
		}
		return
	case "invalid":
		if readErr == nil {
			t.Fatal("late error ignored")
		}
		return
	case "cancel":
		if !errors.Is(waitErr, context.Canceled) || elapsed >= 5*time.Second {
			t.Fatalf("cancel took %v: %v", elapsed, waitErr)
		}
		return
	}
	want := outputTimeout + " (" + stream + "). Дочерний процесс ещё работает"
	if readErr != nil || answer.Text != "ok" || !errors.Is(waitErr, exec.ErrWaitDelay) || harnessFailure(readErr, waitErr) != want {
		t.Fatalf("answer %q read %v wait %v", answer.Text, readErr, waitErr)
	}
}

func TestHarnessFailuresAreSpecificAndPrivate(t *testing.T) {
	for stream, want := range map[string]string{
		`{"type":"error","error":{"name":"APIError","data":{"statusCode":400,"message":"private","responseBody":"private"}}}`: "HTTP 400",
		`{"type":"step_finish","part":{"reason":"length"}}`:                                                                   "лимит токенов",
		`{"type":"step_finish","part":{"reason":"stop"}}`:                                                                     "пустой ответ",
		`{"type":"tool_use","part":{"tool":"private","state":{"status":"error","error":"private"}}}`:                          "прервался",
		`private`: "формат ответа",
	} {
		_, err := readHarnessOutput(strings.NewReader(stream), "opencode", func(step int, action string, elapsed time.Duration, _ string, _ *int) {
			if step != 1 || action != "tool_error" {
				t.Fatalf("unexpected public action %d %s", step, action)
			}
		})
		if got := harnessFailure(err, nil); err == nil || !strings.Contains(got, want) || strings.Contains(got, "private") {
			t.Fatalf("%v: %s", err, got)
		}
	}
}

func TestExternalProgressPairsCallsAndFiltersPayloads(t *testing.T) {
	stream := `{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"text","text":"private"},{"type":"tool_use","id":"1","name":"read_file","input":{"path":"private"}},{"type":"tool_use","id":"2","name":"grep_search"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"3"},{"type":"tool_result","tool_use_id":"2","is_error":true,"content":"private"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"1"},{"type":"tool_result","tool_use_id":"1"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"4","name":"private"},{"type":"tool_use","id":"5","name":"tool_call","input":{"name":"write_file","arguments":{"content":"private"}}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"4"},{"type":"tool_result","tool_use_id":"5"}]}}
{"type":"result","subtype":"success","result":"answer","num_turns":3}`
	var events []string
	answer, err := readHarnessOutput(strings.NewReader(stream), "qwen-code", func(step int, action string, elapsed time.Duration, _ string, _ *int) {
		events = append(events, fmt.Sprintf("%d:%s", step, action))
	})
	if err != nil || answer.Text != "answer" || answer.Steps != 3 || strings.Join(events, ",") != "1:start,1:grep_error,1:read,2:start,2:tool,2:write,3:start" {
		t.Fatal(events, answer, err)
	}
}

func TestExternalContextAndProjectSkillBoundary(t *testing.T) {
	opts := RunOptions{Workspace: t.TempDir()}
	opts.Snapshot.Agent.Harness = "qwen-code"
	root := filepath.Join(opts.Workspace, ".agents", "skills")
	skill := filepath.Join(root, "proof")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: proof\ndescription: Find evidence\n---\nprivate body"), 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		hidden := t.TempDir()
		if err := os.WriteFile(filepath.Join(hidden, "SKILL.md"), []byte("---\nname: private\n---\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(hidden, filepath.Join(root, "linked")); err != nil {
			t.Fatal(err)
		}
	}
	prompt, err := externalPrompt(opts, []Message{{Role: "user", Content: "initial request"}, {Role: "assistant", Content: "previous answer"}}, "follow up")
	if err != nil || !strings.HasSuffix(prompt, "follow up") || strings.Count(prompt, "initial request") != 1 || !strings.Contains(prompt, "previous answer") || !strings.Contains(prompt, ".agents/skills/proof/SKILL.md") || strings.Contains(prompt, "private") || strings.Contains(prompt, opts.Workspace) {
		t.Fatal(prompt, err)
	}
	opts.Benchmark = true
	if first, err := externalPrompt(opts, nil, "first"); err != nil || first != "first" {
		t.Fatal(first, err)
	}
	opts.Snapshot.Agent.Harness = "opencode"
	opts.Snapshot.Endpoint.BaseURL = "http://localhost:7000/v1"
	bin := filepath.Join(opts.Workspace, NativeHarnessPackage(), "bin", "opencode")
	for _, bench := range []bool{false, true} {
		opts.Benchmark = bench
		home := t.TempDir()
		cmd, err := externalCommand(opts, "model", bin, home)
		if err != nil {
			t.Fatal(err)
		}
		rc, err := os.ReadFile(filepath.Join(home, "opencode", ".npmrc"))
		if err != nil || strings.TrimSpace(string(rc)) != "offline=true" || strings.Contains(strings.ToLower(strings.Join(cmd.Env, "\n")), "npm_config_offline") {
			t.Fatal("offline policy must be scoped to OpenCode bootstrap", err)
		}
		if strings.Contains(strings.Join(cmd.Env, "\n"), "OPENCODE_DISABLE_EXTERNAL_SKILLS=1") != bench {
			t.Fatalf("unexpected skill policy for benchmark=%v", bench)
		}
	}
}

func TestExternalDatasetSubmission(t *testing.T) {
	for harness, tool := range map[string]string{"opencode": "write", "qwen-code": "write_file", "pi": "write", "codex-cli": "apply_patch"} {
		opts := RunOptions{Workspace: t.TempDir(), Benchmark: true, BenchmarkAnswerFile: true, FullAccess: true}
		opts.Snapshot.Agent.Harness = harness
		prompt, err := externalPrompt(opts, nil, "exercise")
		if err != nil || !strings.Contains(prompt, "calling the "+tool+" tool to create answer.json") || strings.Contains(prompt, opts.Workspace) {
			t.Fatal(harness, prompt, err)
		}
		if !strings.Contains(prompt, "<exercise>\nexercise\n</exercise>") {
			t.Fatal(harness, prompt)
		}
		required := map[string][]string{
			"pi":        {"path set to answer.json", "content", "outer key"},
			"codex-cli": {"apply_patch to add the file answer.json", "outer key"},
			"qwen-code": {"file_path to the absolute path of answer.json", "Set content"},
			"opencode":  {"filePath", "content"},
		}
		for _, word := range required[harness] {
			if !strings.Contains(prompt, word) {
				t.Fatal(harness, word, prompt)
			}
		}
		for _, mode := range []string{"probe", "regular", "readOnly", "messenger"} {
			other := opts
			switch mode {
			case "probe":
				other.BenchmarkAnswerFile = false
			case "regular":
				other.Benchmark = false
			case "readOnly":
				other.Snapshot.Agent.ReadOnly = true
			case "messenger":
				other.Messenger = true
			}
			if prompt, err := externalPrompt(other, nil, "exercise"); err != nil || prompt != "exercise" {
				t.Fatal(harness, mode, prompt, err)
			}
		}
	}
}

func TestExternalBenchmarkToolScope(t *testing.T) {
	for id, version := range map[string]string{"qwen-code": "0.30.0", "opencode": "1.19.6"} {
		t.Run(id, func(t *testing.T) {
			root := t.TempDir()
			node, npm := PrivateNodePaths(root)
			for _, path := range []string{node, npm} {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("unused"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, mode := range []string{"dataset", "normal", "probe", "old", "restricted", "read-only", "messenger"} {
				opts := RunOptions{HarnessRoot: root, Workspace: t.TempDir(), HarnessVersion: version, FullAccess: true, Benchmark: true, BenchmarkAnswerFile: true}
				opts.Snapshot.Endpoint.BaseURL = "http://localhost:7000/v1"
				opts.Snapshot.Agent.Harness = id
				switch mode {
				case "normal":
					opts.Benchmark = false
				case "probe":
					opts.BenchmarkAnswerFile = false
				case "old":
					opts.HarnessVersion = "0.29.10"
				case "restricted":
					opts.FullAccess = false
				case "read-only":
					opts.Snapshot.Agent.ReadOnly = true
				case "messenger":
					opts.Messenger = true
				}
				cmd, err := externalCommand(opts, "model", filepath.Join(root, "fixture.js"), t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				compact := mode == "dataset"
				if id == "qwen-code" {
					if !slices.Contains(cmd.Args, "--safe-mode") || slices.Contains(cmd.Args, "--allowed-tools") || slices.Contains(cmd.Args, "--system-prompt") || slices.Contains(cmd.Args, "--exclude-tools") != compact {
						t.Fatalf("%s: wrong CLI mode", mode)
					}
					for _, name := range []string{"web_fetch", "run_shell_command", "tool_search", "tool_call", "agent", "skill"} {
						if slices.Contains(cmd.Args, name) != compact {
							t.Fatalf("%s: unexpected %s policy", mode, name)
						}
					}
					for _, name := range []string{"read_file", "write_file", "edit"} {
						if slices.Contains(cmd.Args, name) {
							t.Fatalf("%s: unavailable %s", mode, name)
						}
					}
					continue
				}
				var cfg struct {
					Agent      map[string]struct{ Prompt string }
					Permission map[string]string
					Share      string
				}
				for _, v := range cmd.Env {
					if raw, ok := strings.CutPrefix(v, "OPENCODE_CONFIG_CONTENT="); ok {
						if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
							t.Fatal(err)
						}
					}
				}
				if cfg.Share != "disabled" || (cfg.Permission != nil) != compact || (cfg.Agent != nil) != compact {
					t.Fatalf("%s: wrong OpenCode profile", mode)
				}
				if compact && (cfg.Permission["*"] != "deny" || cfg.Permission["external_directory"] != "deny" || cfg.Permission["edit"] != "allow" || cfg.Permission["read"] != "allow" || !strings.Contains(cfg.Agent["build"].Prompt, "filePath")) {
					t.Fatal("wrong file tool permissions or missing submission instructions")
				}
			}
		})
	}
}

func TestQwenManagedDrivePaths(t *testing.T) {
	const path = "C:/App Data/Проект/"
	if hint := qwenPathHint(EndpointModeManaged, path); !strings.Contains(hint, `"`+path+`"`) {
		t.Fatal(hint)
	}
	for _, tc := range []struct{ mode, dir string }{
		{EndpointModeNetworkProxy, path}, {"remote", path}, {EndpointModeManaged, "/home/worker"},
		{EndpointModeManaged, "C:/bad\ntext"}, {EndpointModeManaged, "//host/share"},
	} {
		if strings.Contains(qwenPathHint(tc.mode, tc.dir), tc.dir) {
			t.Fatal("unexpected path disclosure")
		}
	}
}

func TestQwenProjectShellRequiresFullTaskAccess(t *testing.T) {
	root := t.TempDir()
	node, npm := PrivateNodePaths(root)
	for _, path := range []string{node, npm} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("unused"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"worker", "chat", "read", "restricted", "benchmark", "dataset", "messenger", "standalone"} {
		opts := RunOptions{HarnessRoot: root, Workspace: t.TempDir(), HarnessVersion: "0.30.0", FullAccess: mode != "restricted", OwnerChat: mode == "chat", Benchmark: mode == "benchmark", BenchmarkAnswerFile: mode == "dataset", Messenger: mode == "messenger", Sink: &fakeSink{}}
		opts.Snapshot.Agent.Harness = "qwen-code"
		opts.Snapshot.Agent.ReadOnly = mode == "read"
		opts.Snapshot.Endpoint.BaseURL = "http://localhost:7000/v1"
		if mode == "standalone" {
			opts.Sink = nil
		}
		cmd, err := externalCommand(opts, "model", filepath.Join(root, "fixture.js"), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		grant := slices.Index(cmd.Args, "--allowed-tools")
		if !slices.Contains(cmd.Args, "--safe-mode") || !slices.Contains(cmd.Args, "auto-edit") || (grant >= 0) != (mode == "worker" || mode == "chat") || grant >= 0 && !slices.Equal(cmd.Args[grant+1:], []string{"run_shell_command"}) {
			t.Fatal(mode, cmd.Args)
		}
	}
}

func TestPiManagedDriveRead(t *testing.T) {
	o := RunOptions{OwnerChat: true, Workspace: "D:/My Files/Example"}
	o.Snapshot.Agent.Harness = "pi"
	o.Snapshot.Endpoint.Mode = EndpointModeManaged
	for _, mode := range []string{"local", "remote", "benchmark", "messenger", "other", "unix", "newline"} {
		other := o
		switch mode {
		case "remote":
			other.Snapshot.Endpoint.Mode = EndpointModeRemote
		case "benchmark":
			other.Benchmark = true
		case "messenger":
			other.Messenger = true
		case "other":
			other.Snapshot.Agent.Harness = "opencode"
		case "unix":
			other.Workspace = "/My Files/Example"
		case "newline":
			other.Workspace += "\nrequest"
		}
		got, err := externalPrompt(other, nil, "Read notes.md")
		if err != nil || !strings.HasSuffix(got, "Read notes.md") || strings.Contains(got, "My Files") != (mode == "local") {
			t.Fatal(mode, got, err)
		}
		if mode == "local" && (!strings.Contains(got, `"D:/My Files/Example/"`) || strings.Contains(got, "Pass relative paths")) {
			t.Fatal(got)
		}
	}
}

func TestHarnessEmptyAnswerRetainsReportedUsage(t *testing.T) {
	const raw = `{"type":"result","subtype":"success","result":"","num_turns":2,"usage":{"input_tokens":20,"output_tokens":4,"cache_read_input_tokens":8}}`
	answer, err := harnessOutput(strings.NewReader(raw), "qwen-code")
	if err == nil || answer.Text != "" || answer.Steps != 2 || answer.Usage != (UsageMetrics{PromptTokens: 20, CompletionTokens: 4, CachedTokens: 8}) {
		t.Fatalf("answer %+v, err %v", answer, err)
	}
}
