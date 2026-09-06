package maintenance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"routeforge/internal/processlock"
)

type RestoreOptions struct {
	Database             string
	Backup               string
	BackupDirectory      string
	AcknowledgeStateOnly bool
	SecretKeyID          string
}

type RestoreResult struct {
	SafetyBackup string
	Generation   int64
}

// Restore replaces only SQLite state, offline. It never calls network tools.
// The old database is backed up before replacement; migrations affect only a
// private staged image. Callers must prevent non-RouteForge writers as well.
func Restore(ctx context.Context, options RestoreOptions) (RestoreResult, error) {
	return restore(ctx, options, os.Rename)
}

func restore(ctx context.Context, options RestoreOptions, rename func(string, string) error) (result RestoreResult, resultErr error) {
	if !options.AcknowledgeStateOnly {
		return result, fmt.Errorf("restore requires -acknowledge-state-only: host network artifacts are NOT restored")
	}
	if options.Backup == "" || options.BackupDirectory == "" {
		return result, fmt.Errorf("backup and safety backup directory are required")
	}
	lock, err := processlock.Acquire(options.Database)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	targetInfo, err := os.Lstat(options.Database)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	if exists {
		if !targetInfo.Mode().IsRegular() {
			return result, fmt.Errorf("restore target must be a regular file, not a symlink")
		}
		if sourceInfo, err := os.Stat(options.Backup); err == nil && os.SameFile(targetInfo, sourceInfo) {
			return result, fmt.Errorf("backup and restore target must be different files")
		}
	}
	stage, manifest, err := stageBackup(ctx, options.Backup, filepath.Dir(options.Database))
	if err != nil {
		return result, err
	}
	defer removeStage(stage)
	for _, keyID := range manifest.SecretKeyIDs {
		if options.SecretKeyID == "" || options.SecretKeyID != keyID {
			return result, fmt.Errorf("backup requires network secret key %s", keyID)
		}
	}
	previousGeneration := int64(0)
	if exists {
		metadata, err := inspectRestoreTarget(ctx, options.Database)
		if err != nil {
			return result, err
		}
		previousGeneration = metadata.Generation
	} else if err := noSidecars(options.Database); err != nil {
		return result, err
	}
	result.Generation, err = prepareRestoredState(ctx, stage, manifest, previousGeneration)
	if err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if exists {
		db, err := openDatabase(ctx, options.Database, true)
		if err != nil {
			return result, err
		}
		result.SafetyBackup, err = backup(db, options.BackupDirectory)
		closeErr := closeDatabase(db)
		if err != nil {
			return result, err
		}
		if closeErr != nil {
			return result, closeErr
		}
		// Do not leave an old WAL next to the replacement: SQLite itself must
		// checkpoint it and leave rollback-journal mode before the atomic swap.
		if err := makeStandalone(ctx, options.Database); err != nil {
			return result, err
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := rename(stage, options.Database); err != nil {
		return result, fmt.Errorf("replace database (original retained): %w", err)
	}
	if err := syncPath(filepath.Dir(options.Database)); err != nil {
		return result, fmt.Errorf("restored database installed, but directory durability could not be confirmed: %w", err)
	}
	return result, nil
}

func inspectRestoreTarget(ctx context.Context, path string) (Manifest, error) {
	// Existing regular SQLite sidecars may contain committed data. Never follow
	// symlinks supplied as journals, and never delete them to force a restore.
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Manifest{}, err
		}
		if !info.Mode().IsRegular() {
			return Manifest{}, fmt.Errorf("restore target has non-regular SQLite sidecar")
		}
	}
	db, err := openDatabase(ctx, path, true)
	if err != nil {
		return Manifest{}, err
	}
	defer closeDatabase(db)
	if err := checkDatabase(db); err != nil {
		return Manifest{}, err
	}
	return databaseMetadata(db)
}
