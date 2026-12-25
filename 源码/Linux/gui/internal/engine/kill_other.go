//go:build !windows

package engine

import "syscall"

// killProcessTree 结束内核子进程。Linux 上子进程由 hideWindow 放进独立进程组，
// 负 pid 的 SIGKILL 会连同其子进程一并结束。
func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
