// Package m2 assembles the M2 network artifacts. It is intentionally not
// exposed through HTTP: M3 wraps this executor in snapshot/health/rollback.
package m2

import (
	"context"
	"fmt"
	"runtime"

	"routeforge/internal/backend/dnsmasq"
	"routeforge/internal/backend/networkmanager"
	"routeforge/internal/backend/nftables"
	"routeforge/internal/domain"
)

type NetworkApplier interface {
	Apply(context.Context, []networkmanager.Profile) error
}
type FirewallApplier interface {
	Apply(context.Context, string) error
}
type DHCPApplier interface {
	Apply(context.Context, string) error
}
type ForwardingApplier interface {
	ApplyIPv4Forwarding(context.Context, bool) error
}

type Executor struct {
	Network    NetworkApplier
	Firewall   FirewallApplier
	DHCP       DHCPApplier
	Forwarding ForwardingApplier
}

// Apply executes the M2 ordering. Do not call it from a direct request
// handler: it makes intentional host changes and requires M3 rollback cover.
func (e Executor) Apply(ctx context.Context, config domain.ConfigSnapshot, interfaceNames map[string]string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("network apply is supported only on Linux")
	}
	wanName, err := wanName(config, interfaceNames)
	if err != nil {
		return err
	}
	profiles, err := networkmanager.Render(networkmanager.RenderInput{Config: config, InterfaceNames: interfaceNames})
	if err != nil {
		return err
	}
	rules, err := nftables.Render(nftables.RenderInput{LAN: config.LAN, WANIfName: wanName})
	if err != nil {
		return err
	}
	dnsConfig, err := dnsmasq.Render(config.LAN, config.DHCP)
	if err != nil {
		return err
	}
	if err := e.Network.Apply(ctx, profiles); err != nil {
		return fmt.Errorf("apply NetworkManager profiles: %w", err)
	}
	if err := e.Forwarding.ApplyIPv4Forwarding(ctx, config.Forwarding.Enabled); err != nil {
		return fmt.Errorf("apply IPv4 forwarding: %w", err)
	}
	if err := e.Firewall.Apply(ctx, rules); err != nil {
		return fmt.Errorf("apply nftables: %w", err)
	}
	if config.DHCP.Enabled {
		if err := e.DHCP.Apply(ctx, dnsConfig); err != nil {
			return fmt.Errorf("apply dnsmasq: %w", err)
		}
	}
	return nil
}

func wanName(config domain.ConfigSnapshot, names map[string]string) (string, error) {
	for _, item := range config.Interfaces {
		if item.Purpose == domain.PurposeWAN {
			name := names[item.ID]
			if name == "" {
				return "", fmt.Errorf("WAN %s has no observed ifname", item.ID)
			}
			return name, nil
		}
	}
	return "", fmt.Errorf("no WAN interface configured")
}
