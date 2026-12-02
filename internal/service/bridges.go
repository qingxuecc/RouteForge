package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type BridgeInspector interface {
	Bridges(context.Context) ([]domain.ObservedBridge, error)
}

type BridgeRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	AdoptNetworkBridge(context.Context, int64, domain.NetworkSegment, []domain.ManagedInterface) (int64, error)
}

type BridgeService struct {
	repository BridgeRepository
	inspector  BridgeInspector
	audit      AuditRecorder
}

func NewBridgeService(repository BridgeRepository, inspector BridgeInspector, audit ...AuditRecorder) *BridgeService {
	service := &BridgeService{repository: repository, inspector: inspector}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *BridgeService) List(ctx context.Context) (int64, []domain.BridgeCandidate, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, nil, err
	}
	bridges, err := s.inspector.Bridges(ctx)
	if err != nil {
		return 0, nil, err
	}
	return snapshot.Generation, buildBridgeCandidates(snapshot, bridges), nil
}

// ValidateSegment prevents the regular segment editor from silently claiming
// an existing bridge. External profiles must first be recorded through Adopt.
func (s *BridgeService) ValidateSegment(ctx context.Context, snapshot domain.ConfigSnapshot, segment domain.NetworkSegment) error {
	observed, err := s.inspector.Bridges(ctx)
	if err != nil {
		return fmt.Errorf("inspect existing bridges: %w", err)
	}
	for _, candidate := range buildBridgeCandidates(snapshot, observed) {
		if candidate.Observed.IfName != segment.BridgeName {
			continue
		}
		if hasBridgeErrors(candidate.Conflicts) {
			return fmt.Errorf("bridge %s conflicts with existing system configuration", segment.BridgeName)
		}
		if candidate.Ownership == domain.BridgeOwnershipRouteForge {
			continue
		}
		allowed := make(map[string]bool, len(segment.TakeoverConnectionIDs))
		for _, id := range segment.TakeoverConnectionIDs {
			allowed[id] = true
		}
		for _, id := range candidate.TakeoverConnectionIDs {
			if !allowed[id] {
				return fmt.Errorf("bridge %s is managed by external NetworkManager profile %s; import it before saving", segment.BridgeName, id)
			}
		}
	}
	return nil
}

func (s *BridgeService) Adopt(ctx context.Context, expectedGeneration int64, ifname string, request domain.BridgeAdoptionRequest) (next int64, result domain.NetworkSegment, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "bridge.adopt", "network_bridge", ifname, expectedGeneration, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != expectedGeneration {
		return 0, result, store.ErrGenerationConflict
	}
	observed, err := s.inspector.Bridges(ctx)
	if err != nil {
		return 0, result, err
	}
	var candidate *domain.BridgeCandidate
	for _, item := range buildBridgeCandidates(snapshot, observed) {
		if item.Observed.IfName == ifname {
			copy := item
			candidate = &copy
			break
		}
	}
	if candidate == nil {
		return 0, result, store.ErrNotFound
	}
	if !candidate.Adoptable {
		return 0, result, fmt.Errorf("bridge %s has blocking conflicts", ifname)
	}
	request.SegmentID = strings.TrimSpace(request.SegmentID)
	if candidate.ConfiguredSegmentID != "" && request.SegmentID != candidate.ConfiguredSegmentID {
		return 0, result, fmt.Errorf("bridge %s is already associated with segment %s", ifname, candidate.ConfiguredSegmentID)
	}
	if candidate.ConfiguredSegmentID == "" {
		for _, segment := range snapshot.Segments {
			if segment.ID == request.SegmentID {
				return 0, result, fmt.Errorf("network segment ID %s already exists", request.SegmentID)
			}
		}
	}
	result = domain.NetworkSegment{
		ID: request.SegmentID, Name: strings.TrimSpace(request.Name), Kind: request.Kind,
		BridgeName: ifname, IPv4CIDR: strings.TrimSpace(request.IPv4CIDR), DHCP: request.DHCP,
		TakeoverConnectionIDs: append([]string(nil), candidate.TakeoverConnectionIDs...),
	}
	managedByMAC := make(map[string]domain.ManagedInterface, len(snapshot.Interfaces))
	for _, item := range snapshot.Interfaces {
		managedByMAC[strings.ToLower(item.PermanentMAC)] = item
	}
	now := time.Now().UTC()
	created := make([]domain.ManagedInterface, 0)
	for _, port := range candidate.Observed.Ports {
		if port.MAC == "" {
			return 0, domain.NetworkSegment{}, fmt.Errorf("bridge port %s has no stable MAC address", port.IfName)
		}
		managed, exists := managedByMAC[strings.ToLower(port.MAC)]
		if !exists {
			managed = domain.ManagedInterface{
				ID: uuid.NewString(), DisplayName: port.IfName, PermanentMAC: port.MAC,
				Purpose: domain.PurposeSegmentPort, IPv4: domain.IPv4Config{Method: domain.IPv4None},
				MTU: port.MTU, CreatedAt: now, UpdatedAt: now,
			}
			created = append(created, managed)
		}
		result.Attachments = append(result.Attachments, domain.SegmentAttachment{InterfaceID: managed.ID, Mode: domain.AttachmentAccess})
	}
	projected := snapshot
	projected.Interfaces = append(append([]domain.ManagedInterface(nil), snapshot.Interfaces...), created...)
	found := false
	for index := range projected.Segments {
		if projected.Segments[index].ID == result.ID {
			projected.Segments[index] = result
			found = true
			break
		}
	}
	if !found {
		projected.Segments = append(projected.Segments, result)
	}
	if err := validateSegmentDraft(projected); err != nil {
		return 0, domain.NetworkSegment{}, err
	}
	next, resultErr = s.repository.AdoptNetworkBridge(ctx, expectedGeneration, result, created)
	return next, result, resultErr
}
