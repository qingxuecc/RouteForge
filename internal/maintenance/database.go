package maintenance

import (
	"context"
	"errors"
	"fmt"
	"os"

	"gorm.io/gorm"
	"routeforge/internal/processlock"
	"routeforge/internal/store"
)

// Inspect refuses active changes and unknown recovery states; it never migrates
// or creates a database. Locking covers the entire check/backup operation.
func Inspect(ctx context.Context, path string, backupDirectory string) (string, error) {
	lock, err := processlock.Acquire(path)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("database must be a regular file")
	}
	db, err := openDatabase(ctx, path, true)
	if err != nil {
		return "", err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return "", err
	}
	defer sqlDB.Close()
	db = db.WithContext(ctx)
	if err := checkDatabase(db); err != nil {
		return "", err
	}
	if backupDirectory == "" {
		return "", nil
	}
	return backup(db, backupDirectory)
}

func checkDatabase(db *gorm.DB) error {
	if _, err := store.SchemaVersion(db); err != nil {
		return err
	}
	var integrity string
	if err := db.Raw("PRAGMA quick_check").Scan(&integrity).Error; err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("database integrity check failed")
	}
	rows, err := db.Raw("PRAGMA foreign_key_check").Rows()
	if err != nil {
		return err
	}
	violations := rows.Next()
	rowErr := rows.Err()
	rows.Close()
	if rowErr != nil {
		return rowErr
	}
	if violations {
		return fmt.Errorf("database foreign key check failed")
	}
	// Unknown state values are not assumed safe on a potentially newer schema.
	var unsafe int64
	if err := db.Raw(`SELECT COUNT(*) FROM changesets c
		WHERE state NOT IN ('validated','confirmed','rolled_back','failed')
		OR (state = 'failed' AND EXISTS (SELECT 1 FROM snapshots s WHERE s.changeset_id = c.id))`).Scan(&unsafe).Error; err != nil {
		return fmt.Errorf("cannot establish database maintenance safety: %w", err)
	}
	if unsafe != 0 {
		return fmt.Errorf("database contains active or failed ChangeSets; resolve recovery before upgrade or removal")
	}
	if _, err := store.NewSQLiteRepository(db).Snapshot(db.Statement.Context); err != nil {
		return fmt.Errorf("cannot read database configuration: %w", err)
	}
	return nil
}

func backup(db *gorm.DB, directory string) (path string, resultErr error) {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", fmt.Errorf("backup directory must be private (0700) and not a symlink")
	}
	file, err := os.CreateTemp(directory, "before-upgrade-*.db")
	if err != nil {
		return "", err
	}
	path = file.Name()
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	createdPath := path
	defer func() {
		if resultErr != nil {
			os.Remove(createdPath)
			os.Remove(createdPath + ".json")
		}
	}()
	// VACUUM INTO includes committed WAL contents and produces a standalone DB.
	if err := db.Exec("VACUUM INTO ?", path).Error; err != nil {
		return "", err
	}
	file, err = os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := writeManifest(db.Statement.Context, path); err != nil {
		return "", err
	}
	dir, err := os.Open(directory)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return "", err
	}
	return path, nil
}
