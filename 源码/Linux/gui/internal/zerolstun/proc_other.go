//go:build !windows

package zerolstun

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
