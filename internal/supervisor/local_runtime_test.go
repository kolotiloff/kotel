package supervisor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/localagent"
)

func TestPickEngineAssetsRealReleaseShapes(t *testing.T) {
	llamaAssets := []ghReleaseAsset{
		{Name: "cudart-llama-bin-win-cuda-12.4-x64.zip", BrowserDownloadURL: "https://example/cudart-12.4.zip"},
		{Name: "cudart-llama-bin-win-cuda-13.5-x64.zip", BrowserDownloadURL: "https://example/cudart-13.5.zip"},
		{Name: "llama-b13146-bin-win-cuda-12.4-x64.zip", BrowserDownloadURL: "https://example/llama-cuda-12.4.zip"},
		{Name: "llama-b13146-bin-win-vulkan-x64.zip", BrowserDownloadURL: "https://example/llama-vulkan.zip"},
		{Name: "llama-b13146-bin-macos-arm64.tar.gz", BrowserDownloadURL: "https://example/llama-mac.tar.gz"},
		{Name: "llama-b13146-bin-ubuntu-x64.tar.gz", BrowserDownloadURL: "https://example/llama-linux.tar.gz"},
	}
	u, n := pickLlamaAsset(llamaAssets, "windows", "amd64")
	if n != "llama-b13146-bin-win-cuda-12.4-x64.zip" || u == "" {
		t.Fatalf("pickLlamaAsset windows = (%q, %q)", u, n)
	}
	cu, cn := pickLlamaCompanionAsset(llamaAssets, "windows", "amd64", n)
	if cn != "cudart-llama-bin-win-cuda-12.4-x64.zip" || cu == "" {
		t.Fatalf("pickLlamaCompanionAsset windows = (%q, %q)", cu, cn)
	}
	if _, n := pickLlamaAsset(llamaAssets, "darwin", "arm64"); n != "llama-b13146-bin-macos-arm64.tar.gz" {
		t.Fatalf("pickLlamaAsset darwin = %q", n)
	}

	ninferAssets := []ghReleaseAsset{
		{Name: "SHA256SUMS-ninfer-windows-x64-cuda12.9-13.4-99d0b5.txt", BrowserDownloadURL: "https://example/sha.txt"},
		{Name: "ninfer-windows-x64-cuda12.9-sm60-89-99d0b5.7z.001", BrowserDownloadURL: "https://example/win-12.7z.001"},
		{Name: "ninfer-windows-x64-cuda12.9-13.4-99d0b5.7z.001", BrowserDownloadURL: "https://example/win-dual.7z.001"},
		{Name: "ninfer-linux-x64-cuda12.9-13.4-99d0b5.tar.gz.001", BrowserDownloadURL: "https://example/lin-dual.tar.gz.001"},
	}
	if _, n := pickQwen4FastAsset(ninferAssets, "windows", "amd64"); n != "ninfer-windows-x64-cuda12.9-13.4-99d0b5.7z.001" {
		t.Fatalf("pickQwen4FastAsset windows = %q", n)
	}
	if _, n := pickQwen4FastAsset(ninferAssets, "linux", "amd64"); n != "ninfer-linux-x64-cuda12.9-13.4-99d0b5.tar.gz.001" {
		t.Fatalf("pickQwen4FastAsset linux = %q", n)
	}

	strataAssets := []ghReleaseAsset{
		{Name: "strata-q4-lite-0.1.77-windows-x86_64-cuda-cuda12.tar.gz", BrowserDownloadURL: "https://example/q4.tar.gz"},
		{Name: "strata-control-0.1.77-windows-x86_64.zip", BrowserDownloadURL: "https://example/ctrl-77.zip"},
		{Name: "strata-control-0.1.78-windows-x86_64.zip", BrowserDownloadURL: "https://example/ctrl-78.zip"},
		{Name: "strata-control-0.1.77-macos-arm64.tar.gz", BrowserDownloadURL: "https://example/ctrl-mac.tar.gz"},
		{Name: "strata-control-0.1.78-linux-x86_64.tar.gz", BrowserDownloadURL: "https://example/ctrl-lin.tar.gz"},
	}
	if _, n := pickStrataAsset(strataAssets, "windows", "amd64"); n != "strata-control-0.1.78-windows-x86_64.zip" {
		t.Fatalf("pickStrataAsset windows = %q", n)
	}
	if _, n := pickStrataAsset(strataAssets, "darwin", "arm64"); n != "strata-control-0.1.77-macos-arm64.tar.gz" {
		t.Fatalf("pickStrataAsset darwin = %q", n)
	}
	if _, n := pickStrataAsset(strataAssets, "linux", "amd64"); n != "strata-control-0.1.78-linux-x86_64.tar.gz" {
		t.Fatalf("pickStrataAsset linux = %q", n)
	}
}

