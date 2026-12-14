package supervisor

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/benchmarks"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

type harnessRegistry string

func (v harnessRegistry) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host == "registry.npmjs.org" && req.URL.Path == "/opencode-ai/-/opencode-ai-"+string(v)+".tgz" {
		return &http.Response{StatusCode: 200, ContentLength: int64(len(v)), Body: io.NopCloser(strings.NewReader(string(v)))}, nil
	}
	if req.URL.Host != "registry.npmjs.org" || req.URL.Path != "/opencode-ai/latest" {
		return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
	}
	sum := sha512.Sum512([]byte(v))
	metadata := fmt.Sprintf(`{"name":"opencode-ai","version":%q,"dist":{"integrity":"sha512-%s"}}`, v, base64.StdEncoding.EncodeToString(sum[:]))
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(metadata))}, nil
}

func TestHarnessInstallUpdateAndBenchmark(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX npm fixture")
	}
	root := t.TempDir()
	store, err := core.Open(filepath.Join(root, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Supervisor{root: root, store: store}
	if err := store.SaveLocalEndpoint(localagent.EndpointConfig{ID: "ep", Name: "Model", BaseURL: "http://localhost:7000/v1", Model: "fixture", ReasoningLevels: "low,medium,high"}); err != nil {
		t.Fatal(err)
	}
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	t.Setenv("PATH", root)
	if err := os.WriteFile(filepath.Join(root, "npm"), []byte(`#!/bin/sh
set -eu
[ "$1" = install ] && [ "$2" = --prefix ] && [ "$4" = --ignore-scripts ] || exit 9
for arg in "$@"; do archive="$arg"; done
version=$(/bin/cat "$archive")
pkg="$3/node_modules/opencode-ai"
/bin/mkdir -p "$pkg"
printf '{"name":"opencode-ai","version":"%s","bin":{"opencode":"cli.js"}}' "$version" > "$pkg/package.json"
printf '%s\n' "$version" > "$pkg/cli.js"
`), 0700); err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(root, "node")
	if err := os.WriteFile(node, []byte("#!/bin/sh\n[ -f \"$1\" ] && [ \"$2\" = --version ] && /bin/cat \"$1\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, ver := range []string{"1.0.0", "1.1.0"} {
		http.DefaultTransport = harnessRegistry(ver)
		if _, err := s.installHarness(ctx, "opencode"); err != nil {
			t.Fatal(err)
		}
		if v, _ := localagent.ResolveHarness(filepath.Join(root, "harnesses"), "opencode", ""); v != ver {
			t.Fatal(v)
		}
	}
	if v, _ := localagent.ResolveHarness(filepath.Join(root, "harnesses"), "opencode", "1.0.0"); v != "1.0.0" {
		t.Fatal("lost prior version")
	}
	if err := os.WriteFile(node, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	http.DefaultTransport = harnessRegistry("1.2.0")
	if _, err := s.installHarness(ctx, "opencode"); err == nil {
		t.Fatal("activated broken package")
	}
	if err := os.WriteFile(node, []byte("#!/bin/sh\necho 1.0.9\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.installHarness(ctx, "opencode"); err == nil {
		t.Fatal("published a mismatched build")
	}
	if v, _ := localagent.ResolveHarness(filepath.Join(root, "harnesses"), "opencode", ""); v != "1.1.0" {
		t.Fatal("failed probe changed active version", v)
	}
	if _, err := s.installHarness(ctx, "../other"); err == nil {
		t.Fatal("accepted unlisted package")
	}
	var builtin, external int
	for _, p := range s.discoverBenchmarkParticipants() {
		if p.Provider != "local" {
			continue
		}
		if p.Harness == "" {
			builtin++
		} else if p.Harness == "opencode" && p.HarnessVersion == "1.1.0" {
			if p.Choice == nil || p.Choice.Group != "local:ep" || p.Choice.Runner == "" || p.Choice.Level != "" {
				t.Fatal("external runner was not attached to its endpoint")
			}
			if p.Effort != "" || p.Model != "ep" || len(p.LegacyIDs) != 3 {
				t.Fatalf("misleading effort choices: %+v", p)
			}
			index := indexBenchmarkParticipants([]benchmarks.Participant{p})
			for _, legacy := range p.LegacyIDs {
				if index[legacy].ID != p.ID {
					t.Fatal("lost old profile", legacy)
				}
			}
			external++
		}
	}
	if external != 1 || builtin != 3 {
		t.Fatalf("participants %d %d", builtin, external)
	}

	for _, id := range []string{"kotel", "../opencode", ""} {
		if _, e := s.uninstallHarness(id); e == nil {
			t.Fatal("unrestricted removal")
		}
	}
	s.localRT.harnessMu.Lock()
	_, e := s.uninstallHarness("opencode")
	s.localRT.harnessMu.Unlock()
	if e == nil {
		t.Fatal("removed while installing")
	}
	if _, err := s.ComponentAction(ctx, "harness-uninstall", []byte(`{"id":"opencode"}`)); err != nil {
		t.Fatal(err)
	}
	if _, e = os.Stat(filepath.Join(root, "harnesses", "opencode")); !os.IsNotExist(e) {
		t.Fatal("managed files left behind")
	}
	if _, e = os.Stat(node); e != nil {
		t.Fatal("removed unrelated runtime")
	}
}

func TestNInferDisplayName(t *testing.T) {
	if engineDisplayName(localagent.EngineQwen4Fast) != "NInfer" || engineDisplayName("llama.cpp") != "llama.cpp" {
		t.Fatal("engine display")
	}
}
