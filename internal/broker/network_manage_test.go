package broker

import (
	"context"
	"net"
	"strings"
	"testing"
)

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestNetworkManageRenameInviteAndRemove(t *testing.T) {
	ctx := context.Background()
	host := NewService(ctx, t.TempDir())
	t.Cleanup(host.Close)
	if err := host.Enable(ScopeLocal, freeTCPPort(t)); err != nil {
		t.Fatal(err)
	}
	hostNameVal := "Mac-Server"
	host.SetHostRenameHandler(func(name string) error {
		hostNameVal = name
		return nil
	})
	host.SetPresence(func() (Presence, error) {
		return Presence{Name: hostNameVal}, nil
	})
	host.ReportPresence(ctx)

	st := host.Status()
	inv, err := host.Invite(st.Host.Addresses[0])
	if err != nil {
		t.Fatal(err)
	}

	// Join two paired peers: peerA and peerB.
	peerA := NewService(ctx, t.TempDir())
	t.Cleanup(peerA.Close)
	if err := peerA.Connect(ctx, inv.Code, "Windows-PC"); err != nil {
		t.Fatal(err)
	}
	peerAName := "Windows-PC"
	peerA.SetPresence(func() (Presence, error) { return Presence{Name: peerAName}, nil })
	peerA.SetAssignedNameHandler(func(name string) error {
		peerAName = name
		return nil
	})
	peerA.ReportPresence(ctx)

	// T-451: peerA requests a computer invitation from the broker without being host.
	invReply, err := peerA.ManageNetwork(ctx, NetworkManageRequest{Action: "invite"})
	if err != nil || invReply.Invite == nil || !strings.HasPrefix(invReply.Invite.Code, InvitePrefix) {
		t.Fatalf("paired invite failed: %+v, %v", invReply, err)
	}

	// peerB joins using the invitation obtained by peerA.
	peerB := NewService(ctx, t.TempDir())
	t.Cleanup(peerB.Close)
	if err := peerB.Connect(ctx, invReply.Invite.Code, "Linux-Box"); err != nil {
		t.Fatal(err)
	}
	peerBName := "Linux-Box"
	peerB.SetPresence(func() (Presence, error) { return Presence{Name: peerBName}, nil })
	peerB.SetAssignedNameHandler(func(name string) error {
		peerBName = name
		return nil
	})
	peerB.ReportPresence(ctx)

	peerBID := peerB.Status().Member.DeviceID

	// T-450: peerA remotely renames peerB; peerB adopts the new name on next presence.
	if _, err := peerA.ManageNetwork(ctx, NetworkManageRequest{
		Action: "device-rename",
		Device: peerBID,
		Name:   "Ubuntu-Build",
	}); err != nil {
		t.Fatalf("remote rename peerB: %v", err)
	}
	peerB.ReportPresence(ctx)
	if peerBName != "Ubuntu-Build" {
		t.Fatalf("expected peerB to adopt assigned name Ubuntu-Build, got %q", peerBName)
	}
	// Duplicate name is rejected.
	if _, err := peerA.ManageNetwork(ctx, NetworkManageRequest{
		Action: "device-rename",
		Device: peerBID,
		Name:   "Windows-PC",
	}); err == nil {
		t.Fatal("expected duplicate device name to be rejected")
	}
	// T-450: peerA remotely renames the host itself.
	if _, err := peerA.ManageNetwork(ctx, NetworkManageRequest{
		Action: "device-rename",
		Device: HostPeer,
		Name:   "Mac-Main",
	}); err != nil {
		t.Fatalf("remote rename host: %v", err)
	}
	if hostNameVal != "Mac-Main" {
		t.Fatalf("expected host name Mac-Main, got %q", hostNameVal)
	}

	// T-452: peerA cannot remove the current server host directly.
	if _, err := peerA.ManageNetwork(ctx, NetworkManageRequest{
		Action: "device-remove",
		Device: HostPeer,
	}); err == nil {
		t.Fatal("expected removing host to be refused")
	}
	// T-452: peerA can remove peerB from My Network.
	if _, err := peerA.ManageNetwork(ctx, NetworkManageRequest{
		Action: "device-remove",
		Device: peerBID,
	}); err != nil {
		t.Fatalf("remote remove peerB: %v", err)
	}
	if err := peerB.CheckConnection(ctx); err == nil {
		t.Fatal("expected removed peerB to be rejected on check")
	}
}

