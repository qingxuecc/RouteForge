package service

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"routeforge/internal/domain"
)

var ErrDockerTargetUnavailable = errors.New("Docker Engine must be available to validate a Docker port-forward target")

func validatePortForwardRequest(request domain.PortForwardRequest, config domain.ConfigSnapshot, inventory *domain.DockerInventory, excludeID string) error {
	if name := strings.TrimSpace(request.Name); name == "" || len(name) > 80 {
		return fmt.Errorf("name must contain 1-80 characters")
	}
	if !request.Protocol.Valid() {
		return fmt.Errorf("protocol must be tcp or udp")
	}
	if request.ExternalPort == 0 || request.TargetPort == 0 {
		return fmt.Errorf("externalPort and targetPort must be between 1 and 65535")
	}
	if request.TargetZone != domain.ZoneLAN && request.TargetZone != domain.ZoneDocker {
		return fmt.Errorf("targetZone must be lan or docker")
	}
	if !configuredWANMatches(config.Interfaces, request.WANInterfaceID) {
		return fmt.Errorf("wanInterfaceId must reference the configured WAN interface")
	}
	for _, item := range config.PortForwards {
		if item.ID != excludeID && item.WANInterfaceID == request.WANInterfaceID && item.Protocol == request.Protocol && item.ExternalPort == request.ExternalPort {
			return fmt.Errorf("external %s port %d is already forwarded on this WAN", request.Protocol, request.ExternalPort)
		}
	}
	target, err := netip.ParseAddr(strings.TrimSpace(request.TargetIP))
	if err != nil || !target.Is4() {
		return fmt.Errorf("targetIp must be an IPv4 address")
	}
	if request.TargetZone == domain.ZoneLAN {
		if err := validateLANTarget(target, config.LAN.CIDR); err != nil {
			return err
		}
		if inventory != nil && inventory.PublishedPortConflicts(request.Protocol, request.ExternalPort, "", 0) {
			return fmt.Errorf("external port conflicts with a Docker published port")
		}
		return nil
	}
	return validateDockerTarget(target, request, inventory)
}

func configuredWANMatches(interfaces []domain.ManagedInterface, id string) bool {
	for _, item := range interfaces {
		if item.ID == id && item.Purpose == domain.PurposeWAN {
			return true
		}
	}
	return false
}

func validateLANTarget(target netip.Addr, lanCIDR string) error {
	lan, err := netip.ParsePrefix(lanCIDR)
	if err != nil || !lan.Addr().Is4() {
		return fmt.Errorf("LAN CIDR is invalid")
	}
	if !lan.Contains(target) || target == lan.Addr() {
		return fmt.Errorf("LAN targetIp must be a client address inside the LAN CIDR")
	}
	return nil
}

func validateDockerTarget(target netip.Addr, request domain.PortForwardRequest, inventory *domain.DockerInventory) error {
	if inventory == nil || !inventory.Available {
		return ErrDockerTargetUnavailable
	}
	publishedTarget, ok := inventory.ResolvePublishedTarget(target, request.Protocol, request.TargetPort)
	if !ok {
		return fmt.Errorf("Docker targetIp and targetPort must identify a port published from a container on a bridge network")
	}
	if inventory.PublishedPortConflicts(request.Protocol, request.ExternalPort, publishedTarget.ContainerID, request.TargetPort) {
		return fmt.Errorf("external port conflicts with a different Docker published port")
	}
	return nil
}
