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
	LAN             domain.LANConfig
	Segments        []domain.NetworkSegment
	WANInterfaceID  string
	WANIfName       string
	Docker          domain.DockerInventory
	PortForwards    []domain.PortForward
	TrafficRules    []domain.TrafficRule
	WireGuard       []domain.WireGuardTunnel
	Uplinks         []domain.Uplink
	UplinkIfNames   map[string]string
	WANGroups       []domain.WANGroup
	RoutingPolicies []domain.RoutingPolicy
	QoSPolicies     []domain.QoSPolicy
}

var interfaceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

// Render produces only the two RouteForge-owned tables. The executor must
// validate then atomically load this text; it must never flush global rules.
func Render(input RenderInput) (string, error) {
	lan, segments, err := normalizedSegments(input)
	if err != nil {
		return "", err
	}
	prefix, err := netip.ParsePrefix(lan.CIDR)
	if err != nil || !prefix.Addr().Is4() {
		return "", fmt.Errorf("invalid LAN CIDR")
	}
	if input.WANIfName == "" {
		return "", fmt.Errorf("WAN ifname is required")
	}
	wanNames := []string{input.WANIfName}
	for _, name := range input.UplinkIfNames {
		if !interfaceNamePattern.MatchString(name) {
			return "", fmt.Errorf("uplink interface name %q is invalid", name)
		}
		wanNames = append(wanNames, name)
	}
	wanNames = uniqueSorted(wanNames)
	if !interfaceNamePattern.MatchString(lan.BridgeName) || !interfaceNamePattern.MatchString(input.WANIfName) {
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
		domain.ZoneLAN:    {},
		domain.ZoneGuest:  {},
		domain.ZoneDocker: dockerBridges,
		domain.ZoneWAN:    wanNames,
		domain.ZoneVPN:    {},
	}
	masqueradePrefixes := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment.Kind == domain.SegmentGuest {
			zoneMembers[domain.ZoneGuest] = append(zoneMembers[domain.ZoneGuest], segment.BridgeName)
		} else {
			zoneMembers[domain.ZoneLAN] = append(zoneMembers[domain.ZoneLAN], segment.BridgeName)
		}
		segmentPrefix, _ := netip.ParsePrefix(segment.IPv4CIDR)
		masqueradePrefixes = append(masqueradePrefixes, segmentPrefix.Masked().String())
	}
	sort.Strings(masqueradePrefixes)
	for _, tunnel := range input.WireGuard {
		zoneMembers[domain.ZoneVPN] = append(zoneMembers[domain.ZoneVPN], tunnel.InterfaceName)
		for _, address := range tunnel.Addresses {
			if wgPrefix, parseErr := netip.ParsePrefix(address); parseErr == nil && wgPrefix.Addr().Is4() {
				masqueradePrefixes = append(masqueradePrefixes, wgPrefix.Masked().String())
			}
		}
	}
	trafficInput, trafficForward, err := renderTrafficRules(input.TrafficRules, zoneMembers)
	if err != nil {
		return "", err
	}
	sort.Strings(masqueradePrefixes)
	forwardRules := trafficForward + renderZoneForwardRules(zoneMembers, domain.ZoneActionAccept) + renderWireGuardForwardRules(input.WireGuard, zoneMembers) + portForwardFilter + renderZoneForwardRules(zoneMembers, domain.ZoneActionDrop)
	// Bind the deny boundary to managed interfaces, not a discovery snapshot.
	// Newly created/custom Docker bridges must be protected before discovery or
	// another ChangeSet runs. Unrelated traffic between unmanaged ports is left alone.
	for _, wanName := range wanNames {
		forwardRules += fmt.Sprintf("    iifname %q drop comment \"routeforge:wan-boundary-deny\"\n", wanName)
	}
	for _, segment := range segments {
		forwardRules += fmt.Sprintf("    iifname != %q oifname %q drop comment \"routeforge:%s-boundary-deny\"\n", segment.BridgeName, segment.BridgeName, segment.ID)
	}
	prerouting := ""
	if portForwardNAT != "" {
		prerouting = fmt.Sprintf(`  chain prerouting {
    type nat hook prerouting priority dstnat - 10; policy accept;
%s  }
`, portForwardNAT)
	}

	policyTable := renderPolicyTable(input, segments)
	return fmt.Sprintf(`table inet routeforge_filter {
  chain input {
    type filter hook input priority filter; policy accept;
    ct state established,related accept comment "routeforge:input-established"
%[1]s%[2]s
  }
  chain forward {
    type filter hook forward priority filter + 10; policy accept;
    ct state established,related accept comment "routeforge:established"
%[3]s  }
}
table ip routeforge_nat {
%[4]s  chain postrouting {
    type nat hook postrouting priority srcnat; policy accept;
    oifname %[5]s ip saddr %[6]s masquerade comment "routeforge:lan-masquerade"
  }
}
%[7]s`, renderWANIPv6InputRules(wanNames)+trafficInput+renderSegmentInputRules(segments)+renderWireGuardInputRules(input.WireGuard, wanNames), renderWANInputDeny(wanNames), forwardRules, prerouting, nftInterfaceExpression(wanNames), nftAddressExpression(masqueradePrefixes), policyTable), nil
}

