//go:build linux && m35integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"routeforge/internal/backend/command"
)

type injectedFailure struct {
	name  string
	match func([]string) bool
	err   error
}

type integrationRunner struct {
	root       string
	sysctlPath string
	dnsPath    string
	failures   []injectedFailure
	dnsCommand *exec.Cmd
	dnsDone    chan error
	dnsLog     *bytes.Buffer
}

func newIntegrationRunner(t *testing.T, root, sysctlPath, dnsPath string) *integrationRunner {
	t.Helper()
	runner := &integrationRunner{root: root, sysctlPath: sysctlPath, dnsPath: dnsPath}
	t.Cleanup(func() {
		if err := runner.stopDNS(); err != nil {
			t.Errorf("stop dnsmasq: %v", err)
		}
	})
	return runner
}

func (r *integrationRunner) failOnce(name string, match func([]string) bool, message string) {
	r.failures = append(r.failures, injectedFailure{name: name, match: match, err: errors.New(message)})
}

func (r *integrationRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	for index, failure := range r.failures {
		if failure.name == name && failure.match(args) {
			r.failures = append(r.failures[:index], r.failures[index+1:]...)
			return nil, failure.err
		}
	}
	if name == "systemctl" {
		return r.runSystemctl(args)
	}
	if name == "sysctl" && len(args) == 1 && args[0] == "--system" {
		if _, err := os.Stat(r.sysctlPath); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		return command.ExecRunner{}.Run(ctx, "/sbin/sysctl", "-p", r.sysctlPath)
	}
	executable, exists := map[string]string{"dnsmasq": "/usr/sbin/dnsmasq", "ip": "/usr/bin/ip", "nft": "/usr/sbin/nft", "nmcli": "/usr/bin/nmcli", "sysctl": "/sbin/sysctl"}[name]
	if !exists {
		return nil, fmt.Errorf("integration runner rejects executable %q", name)
	}
	return command.ExecRunner{}.Run(ctx, executable, args...)
}

func (r *integrationRunner) runSystemctl(args []string) ([]byte, error) {
	if len(args) == 3 && args[0] == "is-active" && args[1] == "--quiet" && args[2] == "dnsmasq" {
		return nil, r.dnsStatus()
	}
	if len(args) == 2 && args[0] == "restart" && args[1] == "dnsmasq" {
		return nil, r.restartDNS()
	}
	return nil, fmt.Errorf("integration runner rejects systemctl arguments %q", args)
}

func (r *integrationRunner) restartDNS() error {
	if err := r.stopDNS(); err != nil {
		return err
	}
	if _, err := os.Stat(r.dnsPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	logBuffer := &bytes.Buffer{}
	cmd := exec.Command("/usr/sbin/dnsmasq", "--no-daemon", "--conf-file="+r.dnsPath, "--dhcp-leasefile="+filepath.Join(r.root, "dnsmasq.leases"), "--user=root", "--group=root")
	cmd.Stdout, cmd.Stderr = logBuffer, logBuffer
	if err := cmd.Start(); err != nil {
		return err
	}
	r.dnsCommand, r.dnsDone, r.dnsLog = cmd, make(chan error, 1), logBuffer
	go func() { r.dnsDone <- cmd.Wait() }()
	select {
	case err := <-r.dnsDone:
		r.clearDNS()
		return fmt.Errorf("dnsmasq exited during startup: %w: %s", err, strings.TrimSpace(logBuffer.String()))
	case <-time.After(150 * time.Millisecond):
		return nil
	}
}

func (r *integrationRunner) dnsStatus() error {
	if r.dnsCommand == nil {
		return fmt.Errorf("dnsmasq is not running")
	}
	select {
	case err := <-r.dnsDone:
		logOutput := strings.TrimSpace(r.dnsLog.String())
		r.clearDNS()
		return fmt.Errorf("dnsmasq exited: %w: %s", err, logOutput)
	default:
		return nil
	}
}

func (r *integrationRunner) stopDNS() error {
	if r.dnsCommand == nil {
		return nil
	}
	commandToStop, done := r.dnsCommand, r.dnsDone
	if err := commandToStop.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-done:
		r.clearDNS()
		return nil
	case <-time.After(2 * time.Second):
		if err := commandToStop.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		<-done
		r.clearDNS()
		return nil
	}
}

func (r *integrationRunner) clearDNS() { r.dnsCommand, r.dnsDone, r.dnsLog = nil, nil, nil }
