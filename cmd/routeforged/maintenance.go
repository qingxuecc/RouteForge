package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"routeforge/internal/maintenance"
)

func runMaintenance(args []string, output io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: routeforged maintenance check|backup|verify|restore|init-token [flags]")
	}
	flags := flag.NewFlagSet("maintenance "+args[0], flag.ContinueOnError)
	flags.SetOutput(output)
	path := flags.String("database", "/var/lib/routeforge/routeforge.db", "database path")
	directory := flags.String("backup-directory", "/var/lib/routeforge/backups", "private backup directory")
	token := flags.String("token-file", "/etc/routeforge/admin.token", "private bootstrap token path")
	backup := flags.String("backup", "", "backup .db path (requires adjacent .db.json manifest)")
	acknowledge := flags.Bool("acknowledge-state-only", false, "acknowledge that restore does not restore host network artifacts")
	timeout := flags.Duration("timeout", 5*time.Minute, "maximum offline maintenance duration")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected maintenance arguments")
	}
	if *timeout <= 0 {
		return fmt.Errorf("maintenance timeout must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	switch args[0] {
	case "init-token":
		return maintenance.InitializeToken(*token)
	case "verify":
		manifest, err := maintenance.Verify(ctx, *backup)
		if err != nil {
			return err
		}
		fmt.Fprintf(output, "Verified SQLite-only backup: schema=%d generation=%d sha256=%s\n", manifest.SchemaVersion, manifest.Generation, manifest.SHA256)
		return nil
	case "restore":
		result, err := maintenance.Restore(ctx, maintenance.RestoreOptions{
			Database: *path, Backup: *backup, BackupDirectory: *directory, AcknowledgeStateOnly: *acknowledge,
		})
		if result.SafetyBackup != "" {
			fmt.Fprintln(output, "Pre-restore safety backup:", result.SafetyBackup)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(output, "Restored SQLite state: generation=%d. Sessions revoked; host network artifacts unchanged.\n", result.Generation)
		return nil
	case "check", "backup":
		backupDir := ""
		if args[0] == "backup" {
			backupDir = *directory
		}
		result, err := maintenance.Inspect(ctx, *path, backupDir)
		if err != nil {
			return err
		}
		if result != "" {
			fmt.Fprintln(output, "Database backup:", result)
		}
		return nil
	default:
		return fmt.Errorf("unknown maintenance operation %q", args[0])
	}
}