func TestBuildEngineArgsPerEngine(t *testing.T) {
	llamaArgs := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineLlamaCpp,
		ModelPath:     "/models/qwen.gguf",
		ContextWindow: 65536,
		MemoryMode:    localagent.MemoryVRAM,
	}, 18080)
	wantLlama := []string{"-m", "/models/qwen.gguf", "--host", "127.0.0.1", "--port", "18080", "-c", "65536", "-ngl", "99", "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "--jinja"}
	if !reflect.DeepEqual(llamaArgs, wantLlama) {
		t.Fatalf("llama args = %v, want %v", llamaArgs, wantLlama)
	}

	llamaKVRAM := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineLlamaCpp,
		ModelPath:     "/models/qwen.gguf",
		ContextWindow: 262144,
		MemoryMode:    localagent.MemoryVRAMKVRAM,
		ExtraArgs:     `-t 16 --parallel 2`,
	}, 18080)
	wantKVRAM := []string{"-m", "/models/qwen.gguf", "--host", "127.0.0.1", "--port", "18080", "-c", "262144", "-ngl", "99", "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "--jinja", "--no-kv-offload", "-t", "16", "--parallel", "2"}
	if !reflect.DeepEqual(llamaKVRAM, wantKVRAM) {
		t.Fatalf("llama vram+kv-ram args = %v, want %v", llamaKVRAM, wantKVRAM)
	}

	llamaFit := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineLlamaCpp,
		ModelPath:     "/models/qwen.gguf",
		ContextWindow: 262144,
		MemoryMode:    localagent.MemoryVRAMRAM,
	}, 18080)
	wantFit := []string{"-m", "/models/qwen.gguf", "--host", "127.0.0.1", "--port", "18080", "-c", "262144", "-ngl", "99", "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "--jinja", "--fit", "on"}
	if !reflect.DeepEqual(llamaFit, wantFit) {
		t.Fatalf("llama vram+ram args = %v, want %v", llamaFit, wantFit)
	}

	llamaRAM := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineLlamaCpp,
		ModelPath:     "/models/qwen.gguf",
		ContextWindow: 65536,
		MemoryMode:    localagent.MemoryRAM,
	}, 18080)
	wantRAM := []string{"-m", "/models/qwen.gguf", "--host", "127.0.0.1", "--port", "18080", "-c", "65536", "-ngl", "0", "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "--jinja", "--no-kv-offload"}
	if !reflect.DeepEqual(llamaRAM, wantRAM) {
		t.Fatalf("llama ram args = %v, want %v", llamaRAM, wantRAM)
	}

	ninferArgs := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineQwen4Fast,
		ModelPath:     "D:\\Models\\qwen4.ninfer",
		ContextWindow: 131072,
	}, 18081)
	wantNinfer := []string{"D:\\Models\\qwen4.ninfer", "--host", "127.0.0.1", "--port", "18081", "--max-context", "131072", "--kv-capacity", "131072"}
	if !reflect.DeepEqual(ninferArgs, wantNinfer) {
		t.Fatalf("ninfer args = %v, want %v", ninferArgs, wantNinfer)
	}

	strataArgs := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineStrata,
		ModelPath:     "D:\\Models\\Qwen4-35B-A3B.gguf",
		ContextWindow: 131072,
	}, 18082)
	wantStrata := []string{"launch", "--model-path", "D:\\Models\\Qwen4-35B-A3B.gguf", "--context", "131072", "--access", "local", "--port", "18082", "--no-api-key", "--tune", "skip", "--restart", "--yes", "--no-tui"}
	if !reflect.DeepEqual(strataArgs, wantStrata) {
		t.Fatalf("strata args = %v, want %v", strataArgs, wantStrata)
	}

	ollamaArgs := buildEngineArgs(localagent.EndpointConfig{
		Engine: localagent.EngineOllama,
	}, 18083)
	if !reflect.DeepEqual(ollamaArgs, []string{"serve"}) {
		t.Fatalf("ollama args = %v", ollamaArgs)
	}
}

