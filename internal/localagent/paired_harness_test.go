package localagent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestPairedHarnessBody(t *testing.T) {
	const raw = " { \"messages\": [{\"model\":\"kotel-ninfer\", \"n\": 9223372036854775807}], \"model\":   \"kotel-ninfer\"  , \"stream\":true } "
	got, err := pairedHarnessBody(strings.NewReader(raw), `live"model`)
	want := strings.Replace(raw, `   "kotel-ninfer"`, `   "live\"model"`, 1)
	if err != nil || string(got) != want {
		t.Fatalf("changed payload %s, %v", got, err)
	}
	if _, err := pairedHarnessBody(strings.NewReader(strings.Repeat(" ", 8<<20)+raw), "live"); err == nil {
		t.Fatal("oversized payload")
	}
	for _, input := range []string{
		`{"model":"other"}`, `{"Model":"other","model":"kotel-ninfer"}`, `{"model":"kotel-ninfer","model":"different"}`, `{"model":"kotel-ninfer"}{}`,
		`{"message":{"model":"kotel-ninfer"}}`, `{"model":"kotel-ninfer",`, `[]`, `{"model":42}`,
	} {
		if _, err := pairedHarnessBody(strings.NewReader(input), "live"); err == nil {
			t.Fatal(input)
		}
	}
}

func TestPairedHarnessLookupScope(t *testing.T) {
	opts := RunOptions{Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Engine: EngineQwen4Fast, Mode: EndpointModeNetworkProxy, Model: "saved"}, Agent: AgentConfig{Harness: "opencode"}}}
	for _, h := range []string{"opencode", "qwen-code", "codex-cli", "pi", "", "kotel", "other"} {
		opts.Snapshot.Agent.Harness = h
		if pairedHarnessLookup(opts) != (h == "opencode" || h == "qwen-code" || h == "pi" || h == "codex-cli") {
			t.Fatal(h)
		}
	}
	opts.Snapshot.Agent.Harness = "opencode"
	opts.Snapshot.Endpoint.Mode = EndpointModeManaged
	if pairedHarnessLookup(opts) {
		t.Fatal("local model")
	}
	opts.Snapshot.Endpoint.Mode = EndpointModeNetworkProxy
	opts.Snapshot.Endpoint.Engine = EngineLlamaCpp
	if pairedHarnessLookup(opts) {
		t.Fatal("other engine")
	}
}

func TestPairedHarnessStartup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX child fixture")
	}
	for _, mode := range []string{"success", "ambiguous", "empty", "gateway", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			h := HarnessPackages["qwen-code"]
			pkg := filepath.Join(root, "qwen-code", "1.2.3", "node_modules", h.Pkg)
			if err := os.MkdirAll(pkg, 0700); err != nil {
				t.Fatal(err)
			}
			write := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(name, []byte(body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(pkg, "package.json"), fmt.Sprintf(`{"name":%q,"version":"1.2.3","bin":{%q:"tool.js"}}`, h.Pkg, h.Bin))
			write(filepath.Join(pkg, "tool.js"), "")
			// The lookup cannot return until the child is running. A sequential launch
			// would deadlock. No CLI or real model is needed.
			write(filepath.Join(root, "node"), `#!/bin/sh
set -eu
/bin/cat > received
: > started
echo '{"type":"result","subtype":"success","result":"ok"}'
`)
			t.Setenv("PATH", root)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer private" {
					t.Error("unexpected upstream request")
				}
				for {
					if _, err := os.Stat(filepath.Join(root, "started")); err == nil {
						break
					}
					select {
					case <-r.Context().Done():
						return
					case <-time.After(5 * time.Millisecond):
					}
				}
				if data, _ := os.ReadFile(filepath.Join(root, "received")); !bytes.Contains(data, []byte("private brief")) {
					t.Error("CLI did not receive its input before discovery")
				}
				switch mode {
				case "success":
					fmt.Fprint(w, `{"data":[{"id":"runtime"}]}`)
				case "empty":
					fmt.Fprint(w, `{"data":[]}`)
				case "ambiguous":
					fmt.Fprint(w, `{"data":[{"id":"one"},{"id":"two"}]}`)
				case "gateway":
					w.Header().Set(ModelGatewayHeader, "transport")
					http.Error(w, "private network details", http.StatusBadGateway)
				default:
					cancel()
					<-r.Context().Done()
				}
			}))
			defer server.Close()
			opts := RunOptions{FullAccess: true, OwnerChat: true, HarnessRoot: root, HarnessVersion: "1.2.3", Workspace: root, JournalPath: filepath.Join(root, "journal"), InitialUser: "private brief",
				Snapshot: TaskSnapshot{Endpoint: EndpointConfig{Mode: EndpointModeNetworkProxy, Engine: EngineQwen4Fast, Model: "saved", APIKey: "private", BaseURL: server.URL}, Agent: AgentConfig{Harness: "qwen-code"}}}
			res, err := Run(ctx, opts)
			if calls.Load() != 1 || ctx.Err() == context.DeadlineExceeded {
				t.Fatalf("discovery count or timeout %d %v", calls.Load(), err)
			}
			msg, _ := os.ReadFile(filepath.Join(root, "received"))
			if mode == "success" {
				if err != nil || !res.Completed || res.Model != "runtime" || len(msg) == 0 {
					t.Fatalf("missing completion %v %v", res, err)
				}
			} else if err == nil || res.Completed || strings.Contains(err.Error(), "private") {
				t.Fatalf("unsafe failure %v %v", res, err)
			}
			if mode == "ambiguous" && (res.Failure != "provider_error" || !strings.Contains(err.Error(), "несколько моделей")) {
				t.Fatalf("lost ambiguous model diagnostic %v %v", res, err)
			}
			if mode == "empty" && (res.Failure != "provider_error" || !strings.Contains(err.Error(), "список загруженных моделей")) {
				t.Fatalf("lost empty list diagnostic %v %v", res, err)
			}
			if mode == "gateway" && (res.Failure != "provider_error" || !strings.Contains(err.Error(), "Не удалось получить список моделей. Не удалось получить ответ по сети Котла (HTTP 502)")) {
				t.Fatalf("lost lookup failure %v %v", res, err)
			}
			if mode == "cancel" && res.Failure != "cancelled" {
				t.Fatal(res.Failure)
			}
			j, _ := OpenJournal(opts.JournalPath)
			if _, pending, err := j.Load(); err != nil || pending != nil {
				t.Fatalf("unresolved launch %v %v", pending, err)
			}
		})
	}
}

