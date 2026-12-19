package engine

import "net"

type ifaceAddr struct {
	family   string
	address  string
	internal bool
}

func netInterfaces() (map[string][]ifaceAddr, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := map[string][]ifaceAddr{}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		var list []ifaceAddr
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				list = append(list, ifaceAddr{
					family:   "IPv4",
					address:  v4.String(),
					internal: v4.IsLoopback() || iface.Flags&net.FlagLoopback != 0,
				})
			}
		}
		out[iface.Name] = list
	}
	return out, nil
}
