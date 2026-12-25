package dns

import (
	"crypto/rand"
	"encoding/binary"
	"net"
	"strings"
	"time"
)

var Servers = []string{"223.5.5.5", "119.29.29.29"}

func encodeName(name string) []byte {
	name = strings.TrimSuffix(name, ".")
	var out []byte
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 {
			continue
		}
		out = append(out, byte(len(label)))
		out = append(out, []byte(label)...)
	}
	out = append(out, 0)
	return out
}

func buildQuery(name string, id uint16) []byte {
	buf := make([]byte, 12)
	binary.BigEndian.PutUint16(buf[0:2], id)
	binary.BigEndian.PutUint16(buf[2:4], 0x0100)
	binary.BigEndian.PutUint16(buf[4:6], 1)
	buf = append(buf, encodeName(name)...)
	tail := make([]byte, 4)
	binary.BigEndian.PutUint16(tail[0:2], 1)
	binary.BigEndian.PutUint16(tail[2:4], 1)
	return append(buf, tail...)
}

func skipName(data []byte, offset int) int {
	for offset < len(data) {
		l := int(data[offset])
		if l == 0 {
			return offset + 1
		}
		if l&0xc0 == 0xc0 {
			return offset + 2
		}
		offset += 1 + l
	}
	return len(data)
}

func parseResponse(data []byte, id uint16) []string {
	if len(data) < 12 {
		return nil
	}
	if binary.BigEndian.Uint16(data[0:2]) != id {
		return nil
	}
	flags := binary.BigEndian.Uint16(data[2:4])
	if flags&0x8000 == 0 || flags&0x000f != 0 {
		return nil
	}
	qd := int(binary.BigEndian.Uint16(data[4:6]))
	an := int(binary.BigEndian.Uint16(data[6:8]))
	offset := 12
	for i := 0; i < qd; i++ {
		offset = skipName(data, offset) + 4
	}
	var ips []string
	for i := 0; i < an && offset+10 <= len(data); i++ {
		offset = skipName(data, offset)
		if offset+10 > len(data) {
			break
		}
		typ := binary.BigEndian.Uint16(data[offset : offset+2])
		klass := binary.BigEndian.Uint16(data[offset+2 : offset+4])
		rdlen := int(binary.BigEndian.Uint16(data[offset+8 : offset+10]))
		rdStart := offset + 10
		if typ == 1 && klass == 1 && rdlen == 4 && rdStart+4 <= len(data) {
			ips = append(ips, net.IPv4(data[rdStart], data[rdStart+1], data[rdStart+2], data[rdStart+3]).String())
		}
		offset = rdStart + rdlen
	}
	return ips
}

func queryA(domain, server string, timeout time.Duration) []string {
	conn, err := net.DialTimeout("udp", net.JoinHostPort(server, "53"), timeout)
	if err != nil {
		return nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	var b [2]byte
	_, _ = rand.Read(b[:])
	id := binary.BigEndian.Uint16(b[:])
	if _, err := conn.Write(buildQuery(domain, id)); err != nil {
		return nil
	}
	buf := make([]byte, 2048)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return nil
		}
		if ips := parseResponse(buf[:n], id); len(ips) > 0 {
			return ips
		}
	}
}

// ResolveA 先问 223.5.5.5 / 119.29.29.29，失败再回退系统解析器。
func ResolveA(domain string, servers ...string) ([]string, string) {
	if len(servers) == 0 {
		servers = Servers
	}
	for _, server := range servers {
		if ips := queryA(domain, server, 2500*time.Millisecond); len(ips) > 0 {
			return ips, server
		}
	}
	if ips, err := net.LookupHost(domain); err == nil {
		var out []string
		for _, ip := range ips {
			if v4 := net.ParseIP(ip).To4(); v4 != nil {
				out = append(out, v4.String())
			}
		}
		if len(out) > 0 {
			return out, "system"
		}
	}
	return nil, ""
}
