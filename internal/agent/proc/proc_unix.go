//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
	"time"
)

// ConfigureCmd configures a subprocess to run in its own process group on Unix
// so cancelling a turn terminates all child processes cleanly.
func ConfigureCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}

// KillProcessTree sends SIGTERM followed by SIGKILL to the subprocess group.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	time.AfterFunc(400*time.Millisecond, func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	})
}

// OpenBrowserURL opens a URL in the user's default browser on Linux/macOS.
func OpenBrowserURL(url string) {
	_ = exec.Command("xdg-open", url).Start()
}
