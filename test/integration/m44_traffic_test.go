//go:build linux && m44integration

package integration_test

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func (l *dockerLab) probeArgs(pid int, protocol, address string) []string {
	return []string{"-t", fmt.Sprint(pid), "-n", l.probe, "probe", protocol, address}
}

func (l *dockerLab) expectPeer(pid int, protocol, address string, allowed bool) {
	l.t.Helper()
	l.expectTraffic("nsenter", l.probeArgs(pid, protocol, address), allowed)
}

func (l *dockerLab) expectContainer(name, protocol, address string, allowed bool) {
	l.t.Helper()
	l.expectTraffic("docker", []string{"--host", "unix://" + l.socket, "exec", name, "/netprobe", "probe", protocol, address}, allowed)
}

func (l *dockerLab) expectTraffic(command string, args []string, allowed bool) {
	l.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		output, err := exec.CommandContext(ctx, command, args...).CombinedOutput()
		cancel()
		if allowed && err == nil {
			return
		}
		// A deny must be a network timeout, not a missing binary/container/server.
		if !allowed && err != nil && strings.Contains(strings.ToLower(string(output)), "timeout") {
			return
		}
		if !allowed || time.Now().After(deadline) {
			l.t.Fatalf("traffic allowed=%t %s %v: %v\n%s", allowed, command, args, err, output)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (l *dockerLab) assertMatrix(exposed bool) {
	l.t.Helper()
	for _, protocol := range []string{"tcp", "udp"} {
		// Locally initiated requests also need their WAN replies accepted.
		l.run(l.probe, "probe", protocol, "192.0.2.2:8080")
		l.expectPeer(l.lanPID, protocol, "192.0.2.2:8080", true)
		l.expectPeer(l.lanPID, protocol, "10.10.1.1:18080", true)
		l.expectContainer("service-"+protocol, protocol, "192.0.2.2:8080", true)
		l.expectContainer("service-"+protocol, protocol, "10.10.1.2:8080", false)
		l.expectPeer(l.wanPID, protocol, "10.10.1.2:8080", false)
		l.expectPeer(l.wanPID, protocol, "192.0.2.1:18080", exposed)
		l.expectPeer(l.wanPID, protocol, "192.0.2.1:18443", exposed)
		// Same private target through another firewall's DNAT: never implicitly allowed.
		l.expectPeer(l.wanPID, protocol, "192.0.2.1:18081", false)
	}
	l.expectPeer(l.wanPID, "tcp", "172.30.0.2:8080", false)
}

func (l *dockerLab) createNetworkAndServices() {
	l.docker("network", "create", "--subnet=172.30.0.0/24", "-o", "com.docker.network.bridge.name=m44-custom", "m44-network")
	for i, protocol := range []string{"tcp", "udp"} {
		l.docker("run", "-d", "--name=service-"+protocol, "--network=m44-network", fmt.Sprintf("--ip=172.30.0.%d", i+2),
			"--restart=unless-stopped", "-p", "18080:8080/"+protocol,
			"--entrypoint=/netprobe", "routeforge-m44:local", "serve", protocol, ":8080")
	}
}

func (l *dockerLab) ownedRules() string {
	return l.run("nft", "list", "table", "inet", "routeforge_filter") + "\n" + l.run("nft", "list", "table", "ip", "routeforge_nat")
}

func (l *dockerLab) dockerRules() string {
	if l.backend == "nftables" {
		return l.run("nft", "list", "table", "ip", "docker-bridges")
	}
	return l.run("iptables-save")
}
