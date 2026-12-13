package supervisor

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kolotiloff/agent-messenger/internal/platform"
)

// Use the test binary for every platform, including Windows runners without a
// POSIX shell. A descendant intentionally inherits the parent's process group.
func idleFixture() *exec.Cmd {
	return exec.Command(os.Args[0], "--fixture-idle")
}

func runProcessFixture() error {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--fixture-idle":
			time.Sleep(30 * time.Second)
			return nil
		case "--fixture-parent":
			child := idleFixture()
			if err := child.Start(); err != nil {
				return err
			}
			_ = child.Process.Release()
			if _, err := fmt.Fprintln(os.Stdout, "READY"); err != nil {
				return err
			}
			_, err := io.Copy(io.Discard, os.Stdin)
			return err
		}
	}
	root := os.Getenv("MESSENGER_TEST_ADAPTER_DIR")
	write := func(file, value string) error { return os.WriteFile(filepath.Join(root, file), []byte(value), 0600) }
	if err := write("argv.txt", strings.Join(os.Args[1:], "\n")+"\n"); err != nil {
		return err
	}
	if err := write("env.txt", os.Getenv("CLAUDE_CONFIG_DIR")); err != nil {
		return err
	}
	if err := write("ready", "ok"); err != nil {
		return err
	}
	id := ""
	args := os.Args[1:]
	for i, arg := range args {
		if (arg == "--resume" || arg == "resume") && i+1 < len(args) {
			id = args[i+1]
		} else if strings.HasPrefix(arg, "--resume=") {
			id = strings.TrimPrefix(arg, "--resume=")
		}
	}
	hold := os.Getenv("MESSENGER_TEST_ADAPTER_HOLD") != ""
	if hold {
		if err := write("pid", fmt.Sprint(os.Getpid())); err != nil {
			return err
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]string{"type": "system", "subtype": "init", "session_id": id}); err != nil {
		return err
	}
	if hold {
		time.Sleep(30 * time.Second)
	}
	return nil
}

func adapterFixture(t *testing.T, root string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MESSENGER_TEST_ADAPTER_DIR", root)
	return exe
}

// The parent waits until its caller has observed it and recorded what it
// needs. Closing stdin replaces a timing assumption about parent lifetime.
func startParentFixture(t *testing.T) (platform.Observation, func()) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "--fixture-parent")
	if err := platform.SetNewGroup(cmd); err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := platform.StartGroup(cmd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = stdin.Close()
			_ = cmd.Wait()
		}
	})
	var ready string
	if _, err := fmt.Fscanln(stdout, &ready); err != nil || ready != "READY" {
		t.Fatalf("parent readiness %q: %v", ready, err)
	}
	obs, err := platform.ReadObservation(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = platform.SignalGroup(obs.PGID) })
	return obs, func() {
		if err := stdin.Close(); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
}
