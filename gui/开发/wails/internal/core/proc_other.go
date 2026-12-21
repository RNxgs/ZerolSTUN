//go:build !windows

package core

import "os/exec"

func startHidden(cmd *exec.Cmd) error {
	return cmd.Start()
}
