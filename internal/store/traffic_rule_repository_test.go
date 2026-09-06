package store

import (
	"context"
	"testing"
	"time"

	"routeforge/internal/domain"
)

func TestTrafficRuleRepositoryCRUDUpdatesSnapshot(t *testing.T) {
	repository := testRepository(t, "traffic-rule-crud")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	item := domain.TrafficRule{
		ID: "rule-1", Name: "Guest DNS", Enabled: true, Priority: 120, Family: domain.TrafficFamilyAny,
		Protocol: domain.TrafficProtocolUDP, SourceZone: domain.ZoneGuest, DestinationZone: domain.ZoneDevice,
		DestinationPort: 53, Action: domain.TrafficActionAccept, CreatedAt: now, UpdatedAt: now,
	}
	generation, err := repository.CreateTrafficRule(ctx, 0, item)
	if err != nil || generation != 1 {
		t.Fatalf("generation=%d error=%v", generation, err)
	}
	snapshot, err := repository.Snapshot(ctx)
	if err != nil || len(snapshot.TrafficRules) != 1 || snapshot.TrafficRules[0].Name != "Guest DNS" {
		t.Fatalf("snapshot=%#v error=%v", snapshot, err)
	}
	item.Priority = 80
	item.Action = domain.TrafficActionDrop
	if generation, err = repository.UpdateTrafficRule(ctx, 1, item); err != nil || generation != 2 {
		t.Fatalf("update generation=%d error=%v", generation, err)
	}
	if generation, err = repository.DeleteTrafficRule(ctx, 2, item.ID); err != nil || generation != 3 {
		t.Fatalf("delete generation=%d error=%v", generation, err)
	}
}
