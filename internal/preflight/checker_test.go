package preflight

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeRunner struct {
	outputs map[string]string
	fail    string
	calls   []string
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, key)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if key == f.fail {
		return nil, errors.New("probe denied: secret details must not appear")
	}
	value, ok := f.outputs[key]
	if !ok {
		return nil, errors.New("unexpected command: " + key)
	}
	return []byte(value), nil
}

func fixture() (Checker, *fakeRunner) {
	f := &fakeRunner{outputs: map[string]string{
		"nmcli --terse --fields DEVICE,TYPE,STATE device status": "eth0:ethernet:connected\n",
		"nft list tables": "", "ss -H -lntu": "", "sysctl -n net.ipv4.ip_forward": "1\n",
	}}
	for _, name := range []string{"NetworkManager", "routeforge", "systemd-networkd", "firewalld", "ufw", "systemd-resolved", "dnsmasq", "docker"} {
		value := "LoadState=not-found\nActiveState=inactive\n"
		if name == "NetworkManager" {
			value = "LoadState=loaded\nActiveState=active\n"
		}
		f.outputs["systemctl show --property=LoadState,ActiveState "+name+".service"] = value
	}
	return Checker{
		GOOS: "linux", GOARCH: "amd64", Runner: f,
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		ReadFile: func(path string) ([]byte, error) {
			switch path {
			case "/etc/os-release":
				return []byte("ID=debian\nVERSION_ID=\"13\"\n"), nil
			case "/proc/1/comm":
				return []byte("systemd\n"), nil
			default:
				return nil, errors.New("unexpected read")
			}
		},
	}, f
}

func requireCheck(t *testing.T, r Report, id string, level Level) {
	t.Helper()
	for _, check := range r.Checks {
		if check.ID == id {
			if check.Level != level {
				t.Fatalf("%s: got %s, want %s: %s", id, check.Level, level, check.Message)
			}
			return
		}
	}
	t.Fatal("missing check", id)
}

func TestReadOnlyCheckAndDeterminism(t *testing.T) {
	c, runner := fixture()
	r := c.Check(context.Background())
	if r.Blocked {
		t.Fatalf("unexpected blockers: %+v", r)
	}
	requireCheck(t, r, "scope", Warning)
	if !reflect.DeepEqual(r, c.Check(context.Background())) {
		t.Fatal("report order/content changed")
	}
	for _, call := range runner.calls {
		if _, ok := runner.outputs[call]; !ok {
			t.Fatal("command outside read-only allowlist:", call)
		}
	}
	if len(runner.calls) != len(runner.outputs)*2 {
		t.Fatal("missing probe")
	}
}

func TestServiceConflictsAndUnknownStates(t *testing.T) {
	for _, test := range []struct {
		name, state string
		level       Level
	}{
		{"NetworkManager", "inactive", Blocked}, {"routeforge", "active", Blocked},
		{"systemd-networkd", "active", Warning}, {"firewalld", "active", Warning},
		{"ufw", "active", Warning}, {"systemd-resolved", "active", Warning},
		{"dnsmasq", "active", Warning}, {"docker", "active", Warning},
		{"routeforge", "activating", Blocked}, {"routeforge", "reloading", Blocked},
		{"routeforge", "unexpected", Blocked}, {"routeforge", "failed", Warning},
	} {
		t.Run(test.name+test.state, func(t *testing.T) {
			c, runner := fixture()
			runner.outputs["systemctl show --property=LoadState,ActiveState "+test.name+".service"] = "LoadState=loaded\nActiveState=" + test.state + "\n"
			requireCheck(t, c.Check(context.Background()), "service."+test.name, test.level)
		})
	}
}

func TestPlatformMissingDependenciesAndCancellation(t *testing.T) {
	c, _ := fixture()
	c.GOARCH = "riscv64"
	c.ReadFile = func(string) ([]byte, error) { return nil, errors.New("unavailable") }
	c.LookPath = func(string) (string, error) { return "", errors.New("not installed") }
	r := c.Check(context.Background())
	for _, id := range []string{"platform", "distribution", "pid1", "dependency.nft", "dependency.ss"} {
		requireCheck(t, r, id, Blocked)
	}
	c, _ = fixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	requireCheck(t, c.Check(ctx), "deadline", Blocked)
}

func TestProbeFailureDoesNotExposeOutput(t *testing.T) {
	c, runner := fixture()
	for _, probe := range []struct{ command, id string }{
		{"nft list tables", "firewall"}, {"ss -H -lntu", "listeners"},
		{"nmcli --terse --fields DEVICE,TYPE,STATE device status", "interfaces"},
		{"sysctl -n net.ipv4.ip_forward", "forwarding"},
		{"systemctl show --property=LoadState,ActiveState NetworkManager.service", "service.NetworkManager"},
	} {
		runner.fail = probe.command
		r := c.Check(context.Background())
		requireCheck(t, r, probe.id, Blocked)
		for _, check := range r.Checks {
			if strings.Contains(check.Message, "secret") {
				t.Fatal("leaked command error")
			}
		}
	}
}

func TestNetworkWarnings(t *testing.T) {
	c, runner := fixture()
	runner.outputs["nmcli --terse --fields DEVICE,TYPE,STATE device status"] = "eth1:ethernet:unmanaged\n"
	runner.outputs["nft list tables"] = "table inet external\n"
	runner.outputs["sysctl -n net.ipv4.ip_forward"] = "0\n"
	runner.outputs["ss -H -lntu"] = "tcp LISTEN 0 10 [::]:8080 [::]:*\nudp UNCONN 0 0 127.0.0.53:53 0.0.0.0:*\n"
	r := c.Check(context.Background())
	for _, id := range []string{"interfaces", "firewall", "forwarding", "listen.8080", "listen.dns-dhcp"} {
		requireCheck(t, r, id, Warning)
	}
	if r.Blocked {
		t.Fatal("potential conflicts must not claim proven overlap")
	}
}

func TestListenerParser(t *testing.T) {
	for _, output := range []string{"", "udp UNCONN 0 0 *:67 *:*", "tcp LISTEN 0 4096 [fe80::1%eth0]:8080 [::]:*", "udp UNCONN 0 0 0.0.0.0:53 0.0.0.0:*"} {
		if _, ok := listenerPorts(output); !ok {
			t.Fatal("valid listener rejected:", output)
		}
	}
	for _, output := range []string{"truncated", "tcp LISTEN 0 1 malformed *:*", "tcp LISTEN 0 1 *:x *:*", "udp UNCONN 0 0 *:65536 *:*"} {
		if _, ok := listenerPorts(output); ok {
			t.Fatal("invalid listener accepted:", output)
		}
	}
}

func TestListenerPermissionDiagnosticWithZeroExitIsBlocked(t *testing.T) {
	// iproute2 can exit zero after writing a netlink permission diagnostic.
	// Combined output must not be mistaken for an empty, conflict-free list.
	c, runner := fixture()
	runner.outputs["ss -H -lntu"] = "Cannot open netlink socket: Operation not permitted\n"
	requireCheck(t, c.Check(context.Background()), "listeners", Blocked)
}
