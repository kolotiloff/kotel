package platform

import (
	"context"
	"os/exec"
	"runtime"
	"time"
)

// RunChildGroup runs a short-lived command created with exec.Command. It owns
// its pipes and joins Wait before the caller inspects output or removes files.
// Reserved task workers use their own observation and receipt protocol instead.
func RunChildGroup(ctx context.Context, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	HideConsole(cmd)
	if err := SetNewGroup(cmd); err != nil {
		return err
	}
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 2 * time.Second
	}
	if err := StartGroup(cmd); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		defer GroupEmpty(cmd.Process.Pid)
	}
	obs, _ := ReadObservation(cmd.Process.Pid)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		cleanup := childCleanup(obs)
		if owned, e := OwnsObservation(obs); e == nil && owned {
			if SignalGroup(obs.PGID) == nil && cleanup != nil {
				defer cleanup(time.Now().Add(2 * time.Second))
			}
		} else {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			if ForceOwnedGroup(obs) != nil {
				_ = cmd.Process.Kill()
			}
			<-done
		}
		return ctx.Err()
	}
}
