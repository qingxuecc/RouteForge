package systemd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"routeforge/internal/backend/command"
)

type SysctlApplier struct {
	runner command.Runner
	path   string
}

func NewSysctlApplier(runner command.Runner, path string) SysctlApplier {
	return SysctlApplier{runner: runner, path: path}
}

func (a SysctlApplier) ApplyIPv4Forwarding(ctx context.Context, enabled bool) error {
	value := "0"
	if enabled {
		value = "1"
	}
	directory := filepath.Dir(a.path)
	file, err := os.CreateTemp(directory, ".routeforge-sysctl-*.conf")
	if err != nil {
		return err
	}
	staged := file.Name()
	defer os.Remove(staged)
	if _, err := file.WriteString("# Managed by RouteForge\nnet.ipv4.ip_forward=" + value + "\n"); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(staged, a.path); err != nil {
		return fmt.Errorf("install sysctl drop-in: %w", err)
	}
	_, err = a.runner.Run(ctx, "sysctl", "--system")
	return err
}
