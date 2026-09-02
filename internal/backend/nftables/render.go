package nftables

import (
	"fmt"
	"net/netip"

	"routeforge/internal/domain"
)

type RenderInput struct {
	LAN       domain.LANConfig
	WANIfName string
}

// Render produces only the two RouteForge-owned tables. The executor must
// validate then atomically load this text; it must never flush global rules.
func Render(input RenderInput) (string, error) {
	prefix, err := netip.ParsePrefix(input.LAN.CIDR)
	if err != nil || !prefix.Addr().Is4() {
		return "", fmt.Errorf("invalid LAN CIDR")
	}
	if input.WANIfName == "" {
		return "", fmt.Errorf("WAN ifname is required")
	}
	return fmt.Sprintf(`table inet routeforge_filter {
  chain input {
    type filter hook input priority filter; policy accept;
    iifname "%[1]s" tcp dport { 53, 67, 80, 443 } accept comment "routeforge:lan-services"
    iifname "%[2]s" drop comment "routeforge:wan-input-deny"
  }
  chain forward {
    type filter hook forward priority filter; policy accept;
    ct state established,related accept comment "routeforge:established"
    iifname "%[1]s" oifname "%[2]s" accept comment "routeforge:lan-wan"
    iifname "%[2]s" oifname "%[1]s" drop comment "routeforge:wan-lan-deny"
  }
}
table ip routeforge_nat {
  chain postrouting {
    type nat hook postrouting priority srcnat; policy accept;
    oifname "%[2]s" ip saddr %[3]s masquerade comment "routeforge:lan-masquerade"
  }
}
`, input.LAN.BridgeName, input.WANIfName, prefix.Masked()), nil
}