func TestPairedHarnessLiveModelOnEveryTurn(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"model":"actual","stream":true}` || int64(len(body)) != r.ContentLength || r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("incorrect upstream request")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	for _, id := range []string{"", "actual"} {
		ep := EndpointConfig{BaseURL: server.URL, APIKey: "secret", Mode: EndpointModeNetworkProxy, Engine: EngineQwen4Fast}
		m := &harnessMonitor{modelReady: make(chan struct{}), emit: func(Event) {}}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stop, err := m.start(ctx, &ep)
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		for turn := 0; turn < 2; turn++ {
			req, err := http.NewRequestWithContext(ctx, "POST", ep.BaseURL+"/chat/completions", bytes.NewBufferString(`{"model":"kotel-ninfer","stream":true}`))
			if err != nil {
				t.Fatal(err)
			}
			if turn == 0 {
				// The real CLI may send its first request while discovery is pending.
				trace := &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) {
					m.model = id
					close(m.modelReady)
				}}
				req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
			}
			req.Header.Set("Authorization", "Bearer "+ep.APIKey)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			status := http.StatusOK
			if id == "" {
				status = http.StatusServiceUnavailable
			}
			if res.StatusCode != status {
				t.Fatal(res.StatusCode)
			}
		}
		stop()
		cancel()
	}
	if hits.Load() != 2 {
		t.Fatal("unexpected requests", hits.Load())
	}
}

type stalledDiscovery struct{ calls int }

func (s *stalledDiscovery) RoundTrip(req *http.Request) (*http.Response, error) {
	s.calls++
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestRuntimeModelDiscoveryDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ep := EndpointConfig{Engine: EngineQwen4Fast, Mode: EndpointModeNetworkProxy, BaseURL: "http://private.invalid"}
		c := NewOpenAIClient(ep)
		stall := &stalledDiscovery{}
		c.HTTPClient.Transport = stall
		start := time.Now()
		_, err := c.RuntimeModel(t.Context(), ep, "saved")
		if err != modelHTTPFailure("NInfer не вернул список моделей за 20 секунд") || time.Since(start) != 20*time.Second || stall.calls != 1 {
			t.Fatalf("unexpected discovery %v after %v (%d calls)", err, time.Since(start), stall.calls)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err = c.RuntimeModel(ctx, ep, "saved")
		if !errors.Is(err, context.DeadlineExceeded) || stall.calls != 2 {
			t.Fatalf("lost parent deadline %v (%d calls)", err, stall.calls)
		}
	})
}
