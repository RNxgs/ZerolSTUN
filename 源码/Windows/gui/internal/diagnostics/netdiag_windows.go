//go:build windows

package diagnostics

func networkDiagnostics() string {
	return "== ipconfig /all ==\n" + runCommand("ipconfig", "/all") + "\n== route print -4 ==\n" + runCommand("route", "print", "-4")
}
