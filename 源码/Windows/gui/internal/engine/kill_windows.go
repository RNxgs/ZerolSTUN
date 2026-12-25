//go:build windows

package engine

import (
	"context"
	"os/exec"
	"strconv"
	"time"
)

func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	hideWindow(cmd)
	_ = cmd.Run()
}
