package localagent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
[ "$OPENAI_API_KEY" = fixture ] && [ -z "${UNRELATED_KEY:-}" ] || exit 2
input=$(/bin/cat)
case "$input" in *brief*) ;; *) exit 3;; esac
case "$1" in
 */opencode-ai/tool.js)
   case "$OPENCODE_CONFIG_CONTENT" in *localhost:7000/v1*) ;; *) exit 4;; esac
   [ "$2" = run ] && [ "$6" = kotel/local-model ] || exit 5
   echo '{"type":"text","part":{"text":"answer"}}'
   echo '{"type":"step_finish","part":{"tokens":{"input":4,"output":2}}}' ;;
 */qwen-code/tool.js)
   [ "$OPENAI_MODEL" = local-model ] && [ "$OPENAI_BASE_URL" = http://localhost:7000/v1 ] || exit 6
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
			res, err := Run(ctx, opts)
			if err != nil || !res.Completed || res.FinalText != "answer" || sink.reported != "answer" || res.Usage.PromptTokens != 4 || res.Usage.CompletionTokens != 2 {
				t.Fatalf("%+v %v", res, err)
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
		if _, _, err := harnessOutput(strings.NewReader(s), "qwen-code"); err == nil {
			t.Fatal(s)
		}
	}
}
