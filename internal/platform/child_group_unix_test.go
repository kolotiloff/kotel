//go:build darwin || linux

package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChildGroupSurvivorEvidence(t *testing.T) {
	leader := Observation{PID: 20, PGID: 20, BootID: "boot", StartToken: "leader"}
	shell := Proc{PID: 20, PGID: 20, StartToken: "leader"}
	child := Proc{PID: 21, PGID: 20, StartToken: "first"}
	unrelated := Proc{PID: 22, PGID: 22, StartToken: "other"}
	before := childWitnesses(leader, "boot", []Proc{child, shell, unrelated})
	if before == nil || len(before.members) != 1 || !before.survives("boot", []Proc{child, unrelated}) {
		t.Fatal("missing witness")
	}
	for _, tc := range []struct {
		boot string
		live []Proc
	}{
		{"boot", nil}, {"boot", []Proc{unrelated}}, {"reboot", []Proc{child}},
		{"boot", []Proc{{PID: 21, PGID: 20, StartToken: "reused"}}},
		{"boot", []Proc{{PID: 21, PGID: 99, StartToken: "first"}}},
		{"boot", []Proc{child, shell}}, {"boot", []Proc{child, {PID: 22, PGID: 20, StartToken: "other"}}},
	} {
		if before.survives(tc.boot, tc.live) {
			t.Errorf("unsafe evidence %+v", tc)
		}
	}
	if childWitnesses(leader, "old", []Proc{shell, child}) != nil || childWitnesses(leader, "boot", []Proc{child}) != nil {
		t.Fatal("accepted unverified leader")
	}
}

func TestChildGroupTimeoutAfterShellExit(t *testing.T) {
	dir := t.TempDir()
	// The child ignores TERM and closes inherited pipes. Bound it independently
	// so a failed test cannot leave a long-running process behind.
	cmd := exec.Command("/bin/sh", "-c", `(trap '' TERM; echo ready >ready; exec /bin/sleep 8) </dev/null >/dev/null 2>&1 & wait`)
	cmd.Dir = dir
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunChildGroup(ctx, cmd) }()
	until := time.Now().Add(4 * time.Second)
	for {
		b, _ := os.ReadFile(filepath.Join(dir, "ready"))
		if strings.TrimSpace(string(b)) == "ready" {
			break
		}
		if time.Now().After(until) {
			cancel()
			t.Fatal("child did not start", <-done)
		}
		time.Sleep(15 * time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if cmd.Process == nil {
		t.Fatal("no shell")
	}
	until = time.Now().Add(time.Second)
	for {
		empty, err := GroupEmpty(cmd.Process.Pid)
		if err != nil {
			t.Fatal(err)
		}
		if empty {
			return
		}
		if time.Now().After(until) {
			t.Fatal("child still running after cancellation")
		}
		time.Sleep(30 * time.Millisecond)
	}
}
