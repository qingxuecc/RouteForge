package service

import (
	"context"

	"routeforge/internal/domain"
)

type ZoneInterfaceReader interface {
	List(context.Context) (domain.ConfigSnapshot, []domain.InterfaceView, error)
}

type DockerInventoryReader interface {
	List(context.Context) (domain.DockerInventory, error)
}

type ZoneService struct {
	interfaces ZoneInterfaceReader
	docker     DockerInventoryReader
}

func NewZoneService(interfaces ZoneInterfaceReader, docker DockerInventoryReader) *ZoneService {
	return &ZoneService{interfaces: interfaces, docker: docker}
}

func (s *ZoneService) List(ctx context.Context) (domain.ZoneOverview, error) {
	config, interfaces, err := s.interfaces.List(ctx)
	if err != nil {
		return domain.ZoneOverview{}, err
	}
	inventory, err := s.docker.List(ctx)
	if err != nil {
		return domain.ZoneOverview{}, err
	}
	return buildZoneOverview(config, interfaces, inventory), nil
}

func buildZoneOverview(config domain.ConfigSnapshot, interfaces []domain.InterfaceView, inventory domain.DockerInventory) domain.ZoneOverview {
	observedNames := observedInterfaceNames(interfaces)
	lan := domain.Zone{ID: domain.ZoneLAN, Name: "LAN", InputPolicy: domain.ZoneInputRestricted, Members: []domain.ZoneMember{}}
	guest := domain.Zone{ID: domain.ZoneGuest, Name: "Guest", InputPolicy: domain.ZoneInputRestricted, Members: []domain.ZoneMember{}}
	if len(config.Segments) == 0 {
		lan.Members = append(lan.Members, segmentZoneMember(domain.NetworkSegment{ID: "lan", Name: "LAN", BridgeName: config.LAN.BridgeName, IPv4CIDR: config.LAN.CIDR}))
	} else {
		for _, segment := range config.Segments {
			member := segmentZoneMember(segment)
			if segment.Kind == domain.SegmentGuest {
				guest.Members = append(guest.Members, member)
			} else {
				lan.Members = append(lan.Members, member)
			}
		}
	}
	wan := domain.Zone{ID: domain.ZoneWAN, Name: "WAN", InputPolicy: domain.ZoneInputDrop, Members: []domain.ZoneMember{}}
	for _, item := range config.Interfaces {
		if item.Purpose != domain.PurposeWAN {
			continue
		}
		wan.Members = append(wan.Members, domain.ZoneMember{
			Kind: domain.ZoneMemberInterface, ResourceID: item.ID, Name: item.DisplayName,
			InterfaceName: observedNames[item.ID], CIDRs: nonEmptyStrings(item.IPv4.CIDR),
		})
	}
	dockerZone := domain.Zone{ID: domain.ZoneDocker, Name: "Docker", InputPolicy: domain.ZoneInputHostDefault, Members: []domain.ZoneMember{}}
	if inventory.Available {
		for _, network := range inventory.Networks {
			if network.Driver != "bridge" || network.InterfaceName == "" {
				continue
			}
			dockerZone.Members = append(dockerZone.Members, domain.ZoneMember{
				Kind: domain.ZoneMemberDockerNetwork, ResourceID: network.ID, Name: network.Name,
				InterfaceName: network.InterfaceName, CIDRs: append([]string(nil), network.IPv4Subnets...),
			})
		}
	}
	return domain.ZoneOverview{
		Generation: config.Generation, DockerAvailable: inventory.Available, DockerDiagnostic: inventory.Diagnostic,
		Zones: []domain.Zone{lan, guest, dockerZone, wan}, ForwardPolicies: domain.DefaultZoneForwardPolicies(), Ownership: domain.DefaultFirewallOwnership(),
	}
}

func segmentZoneMember(segment domain.NetworkSegment) domain.ZoneMember {
	return domain.ZoneMember{
		Kind: domain.ZoneMemberInterface, ResourceID: segment.ID, Name: segment.Name,
		InterfaceName: segment.BridgeName, CIDRs: nonEmptyStrings(segment.IPv4CIDR),
	}
}

func observedInterfaceNames(interfaces []domain.InterfaceView) map[string]string {
	result := make(map[string]string, len(interfaces))
	for _, view := range interfaces {
		if view.Managed != nil && view.BindingState == "managed" {
			result[view.Managed.ID] = view.IfName
		}
	}
	return result
}

func nonEmptyStrings(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}
