//go:build !windows

package core

import (
	"os/exec"
	"path/filepath"
)

// openTarget 用桌面默认程序打开目录或文件（Linux 桌面走 xdg-open）。
func openTarget(target string) {
	_ = startHidden(exec.Command("xdg-open", target))
}

// showInFolder 打开文件所在目录；Linux 桌面没有统一的“选中文件”入口，直接打开目录。
func showInFolder(file string) {
	_ = startHidden(exec.Command("xdg-open", filepath.Dir(file)))
}

func openExternal(url string) error {
	return startHidden(exec.Command("xdg-open", url))
}
