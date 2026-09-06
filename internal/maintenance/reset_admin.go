package maintenance

import (
	"context"
	"fmt"
	"os"
	"time"

	"routeforge/internal/processlock"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

// ResetAdminPassword is an offline recovery operation. It shares the daemon's
// lock and refuses a database with active or unknown ChangeSet state.
func ResetAdminPassword(ctx context.Context, path, password string) error {
	digest, err := security.PasswordDigest(password)
	if err != nil {
		return err
	}
	lock, err := processlock.Acquire(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("database must be a private regular file")
	}
	db, err := openDatabase(ctx, path, false)
	if err != nil {
		return err
	}
	defer closeDatabase(db)
	if err := checkDatabase(db); err != nil {
		return err
	}
	version, err := store.SchemaVersion(db)
	if err != nil {
		return err
	}
	if version != store.CurrentSchemaVersion {
		return fmt.Errorf("administrator reset requires schema %d; got %d", store.CurrentSchemaVersion, version)
	}
	if err := store.NewSQLiteRepository(db).ResetAdminPassword(ctx, digest, time.Now().UTC()); err != nil {
		return err
	}
	return syncPath(path)
}
