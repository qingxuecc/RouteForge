package dnsmasq

import (
	"fmt"
	"net"
	"net/netip"
	"strings"

	"routeforge/internal/domain"
)

func Render(lan domain.LANConfig, dhcp domain.DHCPConfig) (string, error) {
	prefix, err := netip.ParsePrefix(lan.CIDR)
	if err != nil || !prefix.Addr().Is4() {
		return "", fmt.Errorf("invalid LAN CIDR")
	}
	if !dhcp.Enabled {
		return "", nil
	}
	mask := net.IP(net.CIDRMask(prefix.Bits(), 32)).String()
	lines := []string{
		"# Managed by RouteForge. Do not edit; use RouteForge configuration.",
		"interface=" + lan.BridgeName, "bind-dynamic",
		"dhcp-range=" + dhcp.RangeStart + "," + dhcp.RangeEnd + "," + mask + "," + dhcp.Lease,
		"dhcp-option=option:router," + prefix.Addr().String(),
		"dhcp-option=option:dns-server," + prefix.Addr().String(),
		"domain=" + dhcp.Domain, "local=/" + dhcp.Domain + "/", "domain-needed", "bogus-priv",
	}
	for _, upstream := range dhcp.UpstreamDNS {
		lines = append(lines, "server="+upstream)
	}
	return strings.Join(lines, "\n") + "\n", nil
}
