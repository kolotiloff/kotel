//go:build kotel_harness_check

package localagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

type projectProbe struct {
	Status      string `json:"status"`
	Readiness   string `json:"readiness,omitempty"`
	ReadinessMS int64  `json:"readiness_ms,omitempty"`
	Millis      int64  `json:"elapsed_ms"`
}

// Run only the fixed compatibility check in a disposable project. Do not
// run setup or change any saved selection. Never return command output.
func checkWindowsWorkspace(ctx context.Context, trial RunOptions, model string) *projectProbe {
	if runtime.GOOS != "windows" || trial.Snapshot.Agent.Harness != "codex-cli" || trial.Sink == nil {
		return nil
	}
	t := time.Now()
	probe := &projectProbe{Status: "setup_failed"}
	defer func() { probe.Millis = time.Since(t).Milliseconds() }()
	_, bin := ResolveHarness(trial.HarnessRoot, "codex-cli", trial.HarnessVersion)
	if bin == "" {
		return probe
	}
	home, err := os.MkdirTemp("", "kotel-harness-")
	if err != nil {
		return probe
	}
	defer os.RemoveAll(home)
	cmd, err := externalCommand(trial, model, bin, home)
	if err != nil {
		return probe
	}
	program := HarnessProgram(trial.HarnessRoot, "codex-cli", bin)
	if len(program) == 0 {
		return probe
	}
	probe.Readiness = windowsReadiness(ctx, cmd, program)
	probe.ReadinessMS = time.Since(t).Milliseconds()
	t = time.Now()
	cmd, err = externalCommand(trial, model, bin, home)
	if err != nil {
		return probe
	}
	cmd.Args = append(program, "-c", "windows.sandbox=mxc", "sandbox", "--include-managed-config", "--permission-profile", ":workspace", "--", "cmd.exe", "/d", "/c", "echo", "MXC_OK")
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	sub, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	err = platform.RunChildGroup(sub, cmd)
	probe.Status = workspaceProbeStatus(err == nil, sub.Err() != nil, out.String(), diag.String())
	return probe
}

func workspaceProbeStatus(ok, timeout bool, out, diag string) string {
	if timeout {
		return "timeout"
	}
	if ok && strings.TrimSpace(out) == "MXC_OK" {
		return "supported"
	}
	diag = strings.ToLower(diag)
	for _, token := range []string{"unsupported", "not supported", "not available", "unavailable", "not allowed", "policy", "access is denied", "os error 2)", "os error 5)", "os error 1385)", "unexpected argument", "invalid value", "unknown variant"} {
		if strings.Contains(diag, token) {
			return token
		}
	}
	// Expose only pre-defined categories, never paths, numbers or CLI text.
	var hints []string
	for _, token := range []string{
		"psec", "processcontainer", "policy working directory", "command working directory", "deny paths", "unicode", "dedicated proxy ports", "requires", "is required", "not enabled", "disabled", "not configured", "not installed", "not found", "could not find", "no such file", "failed to parse", "failed to load", "missing", "unknown", "unrecognized", "invalid", "version", "experimental",
		"setup", "elevated", "administrator", "permission", "managed", "config", "profile", "feature", "prefer_mxc", "mxc", "windows", "sandbox", "appcontainer", "lowbox", "hcs", "spawn", "createprocess", "access denied", "os error", "win32", "hresult",
	} {
		if strings.Contains(diag, token) {
			hints = append(hints, token)
		}
	}
	if len(hints) > 0 {
		return strings.Join(hints, ",")
	}
	return "failed"
}

// The stdio server exits on EOF. Keep its input open until the readiness
// response arrives. No thread, login or setup RPC is allowed in this probe.
const readinessRequest = `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"kotel","version":"1"},"capabilities":{"experimentalApi":true}}}
{"method":"initialized","params":{}}
{"id":2,"method":"windowsSandbox/readiness","params":null}
`

func windowsReadiness(ctx context.Context, cmd *exec.Cmd, program []string) string {
	cmd.Args = append(program, "app-server", "--listen", "stdio://")
	in, err := cmd.StdinPipe()
	if err != nil {
		return "unconfirmed"
	}
	r, w := io.Pipe()
	cmd.Stdout = w
	result := make(chan string, 1)
	go func() {
		defer r.Close()
		defer in.Close()
		if _, err := io.WriteString(in, readinessRequest); err != nil {
			result <- "unconfirmed"
			return
		}
		result <- parseReadiness(r)
	}()
	sub, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = platform.RunChildGroup(sub, cmd)
	w.Close()
	status := <-result
	if sub.Err() != nil {
		return "timeout"
	}
	return status
}

func parseReadiness(r io.Reader) string {
	scan := bufio.NewScanner(io.LimitReader(r, 1<<20))
	for scan.Scan() {
		var msg struct {
			ID     json.RawMessage
			Result struct{ Status string }
			Error  json.RawMessage
		}
		if json.Unmarshal(scan.Bytes(), &msg) != nil || string(msg.ID) != "2" {
			continue
		}
		if len(msg.Error) > 0 && string(msg.Error) != "null" {
			return "rpcError"
		}
		switch msg.Result.Status {
		case "ready", "notConfigured", "updateRequired":
			return msg.Result.Status
		}
		break
	}
	return "unconfirmed"
}
