//go:build linux

package engine

import (
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type tcpConnInfo struct {
	localPort int
	remoteIP  string
}

// establishedTCPConns 从 /proc/net/tcp 读取 ESTABLISHED 的 TCP 连接（Linux，不依赖 netstat）。
// 每行形如：0: 0100007F:1F90 0100007F:9C40 01 ...；st=01 表示 ESTABLISHED，地址为小端 IPv4 十六进制。
func establishedTCPConns() ([]tcpConnInfo, error) {
	b, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return nil, err
	}
	var res []tcpConnInfo
	for i, line := range strings.Split(string(b), "\n") {
		if i == 0 {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 || f[3] != "01" {
			continue
		}
		_, lp, err := splitProcNetAddr(f[1])
		if err != nil {
			continue
		}
		rip, _, err := splitProcNetAddr(f[2])
		if err != nil {
			continue
		}
		res = append(res, tcpConnInfo{localPort: lp, remoteIP: rip.String()})
	}
	return res, nil
}

func splitProcNetAddr(s string) (net.IP, int, error) {
	host, portHex, ok := strings.Cut(s, ":")
	if !ok || len(host) != 8 {
		return nil, 0, fmt.Errorf("bad /proc/net/tcp address %q", s)
	}
	raw, err := hex.DecodeString(host)
	if err != nil {
		return nil, 0, err
	}
	port, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil {
		return nil, 0, err
	}
	return net.IPv4(raw[3], raw[2], raw[1], raw[0]), int(port), nil
}
