//go:build windows

package core

import (
	"os"
	"os/exec"
)

func openTarget(target string) {
	if st, err := os.Stat(target); err == nil && st.IsDir() {
		cmd := exec.Command("explorer", target)
		_ = startHidden(cmd)
		return
	}
	cmd := exec.Command("cmd", "/c", "start", "", target)
	_ = startHidden(cmd)
}

func showInFolder(file string) {
	cmd := exec.Command("explorer", "/select,"+file)
	_ = startHidden(cmd)
}

func openExternal(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	return startHidden(cmd)
}
