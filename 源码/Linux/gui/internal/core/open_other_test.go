//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOpenHelpersUseXDGOpen(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "calls.txt")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"" + logFile + "\"\n"
	stubPath := filepath.Join(dir, "xdg-open")
	if err := os.WriteFile(stubPath, []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	openTarget(filepath.Join(dir, "logs"))
	if err := openExternal("https://example.com/help"); err != nil {
		t.Fatalf("openExternal: %v", err)
	}
	showInFolder(filepath.Join(dir, "data", "file.log"))

	want := []string{
		filepath.Join(dir, "logs"),
		"https://example.com/help",
		filepath.Join(dir, "data"),
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, _ := os.ReadFile(logFile)
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		if len(lines) >= len(want) {
			for i, w := range want {
				if lines[i] != w {
					t.Fatalf("xdg-open call %d = %q, want %q", i, lines[i], w)
				}
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("xdg-open was not called as expected; got %q", string(raw))
		}
		time.Sleep(20 * time.Millisecond)
	}
}
