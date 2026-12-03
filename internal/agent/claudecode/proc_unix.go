//go:build !windows

package claudecode

import (
	"os/exec"
	"syscall"
	"time"
)

func configureCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}

func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		return
	}
	// Graceful SIGTERM to entire process group first, then SIGKILL.
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	time.AfterFunc(400*time.Millisecond, func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	})
}

func openBrowserURL(url string) {
	_ = exec.Command("xdg-open", url).Start()
}
