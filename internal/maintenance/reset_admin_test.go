package maintenance

import (
	"context"
	"os"
	"testing"
	"time"

	"routeforge/internal/security"
	"routeforge/internal/store"
)

func TestResetAdminPasswordRevokesOldCredentials(t *testing.T) {
	ctx := context.Background()
	path, db, repository := maintenanceDB(t)
	identity, err := security.NewIdentityManager(repository, time.Minute, time.Hour)
	mustDo(t, err)
	_, err = identity.Setup(ctx, "admin", "a secure password", "maintenance")
	mustDo(t, err)
	mustDo(t, closeDatabase(db))
	mustDo(t, os.Chmod(path, 0o600))

	mustDo(t, ResetAdminPassword(ctx, path, "a recovered password"))

	reopened, err := store.OpenSQLite(path)
	mustDo(t, err)
	defer func() {
		sqlDB, _ := reopened.DB()
		_ = sqlDB.Close()
	}()
	identity, err = security.NewIdentityManager(store.NewSQLiteRepository(reopened), time.Minute, time.Hour)
	mustDo(t, err)
	if _, _, err := identity.Create(ctx, "admin", "a secure password", "maintenance"); err == nil {
		t.Fatal("old password remained valid")
	}
	if _, _, err := identity.Create(ctx, "admin", "a recovered password", "maintenance"); err != nil {
		t.Fatalf("recovered login: %v", err)
	}
}
