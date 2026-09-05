package preflight

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"routeforge/internal/backend/command"
)

type Checker struct {
	Runner   command.Runner
	ReadFile func(string) ([]byte, error)
	LookPath func(string) (string, error)
	GOOS     string
	GOARCH   string
}

func SystemChecker() Checker {
	return Checker{Runner: command.ExecRunner{}, ReadFile: os.ReadFile, LookPath: exec.LookPath, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

func (c Checker) Check(ctx context.Context) Report {
	r := Report{}
	c.platform(&r)
	available := c.dependencies(&r)
	if c.GOOS == "linux" {
		c.services(ctx, &r, available)
		c.network(ctx, &r, available)
	}
	if ctx.Err() != nil {
		r.add("deadline", Blocked, "Preflight was interrupted or timed out; results are incomplete.")
	}
	r.add("scope", Warning, "Read-only deployment snapshot, not permission to apply a ChangeSet. Review target-interface ownership, dnsmasq includes/listen addresses, firewall forwarding policy and custom service options manually; warnings are not an all-clear.")
	return r
}

func (c Checker) platform(r *Report) {
	if c.GOOS != "linux" || (c.GOARCH != "amd64" && c.GOARCH != "arm64") {
		r.add("platform", Blocked, "The Debian package targets Linux amd64/arm64 only.")
	} else {
		r.add("platform", Pass, "Linux "+c.GOARCH+"; target-architecture runtime validation is still required.")
	}
	data, err := c.ReadFile("/etc/os-release")
	values := assignments(string(data))
	if err != nil || values["ID"] != "debian" || values["VERSION_ID"] != "13" {
		r.add("distribution", Blocked, "This evaluation package targets Debian 13; distribution could not be verified as Debian 13.")
	} else {
		r.add("distribution", Pass, "Debian 13 detected.")
	}
	data, err = c.ReadFile("/proc/1/comm")
	if err != nil || strings.TrimSpace(string(data)) != "systemd" {
		r.add("pid1", Blocked, "systemd must be PID 1 for the supported package lifecycle; a container/root-directory test is not equivalent.")
	} else {
		r.add("pid1", Pass, "systemd is PID 1.")
	}
}

func (c Checker) dependencies(r *Report) map[string]bool {
	available := make(map[string]bool)
	for _, name := range []string{"systemctl", "nmcli", "nft", "dnsmasq", "sysctl", "ss"} {
		_, err := c.LookPath(name)
		available[name] = err == nil
		if err != nil {
			r.add("dependency."+name, Blocked, "Required executable "+name+" is missing; provision dependencies in the disposable VM before retrying.")
		} else {
			r.add("dependency."+name, Pass, name+" is available.")
		}
	}
	return available
}

func (c Checker) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return c.Runner.Run(bounded, name, args...)
}

// Parse simple key/value probe output as data, never source it as shell code.
func assignments(data string) map[string]string {
	values := make(map[string]string)
	for _, line := range strings.Split(data, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "\"'")
		}
	}
	return values
}
