package linux

import (
	"context"
	"fmt"

	"routeforge/internal/backend/dnsmasq"
	"routeforge/internal/backend/networkmanager"
	"routeforge/internal/backend/nftables"
	"routeforge/internal/backend/pppoe"
	qosbackend "routeforge/internal/backend/qos"
	routingbackend "routeforge/internal/backend/routing"
	"routeforge/internal/backend/systemd"
	wgbackend "routeforge/internal/backend/wireguard"
	"routeforge/internal/domain"
	"routeforge/internal/transaction"
)

// BuildForRestore constructs snapshot readers without consulting live desired
// state. Docker containers and physical interfaces may have disappeared since
// apply; neither is a prerequisite for restoring the durable before-image.
// These participants are only for Restore, never Apply or Health.
func (f *ParticipantFactory) BuildForRestore(context.Context) ([]transaction.Participant, error) {
	if f.runner == nil {
		return nil, fmt.Errorf("Linux participant factory requires a command runner")
	}
	return []transaction.Participant{
		networkmanager.NewParticipant(f.runner, f.paths.NetworkManagerConnections, nil),
		systemd.NewSysctlParticipant(f.runner, f.paths.SysctlDropIn, false),
		nftables.NewParticipant(f.runner, f.paths.TemporaryDirectory, ""),
		dnsmasq.NewParticipant(f.runner, f.paths.DNSMasqInclude, ""),
	}, nil
}

func (f *ParticipantFactory) BuildForConfigRestore(ctx context.Context, config domain.ConfigSnapshot) ([]transaction.Participant, error) {
	participants, err := f.BuildForRestore(ctx)
	if err != nil {
		return participants, err
	}
	// The durable snapshot may contain external NetworkManager profiles which
	// were explicitly adopted by this frozen configuration. Preserve that
	// authorization for validation and restoration after a daemon restart.
	participants[0] = networkmanager.NewParticipantWithHealthAndTakeoverMappings(
		f.runner, f.paths.NetworkManagerConnections, nil, takeoverConnections(config.Segments), networkmanager.HealthConfig{},
	)
	hasPPPoE := false
	for _, uplink := range config.Uplinks {
		if uplink.Type == domain.UplinkPPPoE {
			hasPPPoE = true
			break
		}
	}
	if len(config.WireGuardTunnels) == 0 && !hasPPPoE && len(config.Uplinks) == 0 && len(config.QoSPolicies) == 0 {
		return participants, nil
	}
	if f.secretStore == nil {
		return nil, fmt.Errorf("network secret snapshot restore requires the master key")
	}
	withSecrets := make([]transaction.Participant, 0, len(participants)+2)
	withSecrets = append(withSecrets, participants[0])
	if len(config.WireGuardTunnels) > 0 {
		withSecrets = append(withSecrets, wgbackend.NewParticipant(f.runner, f.secretStore, f.paths.TemporaryDirectory, nil))
	}
	if hasPPPoE {
		withSecrets = append(withSecrets, pppoe.NewParticipant(f.runner, f.secretStore, f.paths.NetworkManagerConnections, nil))
	}
	if len(config.Uplinks) > 0 {
		withSecrets = append(withSecrets, routingbackend.NewParticipant(f.runner, nil))
	}
	if len(config.QoSPolicies) > 0 {
		withSecrets = append(withSecrets, qosbackend.NewRestoreParticipant(f.runner))
	}
	withSecrets = append(withSecrets, participants[1:]...)
	return withSecrets, nil
}
