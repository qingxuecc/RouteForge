package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"routeforge/internal/domain"
	"routeforge/internal/security"
	"routeforge/internal/store"
)

type UplinkRepository interface {
	Snapshot(context.Context) (domain.ConfigSnapshot, error)
	UplinkSecretEnvelope(context.Context, string) (domain.EncryptedSecret, error)
	CreateUplink(context.Context, int64, domain.Uplink, domain.EncryptedSecret) (int64, error)
	UpdateUplink(context.Context, int64, domain.Uplink, domain.EncryptedSecret) (int64, error)
	DeleteUplink(context.Context, int64, string) (int64, error)
}

type UplinkService struct {
	repository UplinkRepository
	secrets    *security.SecretStore
	audit      AuditRecorder
}

func NewUplinkService(repository UplinkRepository, secrets *security.SecretStore, audit ...AuditRecorder) *UplinkService {
	service := &UplinkService{repository: repository, secrets: secrets}
	if len(audit) > 0 {
		service.audit = audit[0]
	}
	return service
}

func (s *UplinkService) List(ctx context.Context) (int64, []domain.Uplink, error) {
	snapshot, err := s.repository.Snapshot(ctx)
	return snapshot.Generation, snapshot.Uplinks, err
}

func (s *UplinkService) Create(ctx context.Context, generation int64, request domain.UplinkRequest) (next int64, item domain.Uplink, resultErr error) {
	defer func() {
		recordConfigAudit(s.audit, ctx, "uplink.create", "uplink", request.ID, generation, next, resultErr)
	}()
	if err := validatePPPoEPassword(request.Password); err != nil {
		return 0, item, err
	}
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, item, err
	}
	if snapshot.Generation != generation {
		return 0, item, store.ErrGenerationConflict
	}
	for _, existing := range snapshot.Uplinks {
		if existing.ID == request.ID {
			return 0, item, fmt.Errorf("uplink ID already exists")
		}
	}
	item = uplinkFromRequest(request)
	if err := validateUplink(item, snapshot, request.Password != ""); err != nil {
		return 0, item, err
	}
	envelope, err := s.sealPassword(item.ID, request.Password)
	if err != nil {
		return 0, item, err
	}
	next, resultErr = s.repository.CreateUplink(ctx, generation, item, envelope)
	return next, item, resultErr
}

func (s *UplinkService) Update(ctx context.Context, generation int64, id string, request domain.UplinkRequest) (next int64, item domain.Uplink, resultErr error) {
	defer func() { recordConfigAudit(s.audit, ctx, "uplink.update", "uplink", id, generation, next, resultErr) }()
	if err := validatePPPoEPassword(request.Password); err != nil {
		return 0, item, err
	}
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, item, err
	}
	if snapshot.Generation != generation {
		return 0, item, store.ErrGenerationConflict
	}
	var existing domain.Uplink
	for _, candidate := range snapshot.Uplinks {
		if candidate.ID == id {
			existing = candidate
			break
		}
	}
	if existing.ID == "" {
		return 0, item, store.ErrNotFound
	}
	request.ID = id
	item = uplinkFromRequest(request)
	item.PasswordConfigured = request.Password != "" || existing.PasswordConfigured
	if err := validateUplink(item, snapshot, item.PasswordConfigured); err != nil {
		return 0, item, err
	}
	var envelope domain.EncryptedSecret
	if request.Password != "" {
		envelope, err = s.sealPassword(id, request.Password)
	} else if item.Type == domain.UplinkPPPoE {
		envelope, err = s.repository.UplinkSecretEnvelope(ctx, id)
	}
	if err != nil {
		return 0, item, err
	}
	next, resultErr = s.repository.UpdateUplink(ctx, generation, item, envelope)
	return next, item, resultErr
}

func (s *UplinkService) Delete(ctx context.Context, generation int64, id string) (next int64, resultErr error) {
	defer func() { recordConfigAudit(s.audit, ctx, "uplink.delete", "uplink", id, generation, next, resultErr) }()
	snapshot, err := s.repository.Snapshot(ctx)
	if err != nil {
		return 0, err
	}
	if snapshot.Generation != generation {
		return 0, store.ErrGenerationConflict
	}
	for _, group := range snapshot.WANGroups {
		for _, member := range group.Members {
			if member.UplinkID == id {
				return 0, fmt.Errorf("uplink is referenced by WAN group %s", group.ID)
			}
		}
	}
	for _, policy := range snapshot.RoutingPolicies {
		if policy.UplinkID == id {
			return 0, fmt.Errorf("uplink is referenced by routing policy %s", policy.ID)
		}
	}
	for _, policy := range snapshot.QoSPolicies {
		if policy.UplinkID == id {
			return 0, fmt.Errorf("uplink is referenced by QoS policy %s", policy.ID)
		}
	}
	return s.repository.DeleteUplink(ctx, generation, id)
}

