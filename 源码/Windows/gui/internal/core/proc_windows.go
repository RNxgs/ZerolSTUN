//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

func startHidden(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Start()
}
