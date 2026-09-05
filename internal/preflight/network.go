package preflight

import (
	"context"
	"strconv"
	"strings"
)

func (c Checker) network(ctx context.Context, r *Report, available map[string]bool) {
	if available["nmcli"] {
		output, err := c.run(ctx, "nmcli", "--terse", "--fields", "DEVICE,TYPE,STATE", "device", "status")
		switch {
		case err != nil:
			r.add("interfaces", Blocked, "NetworkManager device status could not be read.")
		case strings.Contains(string(output), ":unmanaged"):
			r.add("interfaces", Warning, "NetworkManager reports unmanaged devices; check intended WAN/LAN ownership, including ifupdown/udev/keyfile rules. Unrelated unmanaged devices are not necessarily conflicts.")
		default:
			r.add("interfaces", Warning, "Device status read; it does not prove exclusive ownership. Review selected interfaces and other managers before applying a ChangeSet.")
		}
	}
	if available["nft"] {
		output, err := c.run(ctx, "nft", "list", "tables")
		if err != nil {
			r.add("firewall", Blocked, "Cannot inspect nftables tables; root/CAP_NET_ADMIN read access is required. No rules were changed.")
		} else if strings.TrimSpace(string(output)) != "" {
			r.add("firewall", Warning, "Existing nftables tables detected. Check ownership and global forwarding policy; this probe does not inspect full rulesets or iptables-legacy and never flushes rules.")
		} else {
			r.add("firewall", Warning, "No nftables tables detected; iptables-legacy/external policy was not inspected. This is not a forwarding-policy guarantee.")
		}
	}
	if available["ss"] {
		c.listeners(ctx, r)
	}
	if available["sysctl"] {
		output, err := c.run(ctx, "sysctl", "-n", "net.ipv4.ip_forward")
		value := strings.TrimSpace(string(output))
		if err != nil || (value != "0" && value != "1") {
			r.add("forwarding", Blocked, "IPv4 forwarding state could not be read.")
		} else if value == "0" {
			r.add("forwarding", Warning, "IPv4 forwarding is disabled; only a subsequent explicit ChangeSet may enable it.")
		} else {
			r.add("forwarding", Pass, "IPv4 forwarding is enabled; firewall policy must still permit traffic.")
		}
	}
}

func (c Checker) listeners(ctx context.Context, r *Report) {
	output, err := c.run(ctx, "ss", "-H", "-lntu")
	if err != nil {
		r.add("listeners", Blocked, "TCP/UDP listeners could not be read.")
		return
	}
	ports, valid := listenerPorts(string(output))
	if !valid {
		r.add("listeners", Blocked, "Unrecognized listener output; inspect TCP/UDP sockets manually.")
		return
	}
	if ports[8080] {
		r.add("listen.8080", Warning, "Port 8080 is already bound on at least one address; verify compatibility with the default 127.0.0.1:8080 management listener or your custom listen option.")
	} else {
		r.add("listen.8080", Pass, "No TCP/UDP listener on the default management port 8080 at inspection time.")
	}
	if ports[53] || ports[67] {
		r.add("listen.dns-dhcp", Warning, "DNS/DHCP port 53 or 67 is bound; check address/interface overlap, including wildcard and IPv6 binds. This probe does not determine socket ownership.")
	} else {
		r.add("listen.dns-dhcp", Pass, "No TCP/UDP listener on ports 53/67 at inspection time; raw DHCP sockets and future binds are not covered.")
	}
}

func listenerPorts(output string) (map[int]bool, bool) {
	ports := make(map[int]bool)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 || (fields[0] != "tcp" && fields[0] != "udp") {
			return nil, false
		}
		local := fields[4]
		colon := strings.LastIndexByte(local, ':')
		if colon < 0 {
			return nil, false
		}
		port, err := strconv.Atoi(local[colon+1:])
		if err != nil || port < 0 || port > 65535 {
			return nil, false
		}
		ports[port] = true
	}
	return ports, true
}
