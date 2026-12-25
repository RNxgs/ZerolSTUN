//go:build !windows

package diagnostics

func networkDiagnostics() string {
	return "== ip addr ==\n" + runCommand("ip", "addr") + "\n== ip route ==\n" + runCommand("ip", "route")
}
