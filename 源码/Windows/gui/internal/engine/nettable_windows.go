//go:build windows

package engine

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type tcpConnInfo struct {
	localPort int
	remoteIP  string
}

// establishedTCPConns 用 netstat 列出当前 ESTABLISHED 的 TCP 连接（Windows）。
func establishedTCPConns() ([]tcpConnInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "netstat", "-ano", "-p", "TCP")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var res []tcpConnInfo
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Fields(strings.TrimSpace(line))
		if len(parts) < 5 || parts[0] != "TCP" || parts[3] != "ESTABLISHED" {
			continue
		}
		li := strings.LastIndex(parts[1], ":")
		if li < 0 {
			continue
		}
		localPort, _ := strconv.Atoi(parts[1][li+1:])
		if localPort <= 0 {
			continue
		}
		ri := strings.LastIndex(parts[2], ":")
		if ri < 0 {
			continue
		}
		res = append(res, tcpConnInfo{localPort: localPort, remoteIP: parts[2][:ri]})
	}
	return res, nil
}
