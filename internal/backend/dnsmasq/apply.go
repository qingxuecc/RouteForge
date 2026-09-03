package dnsmasq

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"routeforge/internal/backend/command"
)

type Applier struct {
	runner      command.Runner
	includePath string
}

func NewApplier(runner command.Runner, includePath string) Applier {
	return Applier{runner: runner, includePath: includePath}
}

func (a Applier) Apply(ctx context.Context, config string) error {
	directory := filepath.Dir(a.includePath)
	staged, err := os.CreateTemp(directory, ".routeforge-dnsmasq-*.conf")
	if err != nil {
		return err
	}
	stagedPath := staged.Name()
	defer os.Remove(stagedPath)
	if _, err := staged.WriteString(config); err != nil {
		staged.Close()
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	if _, err := a.runner.Run(ctx, "dnsmasq", "--test", "--conf-file="+stagedPath); err != nil {
		return err
	}
	if err := os.Rename(stagedPath, a.includePath); err != nil {
		return fmt.Errorf("install dnsmasq include: %w", err)
	}
	// Debian's dnsmasq ExecReload sends SIGHUP, but dnsmasq explicitly does
	// not re-read its configuration file on SIGHUP. A restart is therefore
	// required after replacing the managed include.
	if _, err := a.runner.Run(ctx, "systemctl", "restart", "dnsmasq"); err != nil {
		return err
	}
	return nil
}
