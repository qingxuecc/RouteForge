package nftables

import (
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"routeforge/internal/domain"
)

type RenderInput struct {
	LAN            domain.LANConfig
	WANInterfaceID string
	WANIfName      string
	Docker         domain.DockerInventory
	PortForwards   []domain.PortForward
}

var interfaceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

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
	if !interfaceNamePattern.MatchString(input.LAN.BridgeName) || !interfaceNamePattern.MatchString(input.WANIfName) {
		return "", fmt.Errorf("LAN and WAN interface names must be valid Linux interface names")
	}
	dockerNetworks, err := normalizedDockerNetworks(input.Docker)
	if err != nil {
		return "", err
	}
	dockerBridges := make([]string, 0, len(dockerNetworks))
	for _, network := range dockerNetworks {
		dockerBridges = append(dockerBridges, network.InterfaceName)
	}
	portForwardFilter, portForwardNAT, err := renderPortForwards(input, prefix, dockerNetworks)
	if err != nil {
		return "", err
	}

	zoneMembers := map[domain.ZoneID][]string{
		domain.ZoneLAN:    {input.LAN.BridgeName},
		domain.ZoneDocker: dockerBridges,
		domain.ZoneWAN:    {input.WANIfName},
	}
	forwardRules := renderZoneForwardRules(zoneMembers, domain.ZoneActionAccept) + portForwardFilter + renderZoneForwardRules(zoneMembers, domain.ZoneActionDrop)
	// Bind the deny boundary to managed interfaces, not a discovery snapshot.
	// Newly created/custom Docker bridges must be protected before discovery or
	// another ChangeSet runs. Unrelated traffic between unmanaged ports is left alone.
	forwardRules += fmt.Sprintf("    iifname %q drop comment \"routeforge:wan-boundary-deny\"\n", input.WANIfName)
	forwardRules += fmt.Sprintf("    iifname != %q oifname %q drop comment \"routeforge:lan-boundary-deny\"\n", input.LAN.BridgeName, input.LAN.BridgeName)
	prerouting := ""
	if portForwardNAT != "" {
		prerouting = fmt.Sprintf(`  chain prerouting {
    type nat hook prerouting priority dstnat - 10; policy accept;
%s  }
`, portForwardNAT)
	}

	return fmt.Sprintf(`table inet routeforge_filter {
  chain input {
    type filter hook input priority filter; policy accept;
    ct state established,related accept comment "routeforge:input-established"
    iifname "%[1]s" udp dport { 53, 67 } accept comment "routeforge:lan-services-udp"
    iifname "%[1]s" tcp dport { 53, 80, 443 } accept comment "routeforge:lan-services-tcp"
    iifname "%[1]s" drop comment "routeforge:zone-lan-input-deny"
    iifname "%[2]s" drop comment "routeforge:zone-wan-input-deny"
  }
  chain forward {
    type filter hook forward priority filter + 10; policy accept;
    ct state established,related accept comment "routeforge:established"
%[4]s  }
}
table ip routeforge_nat {
%[5]s  chain postrouting {
    type nat hook postrouting priority srcnat; policy accept;
    oifname "%[2]s" ip saddr %[3]s masquerade comment "routeforge:lan-masquerade"
  }
}
`, input.LAN.BridgeName, input.WANIfName, prefix.Masked(), forwardRules, prerouting), nil
}

func renderZoneForwardRules(members map[domain.ZoneID][]string, action domain.ZoneAction) string {
	var result strings.Builder
	for _, policy := range domain.DefaultZoneForwardPolicies() {
		if policy.Action != action {
			continue
		}
		source := members[policy.Source]
		destination := members[policy.Destination]
		if len(source) == 0 || len(destination) == 0 {
			continue
		}
		comment := fmt.Sprintf("routeforge:zone-%s-%s", policy.Source, policy.Destination)
		if policy.Action == domain.ZoneActionDrop {
			comment += "-deny"
		}
		result.WriteString(fmt.Sprintf("    iifname %s oifname %s %s comment %q\n",
			nftInterfaceExpression(source), nftInterfaceExpression(destination), policy.Action, comment))
	}
	return result.String()
}

func normalizedDockerNetworks(inventory domain.DockerInventory) ([]domain.DockerNetwork, error) {
	if !inventory.Available {
		return []domain.DockerNetwork{}, nil
	}
	byInterface := make(map[string]domain.DockerNetwork)
	for _, network := range inventory.Networks {
		if network.Driver != "bridge" || network.InterfaceName == "" {
			continue
		}
		if !interfaceNamePattern.MatchString(network.InterfaceName) {
			return nil, fmt.Errorf("invalid Docker bridge interface name %q", network.InterfaceName)
		}
		byInterface[network.InterfaceName] = network
	}
	interfaces := make([]string, 0, len(byInterface))
	for name := range byInterface {
		interfaces = append(interfaces, name)
	}
	sort.Strings(interfaces)
	result := make([]domain.DockerNetwork, 0, len(interfaces))
	for _, name := range interfaces {
		result = append(result, byInterface[name])
	}
	return result, nil
}

func nftInterfaceExpression(values []string) string {
	if len(values) == 1 {
		return fmt.Sprintf("%q", values[0])
	}
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = fmt.Sprintf("%q", value)
	}
	return "{ " + strings.Join(quoted, ", ") + " }"
}
