//go:build linux

package engine

import "testing"

func TestSplitProcNetAddr(t *testing.T) {
	cases := []struct {
		in   string
		ip   string
		port int
	}{
		{"0100007F:1F90", "127.0.0.1", 8080},
		{"0201A8C0:0050", "192.168.1.2", 80},
		{"00000000:3478", "0.0.0.0", 0x3478},
	}
	for _, c := range cases {
		ip, port, err := splitProcNetAddr(c.in)
		if err != nil {
			t.Fatalf("splitProcNetAddr(%q): %v", c.in, err)
		}
		if ip.String() != c.ip || port != c.port {
			t.Errorf("splitProcNetAddr(%q) = %s:%d, want %s:%d", c.in, ip, port, c.ip, c.port)
		}
	}
	if _, _, err := splitProcNetAddr("bad"); err == nil {
		t.Fatal("expected error for malformed address")
	}
}
