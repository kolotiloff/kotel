package localagent

import (
	"os/exec"
	"syscall"
)

// cmd.exe parses the raw command tail itself. Go's default argument escaping
// inserts backslashes before quotes, corrupting quoted queries and filenames.
func shellCommand(command string) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + command + `"`}
	return cmd
}
