package service

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"routeforge/internal/domain"
	"routeforge/internal/store"
)

type QoSRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	PutQoSPolicy(context.Context, int64, domain.QoSPolicy, bool) (int64, error)
	DeleteQoSPolicy(context.Context, int64, string) (int64, error)
}

type QoSService struct {
	repository QoSRepository
	audit      AuditRecorder
}

func NewQoSService(repository QoSRepository, audit ...AuditRecorder) *QoSService {
	service := &QoSService{repository: repository}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *QoSService) List(ctx context.Context) (int64, []domain.QoSPolicy, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.QoSPolicies, err
}

func (s *QoSService) Create(ctx context.Context, generation int64, item domain.QoSPolicy) (next int64, result domain.QoSPolicy, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "qos.create", "qos_policy", item.ID, generation, next, resultErr)
	}()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	result = normalizeQoS(item)
	for _, existing := range snapshot.QoSPolicies {
		if existing.ID == result.ID || existing.UplinkID == result.UplinkID {
			return 0, result, fmt.Errorf("QoS policy ID and uplink must be unique")
		}
	}
	if err := validateQoS(result, snapshot); err != nil {
		return 0, result, err
	}
	next, resultErr = s.repository.PutQoSPolicy(ctx, generation, result, true)
	return next, result, resultErr
}

func (s *QoSService) Update(ctx context.Context, generation int64, id string, item domain.QoSPolicy) (next int64, result domain.QoSPolicy, resultErr error) {
	defer func() { recordConfigAudit(s.audit, ctx, "qos.update", "qos_policy", id, generation, next, resultErr) }()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, result, err
	}
	if snapshot.Generation != generation {
		return 0, result, store.ErrGenerationConflict
	}
	found := false
	for _, existing := range snapshot.QoSPolicies {
		if existing.ID == id {
			found = true
		}
		if existing.ID != id && existing.UplinkID == item.UplinkID {
			return 0, result, fmt.Errorf("an uplink can have only one QoS policy")
		}
	}
	if !found {
		return 0, result, store.ErrNotFound
	}
	item.ID = id
	result = normalizeQoS(item)
	if err := validateQoS(result, snapshot); err != nil {
		return 0, result, err
	}
	next, resultErr = s.repository.PutQoSPolicy(ctx, generation, result, false)
	return next, result, resultErr
}

func (s *QoSService) Delete(ctx context.Context, generation int64, id string) (next int64, resultErr error) {
	defer func() { recordConfigAudit(s.audit, ctx, "qos.delete", "qos_policy", id, generation, next, resultErr) }()
	return s.repository.DeleteQoSPolicy(ctx, generation, id)
}

var dscpPattern = regexp.MustCompile(`^(CS[0-7]|AF[1-4][1-3]|EF|LE)$`)

func normalizeQoS(item domain.QoSPolicy) domain.QoSPolicy {
	item.ID, item.Name, item.UplinkID = strings.TrimSpace(item.ID), strings.TrimSpace(item.Name), strings.TrimSpace(item.UplinkID)
	for index := range item.Classification {
		item.Classification[index].ID = strings.TrimSpace(item.Classification[index].ID)
		item.Classification[index].Name = strings.TrimSpace(item.Classification[index].Name)
		item.Classification[index].DSCP = strings.ToUpper(strings.TrimSpace(item.Classification[index].DSCP))
		item.Classification[index].SegmentID = strings.TrimSpace(item.Classification[index].SegmentID)
		item.Classification[index].HostCIDR = strings.TrimSpace(item.Classification[index].HostCIDR)
	}
	return item
}

func validateQoS(item domain.QoSPolicy, snapshot domain.ConfigSnapshot) error {
	if !uplinkIDPattern.MatchString(item.ID) || item.Name == "" || uplinkByID(snapshot.Uplinks, item.UplinkID) == nil {
		return fmt.Errorf("QoS policy identity and uplink are required")
	}
	if item.UploadKbit < 64 || item.UploadKbit > 10_000_000 || item.DownloadKbit < 64 || item.DownloadKbit > 10_000_000 {
		return fmt.Errorf("QoS rates must be between 64 and 10000000 kbit/s")
	}
	if !item.Diffserv.Valid() || item.RTTMillis < 1 || item.RTTMillis > 1000 || item.LinkOverhead < -64 || item.LinkOverhead > 256 {
		return fmt.Errorf("CAKE diffserv, RTT, or link overhead is invalid")
	}
	segments, classes := map[string]bool{}, map[string]bool{}
	for _, segment := range snapshot.Segments {
		segments[segment.ID] = true
	}
	for _, class := range item.Classification {
		if !uplinkIDPattern.MatchString(class.ID) || class.Name == "" || classes[class.ID] {
			return fmt.Errorf("QoS class identity must be unique")
		}
		classes[class.ID] = true
		if class.DSCP == "" && class.SegmentID == "" && class.HostCIDR == "" {
			return fmt.Errorf("QoS class requires a DSCP, segment, or host selector")
		}
		if class.DSCP != "" && !dscpPattern.MatchString(class.DSCP) {
			return fmt.Errorf("QoS class DSCP is invalid")
		}
		if class.SegmentID != "" && !segments[class.SegmentID] {
			return fmt.Errorf("QoS class references an unknown segment")
		}
		if class.HostCIDR != "" {
			if _, err := netip.ParsePrefix(class.HostCIDR); err != nil {
				return fmt.Errorf("QoS class host CIDR is invalid")
			}
		}
	}
	return nil
}
