package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/core"
)

func TestRegisteredAuthenticationUsesWorkerProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell launcher fixture")
	}
	profile := t.TempDir()
	t.Setenv("TEST_KOTEL_PROFILE", profile)
	cli := filepath.Join(t.TempDir(), "codex")
	const script = `#!/bin/sh
case "$*" in
  --version) printf 'codex-cli 1.2.3\n' ;;
  'login status')
    if [ "$CODEX_HOME" = "$TEST_KOTEL_PROFILE" ]; then
      printf 'Logged in using ChatGPT\n' >&2
    else
      printf 'Not logged in\n' >&2
      exit 1
    fi ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	agent := core.ComputerAgent{Provider: "codex", CLI: cli, Environment: profile}
	check, ok := probeRegisteredAuthentication(context.Background(), agent)
	if !ok {
		t.Fatal("the registered profile should be authenticated")
	}

	now := time.Now()
	check.expires = now.Add(agentAuthInterval)
	cache := agentAuthenticationCache{agents: map[string]agentAuthentication{
		agent.Provider: check,
	}}
	presence := core.AgentPresence{Agent: agent.Provider, CLI: cli, Environment: profile}
	if !cache.confirmed(presence, now) || cache.confirmed(presence, now.Add(agentAuthInterval)) {
		t.Fatal("only the current check should be accepted")
	}
	presence.Environment = t.TempDir()
	agent.Environment = presence.Environment
	if _, ok := probeRegisteredAuthentication(context.Background(), agent); cache.confirmed(presence, now) || ok {
		t.Fatal("a different profile should have its own confirmation")
	}
	presence.Environment = profile
	if err := os.Rename(cli, cli+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if cache.confirmed(presence, now) {
		t.Fatal("replacement inherited stale login")
	}
}

func TestAgentAuthenticationPresenceChanges(t *testing.T) {
	var c agentAuthenticationCache
	now := time.Now()
	checks := func(version string, expiry time.Time) map[string]agentAuthentication {
		return map[string]agentAuthentication{"codex": {version: version, expires: expiry}}
	}
	if !c.replace(checks("1", now.Add(time.Minute)), now) {
		t.Fatal("missing first login notification")
	}
	if c.replace(checks("1", now.Add(2*time.Minute)), now) {
		t.Fatal("renewal should not publish unchanged credentials")
	}
	if c.replace(checks("1", now.Add(3*time.Minute)), now.Add(90*time.Second)) {
		t.Fatal("renewal did not retain the new expiry")
	}
	if !c.replace(checks("2", now.Add(4*time.Minute)), now) {
		t.Fatal("version change can affect remote capabilities")
	}
	if !c.replace(checks("2", now.Add(6*time.Minute)), now.Add(5*time.Minute)) {
		t.Fatal("recovery after expiry was not published")
	}
	if !c.replace(nil, now) || c.replace(nil, now) {
		t.Fatal("expected one sign-out notification")
	}
}