func TestFetchGitHubReleaseHandlesArrayAndObject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/list" {
			_, _ = w.Write([]byte(`[{"tag_name":"v1.1.1","assets":[]},{"tag_name":"b13146","assets":[{"name":"llama-b13146-bin-macos-arm64.tar.gz","browser_download_url":"https://example/a.tar.gz"}]}]`))
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.29","assets":[{"name":"strata-control-0.1.78-windows-x86_64.zip","browser_download_url":"https://example/s.zip"}]}`))
	}))
	defer srv.Close()

	rel, err := fetchGitHubRelease(context.Background(), srv.URL+"/list")
	if err != nil || rel.TagName != "b13146" || len(rel.Assets) != 1 {
		t.Fatalf("array release = %+v, err=%v", rel, err)
	}
	rel2, err := fetchGitHubRelease(context.Background(), srv.URL+"/latest")
	if err != nil || rel2.TagName != "v0.2.29" || len(rel2.Assets) != 1 {
		t.Fatalf("object release = %+v, err=%v", rel2, err)
	}
}

func TestQwen4FastNgramAutoDetectAndErrorHint(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "qwen4-35b.ninfer")
	ngramPath := filepath.Join(dir, "qwen4-35b.ngram.bin")
	if err := os.WriteFile(modelPath, []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ngramPath, []byte("ngram"), 0o600); err != nil {
		t.Fatal(err)
	}

	args := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineQwen4Fast,
		ModelPath:     modelPath,
		ContextWindow: 65536,
	}, 18090)
	want := []string{modelPath, "--host", "127.0.0.1", "--port", "18090", "--max-context", "65536", "--kv-capacity", "65536", "--ngram-table", ngramPath}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("qwen4_fast args with ngram = %v, want %v", args, want)
	}

	// Explicit --ngram-table in ExtraArgs should not be duplicated.
	custom := filepath.Join(dir, "custom.bin")
	argsCustom := buildEngineArgs(localagent.EndpointConfig{
		Engine:        localagent.EngineQwen4Fast,
		ModelPath:     modelPath,
		ContextWindow: 65536,
		ExtraArgs:     "--ngram-table " + custom,
	}, 18090)
	count := 0
	for _, a := range argsCustom {
		if a == "--ngram-table" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one --ngram-table flag when set in ExtraArgs, got %d in %v", count, argsCustom)
	}

	// Error hint when ninfer stderr mentions --ngram-table.
	err := formatEngineStartError(errors.New("exit status 1"), "error: model requires --ngram-table PATH")
	if err == nil || !strings.Contains(err.Error(), "n-gram") || !strings.Contains(err.Error(), "HuggingFace") {
		t.Fatalf("expected helpful Russian n-gram hint, got %v", err)
	}
}

