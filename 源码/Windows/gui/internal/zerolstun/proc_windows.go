//go:build windows

package zerolstun

import (
	"os/exec"
	"syscall"
)

// hideWindow 让子进程（zerolstun.exe natprobe）不弹出黑色控制台窗口。
// CreationFlags 0x08000000 = CREATE_NO_WINDOW。
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
