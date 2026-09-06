package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"routeforge/internal/domain"
)

func TestRuntimeConfigurationIgnoresDraftAfterConfirmedChangeSet(t *testing.T) {
	repository := testRepository(t, "runtime-confirmed")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	confirmed := domain.ConfigSnapshot{Generation: 7, LAN: domain.LANConfig{BridgeName: "br-confirmed", CIDR: "10.7.0.1/24"}}
	raw, _ := json.Marshal(confirmed)
	item := domain.ChangeSet{ID: "confirmed", BaseGeneration: 7, State: domain.ChangeSetConfirmed, Plan: json.RawMessage(`{}`), Config: raw, CreatedAt: time.Now().UTC()}
	if err := repository.CreateChangeSet(ctx, item); err != nil {
		t.Fatal(err)
	}
	config, enabled, err := repository.RuntimeConfiguration(ctx)
	if err != nil || !enabled || config.LAN.BridgeName != "br-confirmed" {
		t.Fatalf("config=%#v enabled=%v err=%v", config, enabled, err)
	}
}

func TestRuntimeConfigurationPausesDuringMutation(t *testing.T) {
	repository := testRepository(t, "runtime-applying")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(domain.ConfigSnapshot{Generation: 1})
	item := domain.ChangeSet{ID: "applying", State: domain.ChangeSetApplying, Plan: json.RawMessage(`{}`), Config: raw, CreatedAt: time.Now().UTC()}
	if err := repository.CreateChangeSet(ctx, item); err != nil {
		t.Fatal(err)
	}
	_, enabled, err := repository.RuntimeConfiguration(ctx)
	if err != nil || enabled {
		t.Fatalf("enabled=%v err=%v", enabled, err)
	}
}

func TestRuntimeConfigurationDoesNotTreatInitialDraftAsApplied(t *testing.T) {
	repository := testRepository(t, "runtime-initial-draft")
	ctx := context.Background()
	if err := repository.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_, enabled, err := repository.RuntimeConfiguration(ctx)
	if err != nil || enabled {
		t.Fatalf("enabled=%v err=%v", enabled, err)
	}
}
