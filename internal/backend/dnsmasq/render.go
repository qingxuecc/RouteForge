package dnsmasq

import (
	"fmt"
	"net"
	"net/netip"
	"sort"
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

func RenderSegments(segments []domain.NetworkSegment) (string, error) {
	return RenderSegmentsWithIPv6(segments, domain.DefaultIPv6Config())
}

func RenderSegmentsWithIPv6(segments []domain.NetworkSegment, ipv6 domain.IPv6Config) (string, error) {
	ordered := append([]domain.NetworkSegment(nil), segments...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	lines := []string{"# Managed by RouteForge. Do not edit; use RouteForge configuration.", "bind-dynamic", "domain-needed", "bogus-priv"}
	for _, segment := range ordered {
		if !segment.DHCP.Enabled {
			continue
		}
		prefix, err := netip.ParsePrefix(segment.IPv4CIDR)
		if err != nil || !prefix.Addr().Is4() {
			return "", fmt.Errorf("invalid segment CIDR for %s", segment.ID)
		}
		mask := net.IP(net.CIDRMask(prefix.Bits(), 32)).String()
		tag := segment.BridgeName
		lines = append(lines,
			"interface="+segment.BridgeName,
			"dhcp-range=tag:"+tag+","+segment.DHCP.RangeStart+","+segment.DHCP.RangeEnd+","+mask+","+segment.DHCP.Lease,
			"dhcp-option=tag:"+tag+",option:router,"+prefix.Addr().String(),
			"dhcp-option=tag:"+tag+",option:dns-server,"+prefix.Addr().String(),
			"domain="+segment.DHCP.Domain,
			"local=/"+segment.DHCP.Domain+"/",
		)
		for _, upstream := range segment.DHCP.UpstreamDNS {
			lines = append(lines, "server="+upstream)
		}
	}
	bySegment := make(map[string]domain.IPv6SegmentConfig, len(ipv6.Segments))
	for _, config := range ipv6.Segments {
		bySegment[config.SegmentID] = config
	}
	raEnabled := false
	for _, segment := range ordered {
		config, exists := bySegment[segment.ID]
		if !exists || config.Mode == domain.IPv6SegmentDisabled {
			continue
		}
		mode := "ra-only"
		if config.AddressMode == domain.IPv6Stateless {
			mode = "ra-stateless"
		} else if config.AddressMode == domain.IPv6Stateful {
			mode = "slaac"
		}
		if !raEnabled {
			lines = append(lines, "enable-ra")
			raEnabled = true
		}
		lines = append(lines, "dhcp-range=tag:"+segment.BridgeName+",::,constructor:"+segment.BridgeName+","+mode+",64,12h")
		if len(config.RDNSS) > 0 {
			lines = append(lines, "dhcp-option=tag:"+segment.BridgeName+",option6:dns-server,["+strings.Join(config.RDNSS, "],[")+"]")
		}
	}
	return strings.Join(lines, "\n") + "\n", nil
}
