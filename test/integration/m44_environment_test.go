//go:build linux && m44integration

package integration_test

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type dockerLab struct {
	t                            *testing.T
	root, socket, probe, backend string
	daemon                       *exec.Cmd
	daemonDone                   chan error
	lanPID, wanPID               int
}

func newDockerLab(t *testing.T, backend string) *dockerLab {
	t.Helper()
	lab := &dockerLab{t: t, root: t.TempDir(), probe: os.Getenv("ROUTEFORGE_M44_NETPROBE"), backend: backend}
	lab.socket = filepath.Join(lab.root, "docker.sock")
	if err := os.WriteFile(filepath.Join(lab.root, "daemon.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	lab.lanPID = lab.peer("lan0", "10.10.1.2/24", "10.10.1.1")
	lab.wanPID = lab.peer("wan0", "192.0.2.2/24", "192.0.2.1")
	lab.run("ip", "link", "add", "br-lan", "type", "bridge")
	lab.run("ip", "link", "set", "lan0", "master", "br-lan")
	lab.run("ip", "address", "add", "10.10.1.1/24", "dev", "br-lan")
	lab.run("ip", "address", "add", "192.0.2.1/24", "dev", "wan0")
	lab.run("ip", "link", "set", "br-lan", "up")
	t.Cleanup(func() {
		lab.stop()
		for _, name := range []string{"lan0", "wan0", "br-lan", "docker0"} {
			_ = exec.Command("ip", "link", "delete", name).Run()
		}
	})
	lab.start()
	lab.importProbe()
	// An independent firewall may DNAT another WAN port to the same service.
	// It must not inherit RouteForge's explicit authorization for port 18080.
	lab.run("nft", "add", "table", "ip", "m44_foreign_nat")
	lab.run("nft", "add", "chain", "ip", "m44_foreign_nat", "prerouting", "{ type nat hook prerouting priority dstnat; policy accept; }")
	for i, protocol := range []string{"tcp", "udp"} {
		lab.run("nft", "add", "rule", "ip", "m44_foreign_nat", "prerouting", "iifname", "wan0", protocol, "dport", "18081", "dnat", "to", fmt.Sprintf("172.30.0.%d:8080", i+2))
	}
	for _, pid := range []int{lab.lanPID, lab.wanPID} {
		for _, protocol := range []string{"tcp", "udp"} {
			command := exec.Command("nsenter", "-t", fmt.Sprint(pid), "-n", lab.probe, "serve", protocol, ":8080")
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
		}
	}
	return lab
}

func (l *dockerLab) run(name string, args ...string) string {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		l.t.Fatalf("%s %v: %v\n%s", name, args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func (l *dockerLab) docker(args ...string) string {
	l.t.Helper()
	return l.run("docker", append([]string{"--host", "unix://" + l.socket}, args...)...)
}

func (l *dockerLab) peer(ifname, address, gateway string) int {
	command := exec.Command("unshare", "--net", "sleep", "300")
	if err := command.Start(); err != nil {
		l.t.Fatal(err)
	}
	l.t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	pid := command.Process.Pid
	// Wait until unshare has actually entered the peer network namespace.
	self, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		l.t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		peer, _ := os.Readlink(fmt.Sprintf("/proc/%d/ns/net", pid))
		if peer != "" && peer != self {
			break
		}
		if time.Now().After(deadline) {
			l.t.Fatal("peer namespace did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	l.run("ip", "link", "add", ifname, "type", "veth", "peer", "name", ifname+"-peer")
	l.run("ip", "link", "set", ifname+"-peer", "netns", fmt.Sprint(pid))
	l.run("ip", "link", "set", ifname, "up")
	for _, args := range [][]string{
		{"link", "set", "lo", "up"}, {"address", "add", address, "dev", ifname + "-peer"},
		{"link", "set", ifname + "-peer", "up"}, {"route", "add", "default", "via", gateway},
	} {
		l.run("nsenter", append([]string{"-t", fmt.Sprint(pid), "-n", "ip"}, args...)...)
	}
	return pid
}

func (l *dockerLab) start() {
	log, err := os.OpenFile(filepath.Join(l.root, "dockerd.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		l.t.Fatal(err)
	}
	defer log.Close()
	l.daemon = exec.Command("dockerd", "--config-file="+filepath.Join(l.root, "daemon.json"),
		"--host=unix://"+l.socket, "--data-root="+filepath.Join(l.root, "data"),
		"--exec-root="+filepath.Join(l.root, "exec"), "--pidfile="+filepath.Join(l.root, "docker.pid"),
		"--storage-driver=vfs", "--exec-opt=native.cgroupdriver=cgroupfs", "--firewall-backend="+l.backend,
		"--ip-forward-no-drop", "--ip6tables=false", "--userland-proxy=false", "--bip=172.29.0.1/24")
	l.daemon.Stdout, l.daemon.Stderr = log, log
	if err := l.daemon.Start(); err != nil {
		l.t.Fatal(err)
	}
	l.daemonDone = make(chan error, 1)
	go func(command *exec.Cmd, done chan error) { done <- command.Wait() }(l.daemon, l.daemonDone)
	deadline := time.Now().Add(30 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := exec.CommandContext(ctx, "docker", "--host", "unix://"+l.socket, "info").Run()
		cancel()
		if err == nil {
			return
		}
		select {
		case err := <-l.daemonDone:
			l.daemon = nil
			content, _ := os.ReadFile(filepath.Join(l.root, "dockerd.log"))
			l.t.Fatalf("dockerd exited: %v\n%s", err, content)
		default:
		}
		if time.Now().After(deadline) {
			l.t.Fatal("dockerd startup timeout")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (l *dockerLab) stop() {
	if l.daemon == nil {
		return
	}
	_ = l.daemon.Process.Signal(syscall.SIGTERM)
	select {
	case <-l.daemonDone:
	case <-time.After(15 * time.Second):
		_ = l.daemon.Process.Kill()
		<-l.daemonDone
	}
	l.daemon = nil
}

func (l *dockerLab) importProbe() {
	content, err := os.ReadFile(l.probe)
	if err != nil {
		l.t.Fatal(err)
	}
	var archive bytes.Buffer
	writer := tar.NewWriter(&archive)
	if err := writer.WriteHeader(&tar.Header{Name: "netprobe", Mode: 0755, Size: int64(len(content))}); err != nil {
		l.t.Fatal(err)
	}
	if _, err := writer.Write(content); err != nil {
		l.t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		l.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "docker", "--host", "unix://"+l.socket, "import", "-", "routeforge-m44:local")
	command.Stdin = &archive
	if output, err := command.CombinedOutput(); err != nil {
		l.t.Fatalf("import probe: %v\n%s", err, output)
	}
}
