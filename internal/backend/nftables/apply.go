package nftables

import (
	"context"
	"os"
	"path/filepath"

	"routeforge/internal/backend/command"
)

type Applier struct {
	runner             command.Runner
	temporaryDirectory string
}

func NewApplier(runner command.Runner, temporaryDirectory string) Applier {
	return Applier{runner: runner, temporaryDirectory: temporaryDirectory}
}

func (a Applier) Apply(ctx context.Context, rules string) error {
	// nft atomically evaluates a complete file. A table is deleted only when it
	// already exists; Docker-owned tables are never queried or changed.
	prefix := ""
	if _, err := a.runner.Run(ctx, "nft", "list", "table", "inet", "routeforge_filter"); err == nil {
		prefix += "delete table inet routeforge_filter\n"
	}
	if _, err := a.runner.Run(ctx, "nft", "list", "table", "ip", "routeforge_nat"); err == nil {
		prefix += "delete table ip routeforge_nat\n"
	}
	if _, err := a.runner.Run(ctx, "nft", "list", "table", "inet", "routeforge_policy"); err == nil {
		prefix += "delete table inet routeforge_policy\n"
	}
	file, err := os.CreateTemp(a.temporaryDirectory, "routeforge-nft-*.nft")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if _, err := file.WriteString(prefix + rules); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := a.runner.Run(ctx, "nft", "-c", "-f", filepath.Clean(path)); err != nil {
		return err
	}
	_, err = a.runner.Run(ctx, "nft", "-f", filepath.Clean(path))
	return err
}
