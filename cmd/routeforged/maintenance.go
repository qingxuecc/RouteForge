package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"routeforge/internal/maintenance"
	"routeforge/internal/security"
)

func runMaintenance(args []string, output io.Writer) error {
	return runMaintenanceWithPassword(args, output, readPasswordFromTerminal)
}

func runMaintenanceWithPassword(args []string, output io.Writer, passwordSource func(io.Writer) (string, error)) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: routeforged maintenance check|backup|verify|restore|reset-admin|rotate-secret-key|init-token [flags]")
	}
	flags := flag.NewFlagSet("maintenance "+args[0], flag.ContinueOnError)
	flags.SetOutput(output)
	path := flags.String("database", "/var/lib/routeforge/routeforge.db", "database path")
	directory := flags.String("backup-directory", "/var/lib/routeforge/backups", "private backup directory")
	token := flags.String("token-file", "/etc/routeforge/admin.token", "private bootstrap token path")
	secretKey := flags.String("secret-key", "/etc/routeforge/secret.key", "existing network secret master key")
	newSecretKey := flags.String("new-secret-key", "", "exclusive output path for a rotated network secret master key")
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
	case "rotate-secret-key":
		if *newSecretKey == "" {
			return fmt.Errorf("-new-secret-key is required")
		}
		keyID, err := maintenance.RotateNetworkSecrets(ctx, *path, *secretKey, strings.TrimSpace(*newSecretKey))
		if err != nil {
			return err
		}
		fmt.Fprintf(output, "Network secrets rotated to key %s. Configure -secret-key=%s before restarting RouteForge; retain the old key until a verified backup completes.\n", keyID, *newSecretKey)
		return nil
	case "reset-admin":
		password, err := passwordSource(output)
		if err != nil {
			return err
		}
		if err := maintenance.ResetAdminPassword(ctx, *path, password); err != nil {
			return err
		}
		fmt.Fprintln(output, "Administrator password reset; all management sessions were revoked.")
		return nil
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
		secretKeyID := ""
		if key, keyErr := security.LoadMasterKey(*secretKey); keyErr == nil {
			secretStore, storeErr := security.NewSecretStore(key)
			if storeErr != nil {
				return storeErr
			}
			secretKeyID = secretStore.KeyID()
		}
		result, err := maintenance.Restore(ctx, maintenance.RestoreOptions{
			Database: *path, Backup: *backup, BackupDirectory: *directory, AcknowledgeStateOnly: *acknowledge, SecretKeyID: secretKeyID,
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
