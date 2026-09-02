package store

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"routeforge/internal/domain"
)

func TestCreatePreservesStaticWANResolverConfiguration(t *testing.T) {
	db, err := sql.Open("sqlite", "file:routeforge-store-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repository := NewSQLiteRepository(db)
	if err := repository.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_, err = repository.Create(context.Background(), 0, domain.ManagedInterface{ID: "wan-1", DisplayName: "WAN", PermanentMAC: "02:00:00:00:00:01", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4Static, CIDR: "192.168.1.2/24", Gateway: "192.168.1.1", DNS: []string{"1.1.1.1", "8.8.8.8"}}, DefaultRoute: true, MTU: 1500, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := repository.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Interfaces[0].IPv4.DNS; len(got) != 2 || got[0] != "1.1.1.1" {
		t.Fatalf("DNS = %#v", got)
	}
}
