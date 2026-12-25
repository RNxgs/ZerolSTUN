package region

import (
	"encoding/binary"
	"os"
	"strings"
)

const (
	headerLength  = 256
	vectorCols    = 256
	vectorSize    = 8
	ipv4IndexSize = 14
)

type Searcher struct {
	buffer []byte
}

func New(file string) *Searcher {
	data, err := os.ReadFile(file)
	if err != nil {
		return &Searcher{}
	}
	return &Searcher{buffer: data}
}

func (s *Searcher) Available() bool {
	return len(s.buffer) > headerLength
}

func parseIPv4(ip string) []byte {
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return nil
	}
	out := make([]byte, 4)
	for i, part := range parts {
		n := 0
		if part == "" {
			return nil
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return nil
			}
			n = n*10 + int(r-'0')
			if n > 255 {
				return nil
			}
		}
		out[i] = byte(n)
	}
	return out
}

func compareSub(input []byte, buf []byte, offset int) int {
	j := offset + 3
	for i := 0; i < 4; i++ {
		a := input[i]
		b := buf[j]
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		j--
	}
	return 0
}

func (s *Searcher) Search(ip string) string {
	if !s.Available() {
		return ""
	}
	input := parseIPv4(ip)
	if input == nil {
		return ""
	}
	buf := s.buffer
	idx := headerLength + (int(input[0])*vectorCols+int(input[1]))*vectorSize
	if idx+vectorSize > len(buf) {
		return ""
	}
	sPtr := binary.LittleEndian.Uint32(buf[idx : idx+4])
	ePtr := binary.LittleEndian.Uint32(buf[idx+4 : idx+8])
	if sPtr == 0 || ePtr == 0 {
		return ""
	}
	low := 0
	high := int((ePtr - sPtr) / ipv4IndexSize)
	dataLen := 0
	dataPtr := uint32(0)
	for low <= high {
		mid := (low + high) >> 1
		ptr := int(sPtr) + mid*ipv4IndexSize
		if ptr+ipv4IndexSize > len(buf) {
			break
		}
		cmpStart := compareSub(input, buf, ptr)
		if cmpStart < 0 {
			high = mid - 1
		} else {
			cmpEnd := compareSub(input, buf, ptr+4)
			if cmpEnd > 0 {
				low = mid + 1
			} else {
				dataLen = int(binary.LittleEndian.Uint16(buf[ptr+8 : ptr+10]))
				dataPtr = binary.LittleEndian.Uint32(buf[ptr+10 : ptr+14])
				break
			}
		}
	}
	if dataLen == 0 || int(dataPtr)+dataLen > len(buf) {
		return ""
	}
	return string(buf[dataPtr : int(dataPtr)+dataLen])
}

func Format(region string) string {
	if region == "" {
		return "—"
	}
	parts := strings.Split(region, "|")
	for len(parts) < 5 {
		parts = append(parts, "")
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	country, province, city, extra := parts[0], parts[1], parts[2], parts[3]
	if country == "" || country == "0" {
		return "—"
	}
	if country == "Reserved" {
		return "内网/保留"
	}
	location := ""
	if country == "中国" {
		for _, item := range []string{province, city} {
			if item != "" && item != "0" && !strings.HasSuffix(location, item) {
				location += item
			}
		}
		if location == "" {
			location = "中国"
		}
	} else {
		var list []string
		for _, x := range []string{country, province, city} {
			if x != "" && x != "0" {
				list = append(list, x)
			}
		}
		location = strings.Join(list, " ")
	}
	isp := ""
	if extra != "" && extra != "0" {
		if strings.HasSuffix(extra, "区") || strings.HasSuffix(extra, "县") || strings.HasSuffix(extra, "旗") {
			if !strings.HasSuffix(location, extra) {
				location += extra
			}
		} else {
			isp = extra
		}
	}
	if isp != "" {
		return location + " · " + isp
	}
	return location
}
