package service

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"routeforge/internal/discovery"
	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type InterfaceRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	Create(context.Context, int64, domain.ManagedInterface) (int64, error)
	Delete(context.Context, int64, string) (int64, error)
}

type InterfaceService struct {
	repository InterfaceRepository
	discoverer discovery.Discoverer
	audit      AuditRecorder
}

func NewInterfaceService(repository InterfaceRepository, discoverer discovery.Discoverer, audit ...AuditRecorder) *InterfaceService {
	service := &InterfaceService{repository: repository, discoverer: discoverer}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *InterfaceService) List(ctx context.Context) (domain.ConfigSnapshot, []domain.InterfaceView, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return domain.ConfigSnapshot{}, nil, err
	}
	observed, err := s.discoverer.Interfaces(ctx)
	if err != nil {
		return domain.ConfigSnapshot{}, nil, err
	}
	byMAC := make(map[string]domain.ManagedInterface, len(snapshot.Interfaces))
	for _, item := range snapshot.Interfaces {
		byMAC[strings.ToLower(item.PermanentMAC)] = item
	}
	views := make([]domain.InterfaceView, 0, len(observed))
	for _, item := range observed {
		view := domain.InterfaceView{ObservedInterface: item, BindingState: "unmanaged", AllowedActions: []string{"manage"}}
		if item.IsLoopback || item.MAC == "" || isSegmentOwnedOrVirtual(item.IfName, snapshot.Segments) {
			view.AllowedActions = []string{}
		}
		if managed, exists := byMAC[strings.ToLower(item.MAC)]; exists {
			view.Managed = &managed
			view.BindingState = "managed"
			view.AllowedActions = []string{"unmanage"}
			delete(byMAC, strings.ToLower(item.MAC))
		}
		views = append(views, view)
	}
	for _, managed := range byMAC {
		views = append(views, domain.InterfaceView{ObservedInterface: domain.ObservedInterface{ObservedID: "missing:" + managed.ID, MAC: managed.PermanentMAC}, Managed: &managed, BindingState: "missing", AllowedActions: []string{"unmanage", "rebind"}})
	}
	return snapshot, views, nil
}

func isSegmentOwnedOrVirtual(ifname string, segments []domain.NetworkSegment) bool {
	for _, segment := range segments {
		if segment.BridgeName == ifname {
			return true
		}
	}
	return ifname == "docker0" || strings.HasPrefix(ifname, "br-") || strings.HasPrefix(ifname, "veth") || strings.HasPrefix(ifname, "rfv")
}

func (s *InterfaceService) Manage(ctx context.Context, expectedGeneration int64, observedID string, request domain.InterfaceConfigRequest) (generation int64, item domain.ManagedInterface, resultErr error) {
	objectID := observedID
	defer func() {
		if item.ID != "" {
			objectID = item.ID
		}
		recordConfigAudit(s.audit, ctx, "interface.manage", "interface", objectID, expectedGeneration, generation, resultErr)
	}()
	if err := validateRequest(request); err != nil {
		return 0, item, err
	}
	_, views, err := s.List(ctx)
	if err != nil {
		return 0, domain.ManagedInterface{}, err
	}
	for _, view := range views {
		if view.ObservedID != observedID {
			continue
		}
		if view.IsLoopback || view.MAC == "" {
			return 0, domain.ManagedInterface{}, fmt.Errorf("the selected interface cannot be managed")
		}
		if !containsAction(view.AllowedActions, "manage") {
			return 0, domain.ManagedInterface{}, fmt.Errorf("the selected interface is owned by a network segment or is virtual")
		}
		if view.Managed != nil {
			return 0, domain.ManagedInterface{}, fmt.Errorf("the selected interface is already managed")
		}
		now := time.Now().UTC()
		item = domain.ManagedInterface{ID: uuid.NewString(), DisplayName: request.DisplayName, PermanentMAC: view.MAC, Purpose: request.Purpose, IPv4: request.IPv4, DefaultRoute: request.DefaultRoute, MTU: request.MTU, CreatedAt: now, UpdatedAt: now}
		generation, resultErr = s.repository.Create(ctx, expectedGeneration, item)
		return generation, item, resultErr
	}
	return 0, domain.ManagedInterface{}, store.ErrNotFound
}

func containsAction(actions []string, expected string) bool {
	for _, action := range actions {
		if action == expected {
			return true
		}
	}
	return false
}

func (s *InterfaceService) Unmanage(ctx context.Context, expectedGeneration int64, id string) (generation int64, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "interface.unmanage", "interface", id, expectedGeneration, generation, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, err
	}
	if snapshot.Generation != expectedGeneration {
		return 0, store.ErrGenerationConflict
	}
	for _, segment := range snapshot.Segments {
		for _, attachment := range segment.Attachments {
			if attachment.InterfaceID == id {
				return 0, fmt.Errorf("interface is attached to network segment %s", segment.ID)
			}
		}
	}
	for _, uplink := range snapshot.Uplinks {
		if uplink.InterfaceID == id {
			return 0, fmt.Errorf("interface is used by uplink %s", uplink.ID)
		}
	}
	return s.repository.Delete(ctx, expectedGeneration, id)
}

func validateRequest(request domain.InterfaceConfigRequest) error {
	if strings.TrimSpace(request.DisplayName) == "" {
		return fmt.Errorf("displayName is required")
	}
	if !request.Purpose.Valid() {
		return fmt.Errorf("purpose is invalid")
	}
	if !request.IPv4.Method.Valid() {
		return fmt.Errorf("ipv4.method is invalid")
	}
	if request.Purpose == domain.PurposeWAN && request.IPv4.Method == domain.IPv4None {
		return fmt.Errorf("a WAN interface requires DHCP or static IPv4")
	}
	if request.Purpose == domain.PurposeWAN && request.IPv4.Method == domain.IPv4Static {
		prefix, err := netip.ParsePrefix(request.IPv4.CIDR)
		if err != nil || !prefix.Addr().Is4() {
			return fmt.Errorf("static WAN requires an IPv4 CIDR")
		}
		gateway, err := netip.ParseAddr(request.IPv4.Gateway)
		if err != nil || !gateway.Is4() {
			return fmt.Errorf("static WAN requires an IPv4 gateway")
		}
	}
	if (request.Purpose == domain.PurposeLANPort || request.Purpose == domain.PurposeSegmentPort) && request.IPv4.Method != domain.IPv4None {
		return fmt.Errorf("a network segment port must not have an IPv4 configuration")
	}
	if request.Purpose != domain.PurposeWAN && request.DefaultRoute {
		return fmt.Errorf("only a WAN interface can provide the default route")
	}
	if request.MTU != 0 && (request.MTU < 576 || request.MTU > 9216) {
		return fmt.Errorf("mtu must be between 576 and 9216")
	}
	return nil
}
