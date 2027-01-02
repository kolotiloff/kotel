package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kolotiloff/agent-messenger/internal/broker"
)

func TestRemoteAgentInstallOnAnotherComputer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	ctx := context.Background()
	host, _ := netComputer(t, ctx, "a")
	worker, _ := netComputer(t, ctx, "b")

	var requestID string
	assertStatus := func(id, state, stage string) {
		t.Helper()
		status, err := host.store.AgentInstallStatus(id)
		if err != nil || status.State != state || status.Stage != stage {
			t.Fatalf("expected %s/%s, got %+v: %v", state, stage, status, err)
		}
	}
	installedCLI := filepath.Join(worker.root, "installed-agy")
	installs := 0
	prevInstaller := runAgentInstallerFunc
	runAgentInstallerFunc = func(ctx context.Context, provider, root string) (string, string) {
		installs++
		if provider != "antigravity" {
			return "", "unsupported_os"
		}
		if requestID != "" {
			worker.networkRound(ctx)
			host.networkRound(ctx)
			assertStatus(requestID, "running", "running")
		}
		if err := os.WriteFile(installedCLI, []byte("#!/bin/sh\n[ \"$#\" -eq 1 ] && [ \"$1\" = '--version' ] || exit 9\necho '1.5.28'\n"), 0o700); err != nil {
			return "", "installer_failed"
		}
		return installedCLI, ""
	}
	defer func() { runAgentInstallerFunc = prevInstaller }()
	// Prevent PATH lookup from finding a real agy binary on the test host.
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	if err := host.server.Enable(broker.ScopeLocal, freeLocalPort(t)); err != nil {
		t.Fatal(err)
	}
	invite, err := host.server.Invite(host.server.Status().Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.server.Connect(ctx, invite.Code, "ПК-2"); err != nil {
		t.Fatal(err)
	}
	worker.server.ReportPresence(ctx)
	host.networkRound(ctx)
	peers, err := host.store.NetPeers()
	if err != nil || len(peers) != 1 {
		t.Fatalf("peers %+v: %v", peers, err)
	}

	id, err := host.store.RequestAgentInstall(peers[0].ID, "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	requestID = id
	assertStatus(id, "waiting", "queued")
	host.networkRound(ctx)
	assertStatus(id, "waiting", "sent")
	worker.networkRound(ctx)
	host.networkRound(ctx)
	assertStatus(id, "waiting", "delivered")
	net, ok := worker.server.Network()
	if !ok {
		t.Fatal("worker left the network")
	}
	worker.answerAgentInstall(ctx, net.BrokerID)
	worker.networkRound(ctx)
	host.networkRound(ctx)

	st, err := host.store.AgentInstallStatus(id)
	if err != nil {
		t.Fatal(err)
	}
	if st.Computer != "ПК-2" || st.Agent != "antigravity" || st.State != "installed" || st.Stage != "running" || st.Version != "1.5.28" || !st.CLIRegistered {
		t.Fatalf("remote install status = %+v", st)
	}
	if len(st.SignInSteps) == 0 || !strings.Contains(strings.Join(st.SignInSteps, "\n"), "agy acp --login") {
		t.Fatalf("expected explicit local sign-in steps, got %+v", st.SignInSteps)
	}

	requestID = ""
	// A completed receipt is history, not proof that the launcher still
	// exists. Exercise two new explicit requests on the same pair of peers.
	request := func(want string, calls int) {
		t.Helper()
		next, err := host.store.RequestAgentInstall(peers[0].ID, "antigravity")
		if err != nil || next == id {
			t.Fatal(next, err)
		}
		id = next
		host.networkRound(ctx)
		worker.networkRound(ctx)
		worker.answerAgentInstall(ctx, net.BrokerID)
		worker.networkRound(ctx)
		host.networkRound(ctx)
		status, err := host.store.AgentInstallStatus(id)
		if err != nil || status.State != want || !status.CLIRegistered || status.Version != "1.5.28" || installs != calls {
			t.Fatalf("%+v installs=%d err=%v", status, installs, err)
		}
	}
	request("already_installed", 1)
	if err := worker.store.SetAgentPaused("antigravity", true); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(installedCLI); err != nil {
		t.Fatal(err)
	}
	installedCLI = filepath.Join(worker.root, "reinstalled-agy")
	request("installed", 2)
	agents, err := worker.store.ComputerAgents()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		if a.Provider == "antigravity" && a.CLI == installedCLI && a.Paused {
			return
		}
	}
	t.Fatal("reinstall did not retain the disabled agent at the new path")
}

func TestInstallChecksRegisteredExecutableOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX CLI fixture")
	}
	ctx := context.Background()
	s, _ := netComputer(t, ctx, "self")
	bin := filepath.Join(s.root, "codex")
	old := runAgentInstallerFunc
	defer func() { runAgentInstallerFunc = old }()
	runAgentInstallerFunc = func(context.Context, string, string) (string, string) {
		t.Fatal("unconfirmed probe started installer")
		return "", ""
	}
	for _, tc := range []struct{ name, script, state string }{
		{"failure", "exit 7", "unknown"},
		{"removed", `/bin/mv "$0" "$0.retired" || exit 8
echo codex-cli 1.2.3`, "unknown"},
		{"present", "echo codex-cli 1.2.3", "already_installed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "count")
			t.Setenv("PROBE_COUNT", log)
			script := "#!/bin/sh\n" + `[ "$1" = "--version" ] || exit 9
printf x >> "$PROBE_COUNT"
` + tc.script + "\n"
			if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			id, err := s.store.RequestAgentInstall("", "codex")
			if err != nil {
				t.Fatal(err)
			}
			s.answerAgentInstall(ctx, "")
			status, err := s.store.AgentInstallStatus(id)
			count, readErr := os.ReadFile(log)
			if err != nil || readErr != nil || string(count) != "x" || status.State != tc.state || status.CLIRegistered != (tc.state == "already_installed") {
				t.Fatalf("state=%s registered=%v probes=%d errors=%v/%v", status.State, status.CLIRegistered, len(count), err, readErr)
			}
		})
	}
}

func TestRemoteCLITransitionsWakeWorkerAndDelivery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launcher fixture")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CODEX_INSTALL_DIR", "")
	host, _ := netComputer(t, ctx, "a")
	worker, _ := netComputer(t, ctx, "b")
	worker.cliWake = make(chan struct{}, 1)
	if err := host.server.Enable(broker.ScopeLocal, freeLocalPort(t)); err != nil {
		t.Fatal(err)
	}
	invite, err := host.server.Invite(host.server.Status().Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.server.Connect(ctx, invite.Code, "worker"); err != nil {
		t.Fatal(err)
	}
	worker.server.ReportPresence(ctx)
	host.networkRound(ctx)
	peers, err := host.store.NetPeers()
	if err != nil || len(peers) != 1 {
		t.Fatal(peers, err)
	}
	n, ok := worker.server.Network()
	if !ok {
		t.Fatal("missing network")
	}
	bin := filepath.Join(worker.root, "codex")
	script := `#!/bin/sh
case "$1" in
 --version) if [ -f "$0.updated" ]; then echo codex-cli 1.2.4; else echo codex-cli 1.2.3; fi ;;
 update) printf x >> "$0.updated" ;;
 *) exit 8 ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	transfer := func(update bool, want, version string) {
		t.Helper()
		request := host.store.RequestAgentInstall
		if update {
			request = host.store.RequestAgentUpdate
		}
		id, err := request(peers[0].ID, "codex")
		if err != nil {
			t.Fatal(err)
		}
		if again, err := request(peers[0].ID, "codex"); err != nil || id != again {
			t.Fatal("duplicate queued", err)
		}
		host.networkRound(ctx)
		worker.networkRound(ctx)
		select {
		case <-worker.cliWake:
		default:
			t.Error("worker still waits for periodic poll")
		}
		worker.answerAgentInstall(ctx, n.BrokerID)
		select {
		case <-worker.cliWake:
		default:
			t.Error("worker did not schedule next claim")
		}
		select {
		case <-worker.outboxWake:
		default:
			t.Error("reply still waits for periodic poll")
		}
		worker.networkRound(ctx)
		host.networkRound(ctx)
		status, err := host.store.AgentInstallStatus(id)
		if err != nil || status.State != want || status.Version != version || status.Update != update {
			t.Fatalf("%+v err=%v", status, err)
		}
		if next, err := worker.store.ClaimAgentInstallRequest(n.BrokerID); err != nil || next.ID != "" {
			t.Fatalf("duplicate claim: %+v err=%v", next, err)
		}
	}
	transfer(false, "already_installed", "1.2.3")
	transfer(true, "updated", "1.2.4")
	if data, err := os.ReadFile(bin + ".updated"); err != nil || string(data) != "x" {
		t.Fatal("unexpected number of updates", err)
	}
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	fallback := filepath.Join(os.Getenv("PATH"), "codex")
	if err := os.WriteFile(fallback, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	transfer(true, "not_installed", "")
	if _, err := os.Stat(fallback + ".updated"); !os.IsNotExist(err) {
		t.Fatal("updated a different program")
	}
	transfer(false, "already_installed", "1.2.3")
	if got, err := worker.registeredCLI("codex"); err != nil || got != fallback {
		t.Fatalf("registration %s %v", got, err)
	}
}
