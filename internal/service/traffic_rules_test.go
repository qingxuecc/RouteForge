package service

import (
	"context"
	"testing"
	"time"

	"routeforge/internal/domain"
)

type trafficRuleRepositoryStub struct {
	snapshot domain.ConfigSnapshot
	created  domain.TrafficRule
	updated  domain.TrafficRule
	deleted  string
}

func (s *trafficRuleRepositoryStub) Snapshot(context.Context) (domain.ConfigSnapshot, error) {
	return s.snapshot, nil
}
func (s *trafficRuleRepositoryStub) CreateTrafficRule(_ context.Context, generation int64, item domain.TrafficRule) (int64, error) {
	s.created = item
	return generation + 1, nil
}
func (s *trafficRuleRepositoryStub) UpdateTrafficRule(_ context.Context, generation int64, item domain.TrafficRule) (int64, error) {
	s.updated = item
	return generation + 1, nil
}
func (s *trafficRuleRepositoryStub) DeleteTrafficRule(_ context.Context, generation int64, id string) (int64, error) {
	s.deleted = id
	return generation + 1, nil
}

func TestTrafficRuleServiceCreatesNormalizedRule(t *testing.T) {
	repository := &trafficRuleRepositoryStub{snapshot: domain.ConfigSnapshot{Generation: 4}}
	service := NewTrafficRuleService(repository)
	service.now = func() time.Time { return time.Date(2026, 9, 6, 1, 2, 3, 0, time.UTC) }
	generation, item, err := service.Create(context.Background(), 4, validTrafficRuleRequest())
	if err != nil {
		t.Fatal(err)
	}
	if generation != 5 || item.ID == "" || item.Name != "Allow HTTPS" || item.SourceCIDR != "192.0.2.0/24" || repository.created.ID != item.ID {
		t.Fatalf("item=%#v generation=%d", item, generation)
	}
}

func TestTrafficRuleServiceRejectsInvalidSelectors(t *testing.T) {
	repository := &trafficRuleRepositoryStub{snapshot: domain.ConfigSnapshot{Generation: 4}}
	service := NewTrafficRuleService(repository)
	request := validTrafficRuleRequest()
	request.Protocol = domain.TrafficProtocolICMP
	request.DestinationPort = 443
	if _, _, err := service.Create(context.Background(), 4, request); err == nil {
		t.Fatal("ICMP rule with a port was accepted")
	}
	request = validTrafficRuleRequest()
	request.Family = domain.TrafficFamilyIPv6
	if _, _, err := service.Create(context.Background(), 4, request); err == nil {
		t.Fatal("IPv4 CIDR was accepted for an IPv6 rule")
	}
}

func validTrafficRuleRequest() domain.TrafficRuleRequest {
	return domain.TrafficRuleRequest{
		Name: " Allow HTTPS ", Enabled: true, Priority: 100, Family: domain.TrafficFamilyIPv4,
		Protocol: domain.TrafficProtocolTCP, SourceZone: domain.ZoneWAN, SourceCIDR: " 192.0.2.0/24 ",
		DestinationZone: domain.ZoneDevice, DestinationPort: 443, Action: domain.TrafficActionAccept,
	}
}
