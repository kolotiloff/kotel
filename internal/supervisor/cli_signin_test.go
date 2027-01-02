package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRemoteLoginPair(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake CLI")
	}
	t.Setenv("HOME", t.TempDir())
	ctx, stop := context.WithTimeout(t.Context(), 90*time.Second)
	a, b := pairedModelComputers(t, ctx)
	defer stop()
	cli := filepath.Join(b.root, "agy")
	t.Setenv("LOGIN_FIXTURE", filepath.Join(b.root, "signed-in"))
	script := `#!/bin/sh
case "$*" in
 --version) echo 1.6.4;;
 models)
 if [ -f "$LOGIN_FIXTURE" ]; then echo 'Error: Eligibility check failed: not currently available in your location' >&2;exit 1;fi
 echo 'Error: Please sign in to view available models. Launch the CLI without arguments to sign in.' >&2; exit 1;;
 'login --help') echo 'login --status';;
 'login --status') test -f "$LOGIN_FIXTURE";;
 'login --no-browser')
 echo 'https://accounts.google.com/o/oauth2/v2/auth?state=fixture-private'
 read -r code
 [ "$code" = 'test-fixture' ] || exit 3
 echo yes > "$LOGIN_FIXTURE";;
 *) exit 2;;
esac`
	t.Setenv("PATH", t.TempDir())
	oldInstaller := runAgentInstallerFunc
	defer func() { runAgentInstallerFunc = oldInstaller }()
	installed := 0
	runAgentInstallerFunc = func(_ context.Context, provider, root string) (string, string) {
		if provider != "antigravity" || root != b.root {
			t.Fatal("wrong install destination")
		}
		installed++
		if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		return cli, ""
	}
	net, _ := b.server.Network()
	check := func(input any) signInStatus {
		raw, _ := json.Marshal(input)
		v, err := a.InstallAndSignIn(raw)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(v)
		if strings.Contains(string(out), "fixture") || strings.Contains(string(out), "https:") {
			t.Fatal("private challenge reached coordinator")
		}
		return v.(signInStatus)
	}
	for _, scenario := range []string{"cancel", "submit", "existing"} {
		request := map[string]string{"Agent": "antigravity", "Computer": "Target"}
		status := check(request)
		if check(request).ID != status.ID {
			t.Fatal("duplicate launch")
		}
		answered := false
		for {
			a.networkRound(ctx)
			b.networkRound(ctx)
			b.answerAgentInstall(ctx, net.BrokerID)
			status = check(map[string]string{"RequestID": status.ID})
			switch status.State {
			case "installing", "checking_login", "verifying":
			case "waiting_for_owner":
				if answered || scenario == "existing" {
					t.Fatal("unexpected repeat prompt")
				}
				answered = true
				dialog := func(action, token string) any {
					raw, _ := json.Marshal(map[string]string{"action": action, "id": status.ID, "token": token, "code": "test-fixture"})
					result, err := a.SignInDialog(raw)
					if err != nil {
						t.Fatal(err)
					}
					return result
				}
				token := dialog("view", "").(map[string]any)["token"].(string)
				if !strings.HasPrefix(dialog("open", token).(string), "https://accounts.google.com/") {
					t.Fatal("missing link")
				}
				dialog(scenario, token)
			case "cancelled", "ready":
				if (status.State == "cancelled") != (scenario == "cancel") {
					t.Fatal(scenario, status)
				}
				goto complete
			default:
				t.Fatal(scenario, status)
			}
			select {
			case <-ctx.Done():
				t.Fatal(scenario, status, ctx.Err())
			case <-time.After(30 * time.Millisecond):
			}
		}
	complete:
		b.networkRound(ctx)
		if installed != 1 {
			t.Fatalf("installer ran %d times", installed)
		}
		if b.store.ClaimInstallLogin(net.BrokerID, net.Self, strings.TrimPrefix(status.ID, "signin-"), "antigravity") {
			t.Fatal("wrong peer accepted")
		}
		origin, _ := a.server.Network()
		if b.store.ClaimInstallLogin(net.BrokerID, origin.Self, strings.TrimPrefix(status.ID, "signin-"), "antigravity") {
			t.Fatal("used login accepted twice")
		}
	}
}

func TestLoginOutputBoundary(t *testing.T) {
	for agent, url := range map[string]string{
		"claude":      "https://claude.ai/oauth/authorize?state=fixture",
		"cursor":      "https://cursor.com/loginDeepControl?challenge=fixture",
		"antigravity": "https://accounts.google.com/o/oauth2/v2/auth?state=fixture",
	} {
		w := loginOutput{agent: agent, prompt: make(chan signInPrompt, 1)}
		w.Write([]byte("https://example.org/ignore\n" + url + "\n"))
		select {
		case p := <-w.prompt:
			if p.URL != url || p.DeviceCode != "" {
				t.Fatal(agent)
			}
		default:
			t.Fatal("missing prompt", agent)
		}
	}
	for _, s := range []string{"https://accounts.google.com.invalid/o/oauth2/auth", "https://user@accounts.google.com/o/oauth2/auth", "https://accounts.google.com/logout", "http://accounts.google.com/o/oauth2/v2/auth"} {
		if validLoginPrompt("antigravity", signInPrompt{URL: s}) {
			t.Error(s)
		}
	}
	w := loginOutput{agent: "codex", prompt: make(chan signInPrompt, 1)}
	for _, part := range []string{"https://auth.open", "ai.com/codex/device\n", "\x1b[1mABCD-", "1234", "5\x1b[0m\n"} {
		w.Write([]byte(part))
	}
	select {
	case p := <-w.prompt:
		if p.DeviceCode != "ABCD-12345" {
			t.Fatal("code mismatch")
		}
	default:
		t.Fatal("missing prompt")
	}
}
