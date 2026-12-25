//go:build linux

package engine

import (
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestKillProcessTree(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	pid := cmd.Process.Pid
	if pgid, err := syscall.Getpgid(pid); err != nil || pgid != pid {
		killProcessTree(pid)
		t.Fatalf("Getpgid(%d) = %d, %v; want own process group", pid, pgid, err)
	}
	killProcessTree(pid)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("process still alive after killProcessTree")
	}
}
