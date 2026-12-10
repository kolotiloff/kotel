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

	installedCLI := filepath.Join(worker.root, "installed-agy")
	prevInstaller := runAgentInstallerFunc
	runAgentInstallerFunc = func(ctx context.Context, provider, root string) (string, string) {
		if provider != "antigravity" {
			return "", "unsupported_os"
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
	host.networkRound(ctx)
	worker.networkRound(ctx)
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
	if st.Computer != "ПК-2" || st.Agent != "antigravity" || st.State != "installed" || st.Version != "1.5.28" || !st.CLIRegistered {
		t.Fatalf("remote install status = %+v", st)
	}
	if len(st.SignInSteps) == 0 || !strings.Contains(strings.Join(st.SignInSteps, "\n"), "agy acp --login") {
		t.Fatalf("expected explicit local sign-in steps, got %+v", st.SignInSteps)
	}
}
