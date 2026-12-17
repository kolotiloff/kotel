package localagent

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// Recreate the isolated CLI environment outside the project. The status
// request needs neither a model key nor any file written by the agent.
func checkCodexReadiness(ctx context.Context, opts RunOptions, model, bin string) string {
	home, err := os.MkdirTemp("", "kotel-readiness-")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(home)
	cmd, err := externalCommand(opts, model, bin, home)
	if err != nil {
		return ""
	}
	cmd.Dir = home
	cmd.Env = slices.DeleteFunc(cmd.Env, func(v string) bool { return strings.HasPrefix(v, "OPENAI_API_KEY=") })
	program := HarnessProgram(opts.HarnessRoot, "codex-cli", bin)
	if len(program) == 0 {
		return ""
	}
	sub, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return windowsReadiness(sub, cmd, program)
}

// The stdio server exits on EOF. Keep its input open until the readiness
// response arrives. No thread, login or setup RPC is allowed in this probe.
const readinessRequest = `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"kotel","version":"1"},"capabilities":{"experimentalApi":true}}}
{"method":"initialized","params":{}}
{"id":2,"method":"windowsSandbox/readiness","params":null}
`

func windowsReadiness(ctx context.Context, cmd *exec.Cmd, program []string) string {
	cmd.WaitDelay = 0 // A status probe uses the ordinary child group limit.
	cmd.Args = append(program, "-c", codexWindowsSandbox, "app-server", "--listen", "stdio://")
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
