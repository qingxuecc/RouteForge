package preflight

import "context"

func (c Checker) services(ctx context.Context, r *Report, available map[string]bool) {
	if !available["systemctl"] {
		return
	}
	for _, name := range []string{"NetworkManager", "routeforge", "systemd-networkd", "firewalld", "ufw", "systemd-resolved", "dnsmasq", "docker"} {
		id := "service." + name
		output, err := c.run(ctx, "systemctl", "show", "--property=LoadState,ActiveState", name+".service")
		state := assignments(string(output))
		if err != nil || state["LoadState"] == "" || state["ActiveState"] == "" {
			r.add(id, Blocked, "Could not inspect "+name+" service; run with permission to read the system service manager.")
			continue
		}
		load, active := state["LoadState"], state["ActiveState"]
		if load != "loaded" && load != "not-found" && load != "masked" {
			r.add(id, Blocked, name+" has an indeterminate unit load state; resolve it before deployment.")
			continue
		}
		if active != "active" && active != "inactive" && active != "failed" {
			r.add(id, Blocked, name+" is transitioning or has an unknown state; retry after it stabilizes.")
			continue
		}
		switch {
		case name == "NetworkManager":
			if load != "loaded" || active != "active" {
				r.add(id, Blocked, "NetworkManager must be installed and active; RouteForge has no systemd-networkd execution backend.")
			} else {
				r.add(id, Pass, "NetworkManager is active; verify that it owns each intended WAN/LAN interface.")
			}
		case name == "routeforge" && active == "active":
			r.add(id, Blocked, "RouteForge is running. Resolve pending ChangeSets, stop it explicitly, then perform cold package maintenance.")
		case name == "systemd-networkd" && active == "active":
			r.add(id, Warning, "systemd-networkd is active. Shared ownership of a RouteForge target interface is unsupported; disjoint interfaces require a manual review of all matching .network files and NM unmanaged rules. No takeover is performed.")
		case (name == "firewalld" || name == "ufw") && active == "active":
			r.add(id, Warning, name+" is active; its DROP/reload policy may override RouteForge forwarding. Do not disable or flush it automatically.")
		case (name == "dnsmasq" || name == "systemd-resolved") && active == "active":
			r.add(id, Warning, name+" is active; verify DNS/DHCP listen-address overlap and dnsmasq include configuration before applying network settings.")
		case name == "docker" && active == "active":
			r.add(id, Warning, "Docker is active; check the documented firewall-backend compatibility and global forwarding policy. Docker resources remain read-only.")
		case active == "failed":
			r.add(id, Warning, name+" is failed; inspect its failure separately. Database maintenance safety is checked by the maintenance command, not this probe.")
		default:
			r.add(id, Pass, name+" service inspected; no active-service conflict detected.")
		}
	}
}
