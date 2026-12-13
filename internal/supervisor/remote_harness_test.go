package supervisor

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/broker"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestRemoteHarnessFreshness(t *testing.T) {
	id, err := core.NewSessionUUID()
	if err != nil {
		t.Fatal(err)
	}
	msg := remoteLocalModelMsg{ID: id, Harness: "opencode", Action: installHarnessAction}
	m := broker.Message{OpID: "lmodel-req:" + id, At: time.Now().UTC().Format(time.RFC3339Nano)}
	if !validHarnessRequest(m, msg) {
		t.Fatal("fresh request rejected")
	}
	msg.Harness = "other"
	if validHarnessRequest(m, msg) {
		t.Fatal("unknown package")
	}
	msg.Harness = "qwen-code"
	m.At = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	if validHarnessRequest(m, msg) {
		t.Fatal("expired request")
	}
}

func TestRemoteHarnessInstallAcrossPairedComputers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a, b := pairedModelComputers(t, ctx)
	for _, bad := range []string{`{"harness":"opencode"}`, `{"computer":"self","harness":"other"}`, `{"computer":"absent","harness":"opencode"}`} {
		if _, err := a.RemoteHarnessInstallControl(ctx, json.RawMessage(bad)); err == nil {
			t.Fatal(bad)
		}
	}
	// The receiver alone has a private runtime. It emulates npm and --version.
	root := filepath.Join(b.root, "harnesses")
	node, npm := localagent.PrivateNodePaths(root)
	for _, file := range []string{node, npm} {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(npm, []byte("// fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(node, []byte(`#!/bin/sh
set -eu
if [ "$2" = --version ]; then /bin/cat "$1"; exit; fi
[ "$2" = install ] && [ "$3" = --prefix ] && [ "$5" = --ignore-scripts ] || exit 9
pkg="$4/node_modules/opencode-ai"
/bin/mkdir -p "$pkg"
echo '{"name":"opencode-ai","version":"1.2.3","bin":"cli.js"}' > "$pkg/package.json"
echo 1.2.3 > "$pkg/cli.js"
`), 0700); err != nil {
		t.Fatal(err)
	}
	original := http.DefaultTransport
	http.DefaultTransport = harnessRegistry("1.2.3")
	defer func() { http.DefaultTransport = original }()
	stop := pumpModelCommands(ctx, a, b)
	defer stop()
	got, err := a.RemoteHarnessInstallControl(ctx, json.RawMessage(`{"computer":"Target","harness":"opencode"}`))
	if err != nil {
		t.Fatal(err)
	}
	result := got.(LocalModelOpResult)
	if !result.OK || result.Version != "1.2.3" || result.Harness != "opencode" || result.Computer == "self" {
		t.Fatal(result)
	}
	if v, _ := localagent.ResolveHarness(root, "opencode", ""); v != result.Version {
		t.Fatal("target", v)
	}
	if v, _ := localagent.ResolveHarness(filepath.Join(a.root, "harnesses"), "opencode", ""); v != "" {
		t.Fatal("unexpected sender install", v)
	}
}