func (s *UplinkService) sealPassword(id, password string) (domain.EncryptedSecret, error) {
	if password == "" {
		return domain.EncryptedSecret{}, nil
	}
	raw, err := json.Marshal(domain.PPPoESecret{Password: password})
	if err != nil {
		return domain.EncryptedSecret{}, err
	}
	return s.secrets.Seal("pppoe:"+id, raw)
}

func (s *UplinkService) OpenPPPoESecret(ctx context.Context, id string) (domain.PPPoESecret, error) {
	envelope, err := s.repository.UplinkSecretEnvelope(ctx, id)
	if err != nil {
		return domain.PPPoESecret{}, err
	}
	raw, err := s.secrets.Open("pppoe:"+id, envelope)
	if err != nil {
		return domain.PPPoESecret{}, err
	}
	var value domain.PPPoESecret
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("decode PPPoE secret: %w", err)
	}
	return value, nil
}

var uplinkIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
var healthHostPattern = regexp.MustCompile(`^(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?:\.(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?))*\.?$`)

func uplinkFromRequest(request domain.UplinkRequest) domain.Uplink {
	mtu, mru := request.MTU, request.MRU
	healthTarget := strings.TrimSpace(request.HealthTarget)
	if healthTarget == "" {
		healthTarget = "1.1.1.1"
	}
	if request.Type == domain.UplinkPPPoE {
		if mtu == 0 {
			mtu = 1492
		}
		if mru == 0 {
			mru = 1492
		}
	}
	return domain.Uplink{
		ID: strings.TrimSpace(request.ID), Name: strings.TrimSpace(request.Name), Type: request.Type,
		InterfaceID: strings.TrimSpace(request.InterfaceID), VLANID: request.VLANID,
		Username: strings.TrimSpace(request.Username), PasswordConfigured: request.Password != "",
		ServiceName: strings.TrimSpace(request.ServiceName), UsePeerDNS: request.UsePeerDNS,
		DNS: append([]string(nil), request.DNS...), MTU: mtu, MRU: mru, Enabled: request.Enabled,
		HealthTarget: healthTarget,
	}
}

func validateUplink(item domain.Uplink, snapshot domain.ConfigSnapshot, passwordConfigured bool) error {
	if !uplinkIDPattern.MatchString(item.ID) || item.Name == "" || !item.Type.Valid() {
		return fmt.Errorf("uplink identity or type is invalid")
	}
	physical := false
	for _, candidate := range snapshot.Interfaces {
		if candidate.ID == item.InterfaceID && candidate.Purpose == domain.PurposeWAN {
			physical = true
			break
		}
	}
	if !physical {
		return fmt.Errorf("uplink requires a managed WAN interface")
	}
	if item.VLANID < 0 || item.VLANID > 4094 {
		return fmt.Errorf("uplink VLAN ID must be 1-4094 or zero when unused")
	}
	if containsControl(item.HealthTarget) || len(item.HealthTarget) > 253 || !validHealthTarget(item.HealthTarget) {
		return fmt.Errorf("uplink health target is invalid")
	}
	if item.Type == domain.UplinkPPPoE {
		if item.Username == "" || !passwordConfigured {
			return fmt.Errorf("PPPoE username and password are required")
		}
		if containsControl(item.Username) || containsControl(item.ServiceName) {
			return fmt.Errorf("PPPoE username and service name cannot contain control characters")
		}
		if item.MTU < 576 || item.MTU > 1492 || item.MRU < 576 || item.MRU > 1492 {
			return fmt.Errorf("PPPoE MTU and MRU must be between 576 and 1492")
		}
	} else if item.VLANID != 0 || item.Username != "" || item.ServiceName != "" {
		return fmt.Errorf("Ethernet uplink cannot contain PPPoE properties")
	}
	for _, value := range item.DNS {
		address, err := netip.ParseAddr(value)
		if err != nil || !address.IsValid() {
			return fmt.Errorf("uplink DNS contains an invalid address")
		}
	}
	for _, existing := range snapshot.Uplinks {
		if existing.ID != item.ID && existing.InterfaceID == item.InterfaceID && existing.VLANID == item.VLANID {
			return fmt.Errorf("uplink parent interface and VLAN must be unique")
		}
		if existing.ID != item.ID && domain.UplinkRoutingSlot(existing.ID) == domain.UplinkRoutingSlot(item.ID) {
			return fmt.Errorf("uplink ID collides with an existing managed routing slot; choose another ID")
		}
	}
	return nil
}

func validHealthTarget(value string) bool {
	if address, err := netip.ParseAddr(value); err == nil {
		return address.IsValid() && !address.IsUnspecified()
	}
	return healthHostPattern.MatchString(value)
}

func containsControl(value string) bool {
	return strings.ContainsAny(value, "\r\n\x00")
}

func validatePPPoEPassword(value string) error {
	if len(value) > 1024 || containsControl(value) {
		return fmt.Errorf("PPPoE password must be at most 1024 bytes and cannot contain control characters")
	}
	return nil
}
