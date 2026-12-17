//go:build windows

package proc

import (
	"os/exec"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

// ConfigureCmd hides console windows when running agent CLIs on Windows.
func ConfigureCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

// KillProcessTree terminates the subprocess and all its descendants on Windows.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	tk := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	tk.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	_ = tk.Run()
}

// OpenBrowserURL opens a URL in the user's default browser on Windows.
func OpenBrowserURL(url string) {
	c := exec.Command("cmd", "/c", "start", "", url)
	ConfigureCmd(c)
	_ = c.Start()
}
