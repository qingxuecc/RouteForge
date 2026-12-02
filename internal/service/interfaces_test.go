package service

import (
	"context"
	"errors"
	"testing"

	"routeforge/internal/domain"
)

type fakeRepository struct {
	snapshot domain.ConfigSnapshot
	created  domain.ManagedInterface
}

func (r *fakeRepository) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return r.snapshot, nil
}
func (r *fakeRepository) Create(_ context.Context, expected int64, item domain.ManagedInterface) (int64, error) {
	if expected != r.snapshot.Generation {
		return 0, errors.New("unexpected generation")
	}
	r.created = item
	return expected + 1, nil
}
func (r *fakeRepository) Delete(context.Context, int64, string) (int64, error) { return 0, nil }

type fakeDiscoverer struct{ interfaces []domain.ObservedInterface }

func (d fakeDiscoverer) Interfaces(context.Context) ([]domain.ObservedInterface, error) {
	return d.interfaces, nil
}

type recordingAudit struct{ events []domain.AuditEvent }

func (r *recordingAudit) Record(_ context.Context, event domain.AuditEvent) {
	r.events = append(r.events, event)
}

func TestManageBindsInterfaceToObservedMAC(t *testing.T) {
	repository := &fakeRepository{snapshot: domain.ConfigSnapshot{Generation: 4}}
	audit := &recordingAudit{}
	service := NewInterfaceService(repository, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:wan0", IfName: "wan0", MAC: "02:00:00:00:00:01", MTU: 1500}}}, audit)
	generation, item, err := service.Manage(context.Background(), 4, "ifname:wan0", domain.InterfaceConfigRequest{DisplayName: "Uplink", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}, DefaultRoute: true, MTU: 1500})
	if err != nil {
		t.Fatalf("Manage() error = %v", err)
	}
	if generation != 5 {
		t.Fatalf("generation = %d, want 5", generation)
	}
	if item.PermanentMAC != "02:00:00:00:00:01" {
		t.Fatalf("PermanentMAC = %q", item.PermanentMAC)
	}
	if repository.created.ID == "" {
		t.Fatal("expected RouteForge UUID")
	}
	if len(audit.events) != 1 || audit.events[0].Action != "interface.manage" || audit.events[0].BeforeGeneration == nil || *audit.events[0].BeforeGeneration != 4 || audit.events[0].AfterGeneration == nil || *audit.events[0].AfterGeneration != 5 {
		t.Fatalf("audit events = %#v", audit.events)
	}
}

func TestManageRejectsLoopback(t *testing.T) {
	service := NewInterfaceService(&fakeRepository{}, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:lo", IfName: "lo", IsLoopback: true}}})
	_, _, err := service.Manage(context.Background(), 0, "ifname:lo", domain.InterfaceConfigRequest{DisplayName: "loopback", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4DHCP}})
	if err == nil {
		t.Fatal("expected loopback to be rejected")
	}
}

func TestManageRejectsSegmentBridgeAndVirtualInterfaces(t *testing.T) {
	for _, ifname := range []string{"br-lan", "docker0", "veth1234"} {
		repository := &fakeRepository{snapshot: domain.ConfigSnapshot{Segments: []domain.NetworkSegment{{ID: "lan", BridgeName: "br-lan"}}}}
		service := NewInterfaceService(repository, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:" + ifname, IfName: ifname, MAC: "02:00:00:00:00:01"}}})
		_, _, err := service.Manage(context.Background(), 0, "ifname:"+ifname, domain.InterfaceConfigRequest{DisplayName: ifname, Purpose: domain.PurposeSegmentPort, IPv4: domain.IPv4Config{Method: domain.IPv4None}})
		if err == nil {
			t.Fatalf("expected %s to be rejected by generic interface management", ifname)
		}
	}
}

func TestListRepresentsUnavailableActionsAsEmptyArray(t *testing.T) {
	service := NewInterfaceService(&fakeRepository{}, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:lo", IfName: "lo", IsLoopback: true}}})
	_, views, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].AllowedActions == nil || len(views[0].AllowedActions) != 0 {
		t.Fatalf("allowed actions = %#v, want a non-nil empty slice", views[0].AllowedActions)
	}
}

func TestManageRejectsWANWithoutIPv4(t *testing.T) {
	service := NewInterfaceService(&fakeRepository{}, fakeDiscoverer{interfaces: []domain.ObservedInterface{{ObservedID: "ifname:wan0", IfName: "wan0", MAC: "02:00:00:00:00:01"}}})
	_, _, err := service.Manage(context.Background(), 0, "ifname:wan0", domain.InterfaceConfigRequest{DisplayName: "Uplink", Purpose: domain.PurposeWAN, IPv4: domain.IPv4Config{Method: domain.IPv4None}})
	if err == nil {
		t.Fatal("expected WAN without IPv4 to be rejected")
	}
}

func TestUnmanageRejectsInterfaceReferencedByUplink(t *testing.T) {
	repository := &fakeRepository{snapshot: domain.ConfigSnapshot{Generation: 2, Uplinks: []domain.Uplink{{ID: "primary", InterfaceID: "wan-port"}}}}
	service := NewInterfaceService(repository, fakeDiscoverer{})
	if _, err := service.Unmanage(context.Background(), 2, "wan-port"); err == nil {
		t.Fatal("referenced WAN interface was unmanaged")
	}
}
