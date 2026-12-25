package supervisor

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/adapters"
	"github.com/kolotiloff/agent-messenger/internal/cliprobe"
	"github.com/kolotiloff/agent-messenger/internal/core"
	"github.com/kolotiloff/agent-messenger/internal/platform"
)

var browserLoginArgs = map[string][]string{
	"codex":       {"login", "--device-auth"},
	"antigravity": {"login", "--no-browser"},
	"claude":      {"auth", "login"},
	"cursor":      {"login"},
}

func needsLoginCode(provider string) bool { return provider == "antigravity" || provider == "claude" }
func validLoginCode(code string) bool {
	if len(code) < 4 || len(code) > 2048 {
		return false
	}
	for _, r := range code {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}

var (
	loginURL   = regexp.MustCompile("https://[^[:space:]<>\"'\\\\]+")
	loginANSI  = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")
	deviceCode = regexp.MustCompile("\\b[A-Z0-9]{4,6}-[A-Z0-9]{4,6}\\b")
)

func validLoginPrompt(agent string, p signInPrompt) bool {
	u, err := url.Parse(p.URL)
	if err != nil || len(p.URL) > 12000 || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Fragment != "" || strings.ContainsAny(p.URL, "\\\r\n\t ") {
		return false
	}
	if agent != "codex" && p.DeviceCode != "" {
		return false
	}
	switch agent {
	case "codex":
		return (u.Host == "auth.openai.com" || u.Host == "chatgpt.com") && u.Path == "/codex/device" && u.RawQuery == "" && p.DeviceCode != "" && deviceCode.FindString(p.DeviceCode) == p.DeviceCode
	case "antigravity":
		return u.Host == "accounts.google.com" && strings.HasPrefix(u.Path, "/o/oauth2/") || u.Host == "antigravity.google" && strings.HasPrefix(u.Path, "/auth/")
	case "claude":
		return (u.Host == "claude.ai" || u.Host == "platform.claude.com" || u.Host == "console.anthropic.com") && u.Path == "/oauth/authorize"
	case "cursor":
		return (u.Host == "cursor.com" || u.Host == "www.cursor.com") && (u.Path == "/loginDeepControl" || u.Path == "/login" || u.Path == "/cli/login")
	}
	return false
}

// os/exec serializes stdout and stderr writes to the same writer. Never
// forward a transcript, account details or a generic URL from CLI output.
type loginOutput struct {
	agent  string
	buf    []byte
	sent   bool
	prompt chan signInPrompt
}

func (w *loginOutput) Write(b []byte) (int, error) {
	if w.sent {
		return len(b), nil
	}
	if len(w.buf)+len(b) > 65536 {
		return 0, io.ErrShortBuffer
	}
	w.buf = append(w.buf, b...)
	text := loginANSI.ReplaceAllString(string(w.buf), "")
	for _, loc := range loginURL.FindAllStringIndex(text, -1) {
		if loc[1] == len(text) {
			continue
		}
		p := signInPrompt{URL: text[loc[0]:loc[1]]}
		if w.agent == "codex" {
			// Do not accept the first half of a code split across writes.
			match := deviceCode.FindStringIndex(text)
			if match == nil || match[1] == len(text) {
				continue
			}
			p.DeviceCode = text[match[0]:match[1]]
		}
		if validLoginPrompt(w.agent, p) {
			w.sent = true
			w.buf = nil
			w.prompt <- p
			break
		}
	}
	return len(b), nil
}

func (s *Supervisor) runSignIn(flow *signInFlow, public []byte) string {
	ctx, cancel := context.WithTimeout(s.ctx, 8*time.Minute)
	defer cancel()
	agent := flow.agent
	peer := flow.route.From
	gate := cliGates[agent]
	if gate == nil || !gate.TryRLock() {
		return "busy"
	}
	defer gate.RUnlock()
	agents, err := s.store.ComputerAgents()
	if err != nil {
		return "failed"
	}
	i := slices.IndexFunc(agents, func(a core.ComputerAgent) bool { return a.Provider == agent })
	if i < 0 {
		return "failed"
	}
	a := agents[i]
	launcher, ok := cliprobe.InspectLauncher(agent, a.CLI)
	if !ok || !launcher.Executable() {
		return "failed"
	}
	dir, err := os.MkdirTemp("", "kotel-cli-login-")
	if err != nil {
		return "failed"
	}
	defer os.RemoveAll(dir)
	env := ProfileEnvironment(os.Environ(), agent, a.Environment)
	program := launcher.Program
	if agent == "cursor" {
		env = append(env, adapters.CursorProgramEnv(program[0])...)
	}
	verify := func() string {
		if !launcher.Current() {
			return "unknown"
		}
		args := cliprobe.AuthenticationArgs(agent)
		out := cliprobe.Run(ctx, program[0], dir, env, append(slices.Clone(program[1:]), args...))
		state := cliprobe.ParseAuthentication(agent, out).State
		if agent == "antigravity" && state == "unknown" && launcher.Current() {
			// Newer versions have a dedicated status command. Do not treat
			// an unsupported option's exit code as a missing login.
			run := func(flag string) cliprobe.Output {
				return cliprobe.Run(ctx, program[0], dir, env, append(slices.Clone(program[1:]), "login", flag))
			}
			help := run("--help")
			if help.Failure == "" && help.Exit == 0 && strings.Contains(string(help.Stdout)+string(help.Stderr), "--status") && launcher.Current() {
				status := run("--status")
				if status.Failure == "" {
					switch status.Exit {
					case 0:
						state = "authenticated"
					case 1:
						state = "not_authenticated"
					}
				}
			}
		}
		if agent == "cursor" && out.Failure == "" && (out.Exit == 0 || out.Exit == 1) {
			var v struct{ IsAuthenticated *bool }
			if json.Unmarshal(out.Stdout, &v) == nil && v.IsAuthenticated != nil && !*v.IsAuthenticated {
				state = "not_authenticated"
			}
		}
		if !launcher.Current() {
			return "unknown"
		}
		return state
	}
	ready := func() string {
		current, err := s.store.ComputerAgents()
		if err != nil || !launcher.Current() || !slices.ContainsFunc(current, func(c core.ComputerAgent) bool {
			return c.Provider == agent && c.CLI == a.CLI && c.Environment == a.Environment
		}) {
			return "unknown"
		}
		// Wake the single status loop so a previous negative snapshot
		// does not keep a newly signed-in agent hidden for up to a minute.
		select {
		case s.authWake <- struct{}{}:
		default:
		}
		s.notifyLocalSettings()
		return "ready"
	}
	switch verify() {
	case "authenticated":
		return ready()
	case "not_authenticated":
	default:
		return "unknown"
	}
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "failed"
	}
	box, err := flow.cipher(private, public)
	if err != nil {
		return "failed"
	}
	if !s.personalPeer(flow.route.Network, peer) {
		return "failed"
	}
	cmd := exec.Command(program[0], append(slices.Clone(program[1:]), browserLoginArgs[agent]...)...)
	cmd.Env = append(env, "NO_OPEN_BROWSER=1", "BROWSER=false", "NO_COLOR=1")
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	output := &loginOutput{agent: agent, prompt: make(chan signInPrompt, 1)}
	cmd.Stdout, cmd.Stderr = output, output
	input, err := cmd.StdinPipe()
	if err != nil {
		return "failed"
	}
	defer input.Close()
	done := make(chan error, 1)
	go func() { done <- platform.RunChildGroup(ctx, cmd) }()
	defer func() {
		cancel()
		input.Close()
		if done != nil {
			<-done
		}
	}()
	check := time.NewTicker(5 * time.Second)
	defer check.Stop()
	offered, submitted := false, false
	for {
		select {
		case <-ctx.Done():
			return "expired"
		case <-check.C:
			if !s.personalPeer(flow.route.Network, peer) || !launcher.Current() {
				return "failed"
			}
		case prompt := <-output.prompt:
			data, _ := json.Marshal(prompt)
			if !s.sendSignIn(ctx, flow, peer, "prompt", private.PublicKey().Bytes(), box.Seal(nil, nil, data, []byte("prompt"))) {
				return "unknown"
			}
			offered = true
		case frame := <-flow.inbox:
			if frame.Step == "cancel" {
				return "expired"
			}
			if !offered || submitted || !needsLoginCode(agent) || !s.personalPeer(flow.route.Network, peer) {
				return "failed"
			}
			code, err := box.Open(nil, nil, frame.Sealed, []byte("code"))
			if err != nil || !validLoginCode(string(code)) {
				return "failed"
			}
			submitted = true
			_, err = input.Write(append(code, '\n'))
			clear(code)
			if err != nil {
				return "unknown"
			}
			input.Close()
		case err := <-done:
			done = nil
			if ctx.Err() != nil {
				return "expired"
			}
			if err != nil || !offered {
				if !offered {
					return "unsupported"
				}
				return "failed"
			}
			if verify() != "authenticated" {
				return "unknown"
			}
			return ready()
		}
	}
}