func TestLocalEngineReportedLevels(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{`{"chat_template_caps":{"reasoning_effort_levels":["low","high","xhigh","high"]}}`, "low,high,xhigh"},
		{`{"chat_template_caps":{"reasoning_effort_levels":["low,high"]}}`, ""},
		{`{"chat_template_caps":{"reasoning_effort_levels":["low","bad]"]}}`, ""},
		{`{"chat_template_caps":{"supports_thinking":true}}`, ""},
		{`{"broken"`, ""}, {"redirect", ""},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/props" {
				t.Error(r.Method, r.URL.Path)
				return
			}
			if tt.body == "redirect" {
				http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
				return
			}
			_, _ = w.Write([]byte(tt.body))
		}))
		got := reportedReasoningLevels(context.Background(), s.URL)
		s.Close()
		if got != tt.want {
			t.Errorf("props %s: got %q", tt.body, got)
		}
	}
}

func TestDustProjectorPairing(t *testing.T) {
	dir := t.TempDir()
	ep := localagent.EndpointConfig{Engine: localagent.EngineLlamaCpp, Model: "dust-research-v1-9b.BF16", ModelPath: filepath.Join(dir, "dust-research-v1-9b.BF16.gguf")}
	write := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("GGUF"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	check := func(want string) {
		t.Helper()
		args := buildEngineArgs(ep, 5000)
		var matches []string
		for i, flag := range args {
			if flag == "--mmproj" {
				matches = append(matches, args[i+1])
			}
		}
		if len(matches) > 1 || strings.Join(matches, "") != want {
			t.Fatalf("got %v, want %q", matches, want)
		}
	}
	write("dust-research-v1-4b.mmproj-bf16.gguf")
	write("mmproj.gguf")
	check("")
	// An empty preferred companion must not mask a usable fallback.
	if err := os.WriteFile(filepath.Join(dir, "dust-research-v1-9b.mmproj-bf16.gguf"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	check("")
	check(write("mmproj-dust-research-v1-9b-f16.gguf"))
	check(write("dust-research-v1-9b.mmproj-f16.gguf"))
	q := write("dust-research-v1-9b.mmproj-q8_0.gguf")
	check(q)
	bf := write("dust-research-v1-9b.mmproj-bf16.gguf")
	check(bf)
	ep.ExtraArgs = "--no-mmproj-offload"
	check(bf)
	ep.ExtraArgs = "--mmproj=custom.gguf"
	check("")
	ep.ExtraArgs = "--mmproj custom.gguf"
	check("custom.gguf")
	ep.ExtraArgs = "--no-mmproj"
	check("")
	ep.ExtraArgs = ""
	ep.Model = "dust-research-v1-4b"
	check("")
	ep.Model = "ordinary-model"
	check("")
}

func TestDustProjectorDistributionNames(t *testing.T) {
	for _, tc := range []struct {
		name  string
		match bool
	}{
		{"dust-research-v1-9b.mmproj-f16.gguf", true},
		{"dust-research-v1-9b.mmproj-Q8_0.gguf", true},
		{"mmproj-Dust-research-v1-9B-F16.gguf", true},
		{"mmproj-dust-research-v1-9b-Q8_0.gguf", true},
		{"mmproj-F16.gguf", false},
		{"mmproj-dust-research-v1-4b-Q8_0.gguf", false},
		{"mmproj-dust-research-v2-9b-Q8_0.gguf", false},
		{"mmproj-dust-research-v1-9b-custom-BF16.gguf", false},
		{"dust-research-v1-9b.mmproj-F16.gguf.part", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ep := localagent.EndpointConfig{Model: "dust-research-v1-9b.BF16", ModelPath: filepath.Join(dir, "Dust-research-v1-9B.BF16.gguf")}
			path := filepath.Join(dir, tc.name)
			if err := os.WriteFile(path, []byte("GGUF"), 0600); err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.match {
				want = path
			}
			if got := dustProjector(ep, nil); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}
