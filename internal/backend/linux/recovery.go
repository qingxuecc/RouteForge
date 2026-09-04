package linux

import (
	"context"
	"fmt"

	"routeforge/internal/backend/dnsmasq"
	"routeforge/internal/backend/networkmanager"
	"routeforge/internal/backend/nftables"
	"routeforge/internal/backend/systemd"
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