func TestServerTransferPreservesMembershipAndMailbox(t *testing.T) {
	ctx := context.Background()
	hostA := NewService(ctx, t.TempDir())
	t.Cleanup(hostA.Close)
	if err := hostA.Enable(ScopeLocal, freeTCPPort(t)); err != nil {
		t.Fatal(err)
	}
	hostA.SetPresence(func() (Presence, error) { return Presence{Name: "Host-A"}, nil })
	hostA.ReportPresence(ctx)

	addrA := hostA.Status().Host.Addresses[0]
	origBrokerID := hostA.Status().Host.BrokerID
	policy, err := hostA.CodexContext(ctx, CodexContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hostA.CodexContext(ctx, CodexContextRequest{Revision: policy.Revision, Choices: map[string]int{"gpt-6.3-astra": 500000}}); err != nil {
		t.Fatal(err)
	}

	// Pair B (successor), C (online peer), and D (offline peer).
	pair := func(name string) *Service {
		inv, err := hostA.Invite(addrA)
		if err != nil {
			t.Fatal(err)
		}
		svc := NewService(ctx, t.TempDir())
		t.Cleanup(svc.Close)
		if err := svc.Connect(ctx, inv.Code, name); err != nil {
			t.Fatal(err)
		}
		svc.SetPresence(func() (Presence, error) { return Presence{Name: name}, nil })
		svc.ReportPresence(ctx)
		return svc
	}
	peerB := pair("Successor-B")
	peerC := pair("Peer-C")
	peerD := pair("Offline-D")

	// Pre-configure B to listen on localhost on a free port when promoted.
	peerB.mu.Lock()
	peerB.settings.Scope = ScopeLocal
	peerB.settings.Port = freeTCPPort(t)
	peerB.mu.Unlock()

	idB := peerB.Status().Member.DeviceID
	idC := peerC.Status().Member.DeviceID
	idD := peerD.Status().Member.DeviceID

	// Queue pending mailbox messages before transfer: A -> C and C -> A and A -> D.
	netA, ok := hostA.Network()
	if !ok {
		t.Fatal("hostA has no network")
	}
	netC, ok := peerC.Network()
	if !ok {
		t.Fatal("peerC has no network")
	}
	if err := hostA.Send(ctx, netA, idC, "op-a-to-c", []byte(`{"msg":"from-a"}`)); err != nil {
		t.Fatal(err)
	}
	if err := peerC.Send(ctx, netC, HostPeer, "op-c-to-a", []byte(`{"msg":"from-c"}`)); err != nil {
		t.Fatal(err)
	}
	if err := hostA.Send(ctx, netA, idD, "op-a-to-d", []byte(`{"msg":"for-offline-d"}`)); err != nil {
		t.Fatal(err)
	}

	// Initiate from a paired computer, as in the Settings roster.
	trReply, err := peerC.ManageNetwork(ctx, NetworkManageRequest{
		Action: "server-transfer",
		Device: idB,
	})
	if err != nil || trReply.Transfer == nil || trReply.Transfer.State != transferStatePreparing {
		t.Fatalf("start transfer failed: %+v, %v", trReply, err)
	}
	if tr := peerC.Status().Transfer; tr == nil || tr.ID != trReply.Transfer.ID {
		t.Fatalf("initiator lost transfer status: %+v", tr)
	}
	peerD.ReportPresence(ctx)
	if tr := peerD.Status().Transfer; tr == nil || tr.State != transferStatePreparing {
		t.Fatalf("paired peer did not get transfer status: %+v", tr)
	}
	if _, err := peerC.ManageNetwork(ctx, NetworkManageRequest{Action: "server-transfer", Device: idB}); err == nil {
		t.Fatal("duplicate transfer was accepted")
	}

	// B polls presence, sees transfer targeting it, starts local broker, imports snapshot, and confirms installed.
	peerB.ReportPresence(ctx)

	stB := peerB.Status()
	if peerB.CodexWindow(ctx, "gpt-6.3-astra") != 500000 {
		t.Fatal("context setting lost during transfer")
	}
	if !stB.Host.Running || stB.Host.BrokerID != origBrokerID || stB.Host.HostPeer != idB {
		t.Fatalf("expected B to host origBrokerID=%s as %s, got %+v", origBrokerID, idB, stB.Host)
	}
	if stB.Transfer == nil || stB.Transfer.State != transferStateCompleted {
		t.Fatalf("successor lost completion status: %+v", stB.Transfer)
	}
	if stB.Member.Connected {
		t.Fatal("expected B to drop old member connection after promotion")
	}

	// Host A is now redirecting and has a valid paired connection to B as "host".
	stA := hostA.Status()
	if stA.Transfer == nil || stA.Transfer.State != transferStateRedirecting {
		t.Fatalf("expected hostA transfer redirecting, got %+v", stA.Transfer)
	}
	if !stA.Member.Connected || stA.Member.DeviceID != HostPeer || stA.Member.Address != stB.Host.Addresses[0] {
		t.Fatalf("expected hostA paired to B as host, got %+v", stA.Member)
	}
	policy, err = hostA.CodexContext(ctx, CodexContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hostA.CodexContext(ctx, CodexContextRequest{Revision: policy.Revision, Choices: map[string]int{"gpt-6.3-astra": 350000}}); err != nil {
		t.Fatal(err)
	}
	if peerB.CodexWindow(ctx, "gpt-6.3-astra") != 350000 {
		t.Fatal("former host wrote to stale snapshot")
	}
	// Cancel is refused once redirecting.
	if _, err := hostA.ManageNetwork(ctx, NetworkManageRequest{Action: "server-transfer-cancel"}); err == nil {
		t.Fatal("expected cancel to be refused after redirecting")
	}

	// Peer C polls presence against A, gets Redirect, verifies B, and switches automatically.
	peerC.ReportPresence(ctx)
	stC := peerC.Status()
	if stC.Transfer == nil || stC.Transfer.State != transferStateCompleted {
		t.Fatalf("initiator lost completion status on reconnect: %+v", stC.Transfer)
	}
	if stC.Member.Address != stB.Host.Addresses[0] || stC.Member.DeviceID != idC {
		t.Fatalf("expected peerC to redirect to B (%s), got %+v", stB.Host.Addresses[0], stC.Member)
	}

	// Verify pending mailbox messages survived on B!
	netCAfter, _ := peerC.Network()
	msgsC, err := peerC.Inbox(ctx, netCAfter, 0)
	if err != nil || len(msgsC) != 1 || msgsC[0].OpID != "op-a-to-c" {
		t.Fatalf("expected pending message for C on B, got %+v, %v", msgsC, err)
	}

	// Disable old broker on A; A now talks to B as paired client "host" and reads its pending message from C.
	if err := hostA.Disable(); err != nil {
		t.Fatal(err)
	}
	netAAfter, ok := hostA.Network()
	if !ok || netAAfter.BrokerID != origBrokerID || netAAfter.Self != HostPeer {
		t.Fatalf("expected A network preserved, got %+v %v", netAAfter, ok)
	}
	msgsA, err := hostA.Inbox(ctx, netAAfter, 0)
	if err != nil || len(msgsA) != 1 || msgsA[0].OpID != "op-c-to-a" {
		t.Fatalf("expected pending message for A on B, got %+v, %v", msgsA, err)
	}

	// Offline peer D is still registered on B and its pending message is still waiting.
	foundD := false
	for _, dev := range stB.Host.Devices {
		if dev.ID == idD && dev.RevokedAt == "" {
			foundD = true
		}
	}
	if !foundD {
		t.Fatalf("expected offline peer D (%s) to remain registered on B: %+v", idD, stB.Host.Devices)
	}
}

func TestServerTransferFailureReachesInitiator(t *testing.T) {
	ctx := context.Background()
	host := NewService(ctx, t.TempDir())
	t.Cleanup(host.Close)
	if err := host.Enable(ScopeLocal, freeTCPPort(t)); err != nil {
		t.Fatal(err)
	}
	pair := func(name string) *Service {
		t.Helper()
		inv, err := host.Invite(host.Status().Host.Addresses[0])
		if err != nil {
			t.Fatal(err)
		}
		svc := NewService(ctx, t.TempDir())
		t.Cleanup(svc.Close)
		if err := svc.Connect(ctx, inv.Code, name); err != nil {
			t.Fatal(err)
		}
		svc.SetPresence(func() (Presence, error) { return Presence{Name: name}, nil })
		return svc
	}
	target, initiator := pair("Target"), pair("Initiator")
	// The listening host deliberately occupies the target's configured port.
	target.mu.Lock()
	target.settings.Port = host.Status().Host.Port
	target.mu.Unlock()
	targetID := target.Status().Member.DeviceID
	if _, err := initiator.ManageNetwork(ctx, NetworkManageRequest{Action: "server-transfer", Device: targetID}); err != nil {
		t.Fatal(err)
	}
	target.ReportPresence(ctx)
	initiator.ReportPresence(ctx)
	st := initiator.Status()
	if !st.Member.Connected || st.Transfer == nil || st.Transfer.State != transferStateFailed ||
		!strings.Contains(st.Transfer.Error, "порт") {
		t.Fatalf("missing failure on initiator: %+v", st.Transfer)
	}
	if target.Status().Host.Running {
		t.Fatal("failed transfer started a second server")
	}
}