func renderWANIPv6InputRules(wanNames []string) string {
	const essentialTypes = "{ destination-unreachable, packet-too-big, time-exceeded, parameter-problem, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert }"
	var result strings.Builder
	for _, wan := range wanNames {
		result.WriteString(fmt.Sprintf("    iifname %q meta l4proto ipv6-icmp icmpv6 type %s accept comment %q\n", wan, essentialTypes, "routeforge:wan-essential-icmpv6"))
		result.WriteString(fmt.Sprintf("    iifname %q meta nfproto ipv6 udp sport 547 udp dport 546 accept comment %q\n", wan, "routeforge:wan-dhcpv6-client"))
	}
	return result.String()
}

func renderWireGuardInputRules(tunnels []domain.WireGuardTunnel, wanNames []string) string {
	var result strings.Builder
	for _, tunnel := range tunnels {
		for _, wan := range wanNames {
			result.WriteString(fmt.Sprintf("    iifname %q udp dport %d accept comment %q\n", wan, tunnel.ListenPort, "routeforge:wireguard-"+tunnel.ID))
		}
	}
	return result.String()
}

func renderWANInputDeny(wanNames []string) string {
	var result strings.Builder
	for _, wan := range wanNames {
		result.WriteString(fmt.Sprintf("    iifname %q drop comment \"routeforge:zone-wan-input-deny\"\n", wan))
	}
	return result.String()
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func renderWireGuardForwardRules(tunnels []domain.WireGuardTunnel, members map[domain.ZoneID][]string) string {
	var result strings.Builder
	for _, tunnel := range tunnels {
		allowed := make(map[domain.ZoneID]bool, len(tunnel.AllowedZones))
		for _, zone := range tunnel.AllowedZones {
			allowed[zone] = true
		}
		result.WriteString(fmt.Sprintf("    iifname %q oifname %q accept comment %q\n", tunnel.InterfaceName, members[domain.ZoneWAN][0], "routeforge:vpn-wan"))
		for _, zone := range []domain.ZoneID{domain.ZoneLAN, domain.ZoneGuest, domain.ZoneDocker} {
			if len(members[zone]) == 0 {
				continue
			}
			action := domain.ZoneActionDrop
			if allowed[zone] {
				action = domain.ZoneActionAccept
			}
			result.WriteString(fmt.Sprintf("    iifname %q oifname %s %s comment %q\n", tunnel.InterfaceName, nftInterfaceExpression(members[zone]), action, "routeforge:vpn-"+string(zone)))
			result.WriteString(fmt.Sprintf("    iifname %s oifname %q drop comment %q\n", nftInterfaceExpression(members[zone]), tunnel.InterfaceName, "routeforge:"+string(zone)+"-vpn-deny"))
		}
	}
	return result.String()
}

func normalizedSegments(input RenderInput) (domain.LANConfig, []domain.NetworkSegment, error) {
	if len(input.Segments) == 0 {
		prefix, err := netip.ParsePrefix(input.LAN.CIDR)
		if err != nil || !prefix.Addr().Is4() {
			return domain.LANConfig{}, nil, fmt.Errorf("invalid LAN CIDR")
		}
		segment := domain.NetworkSegment{ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: input.LAN.BridgeName, IPv4CIDR: input.LAN.CIDR}
		return input.LAN, []domain.NetworkSegment{segment}, nil
	}
	segments := append([]domain.NetworkSegment(nil), input.Segments...)
	sort.Slice(segments, func(i, j int) bool { return segments[i].ID < segments[j].ID })
	var lan domain.LANConfig
	for _, segment := range segments {
		prefix, err := netip.ParsePrefix(segment.IPv4CIDR)
		if err != nil || !prefix.Addr().Is4() || !interfaceNamePattern.MatchString(segment.BridgeName) {
			return domain.LANConfig{}, nil, fmt.Errorf("invalid network segment %s", segment.ID)
		}
		if segment.ID == "lan" && segment.Kind == domain.SegmentLAN {
			lan = domain.LANConfig{BridgeName: segment.BridgeName, CIDR: segment.IPv4CIDR}
		}
	}
	if lan.BridgeName == "" {
		return domain.LANConfig{}, nil, fmt.Errorf("default LAN segment is required")
	}
	return lan, segments, nil
}

func renderSegmentInputRules(segments []domain.NetworkSegment) string {
	var result strings.Builder
	for _, segment := range segments {
		if segment.Kind == domain.SegmentLAN {
			result.WriteString(fmt.Sprintf("    iifname %q accept comment %q\n", segment.BridgeName, "routeforge:zone-lan-input-accept"))
			continue
		}
		zone := string(segment.Kind)
		result.WriteString(fmt.Sprintf("    iifname %q meta l4proto ipv6-icmp accept comment %q\n", segment.BridgeName, "routeforge:"+segment.ID+"-icmpv6"))
		result.WriteString(fmt.Sprintf("    iifname %q udp dport { 53, 67 } accept comment %q\n", segment.BridgeName, "routeforge:"+segment.ID+"-services-udp"))
		if segment.Kind == domain.SegmentGuest {
			result.WriteString(fmt.Sprintf("    iifname %q tcp dport 53 accept comment %q\n", segment.BridgeName, "routeforge:"+segment.ID+"-dns-tcp"))
			result.WriteString(fmt.Sprintf("    iifname %q ip protocol icmp icmp type { destination-unreachable, time-exceeded, parameter-problem } accept comment %q\n", segment.BridgeName, "routeforge:"+segment.ID+"-icmp"))
		}
		result.WriteString(fmt.Sprintf("    iifname %q drop comment %q\n", segment.BridgeName, "routeforge:zone-"+zone+"-input-deny"))
	}
	return result.String()
}

func nftAddressExpression(values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	return "{ " + strings.Join(values, ", ") + " }"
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
