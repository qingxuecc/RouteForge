package service

import (
	"testing"

	"routeforge/internal/domain"
)

func TestValidateUplinkHealthTargetRejectsCommandAndAddressAmbiguity(t *testing.T) {
	snapshot := domain.ConfigSnapshot{Interfaces: []domain.ManagedInterface{{ID: "wan-port", Purpose: domain.PurposeWAN}}}
	base := domain.Uplink{ID: "wan", Name: "WAN", Type: domain.UplinkEthernet, InterfaceID: "wan-port", Enabled: true}
	for _, target := range []string{"1.1.1.1", "2001:4860:4860::8888", "probe.example.net"} {
		item := base
		item.HealthTarget = target
		if err := validateUplink(item, snapshot, false); err != nil {
			t.Fatalf("valid target %q rejected: %v", target, err)
		}
	}
	for _, target := range []string{"-c1", "probe target", "bad_name.example", "0.0.0.0", "::"} {
		item := base
		item.HealthTarget = target
		if err := validateUplink(item, snapshot, false); err == nil {
			t.Fatalf("invalid target %q accepted", target)
		}
	}
}

func TestValidatePPPoEPasswordRejectsKeyfileInjection(t *testing.T) {
	for _, password := range []string{"line-one\nline-two", "value\rreplacement", "value\x00suffix"} {
		if err := validatePPPoEPassword(password); err == nil {
			t.Fatalf("unsafe password %q accepted", password)
		}
	}
	if err := validatePPPoEPassword("safe password with spaces"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
}
