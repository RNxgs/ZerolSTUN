//go:build !windows

package engine

import (
	"os/exec"
	"syscall"
)

// hideWindow 在非 Windows 上没有黑框问题；把内核放进独立进程组，便于最后强制结束整组。
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
