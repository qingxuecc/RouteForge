package store

import (
	"encoding/json"
	"strings"
	"time"

	"routeforge/internal/domain"
)

type configStateRecord struct {
	ID         int   `gorm:"column:id;primaryKey"`
	Generation int64 `gorm:"column:generation;not null"`
}

func (configStateRecord) TableName() string { return "config_state" }

type networkSettingsRecord struct {
	ID      int    `gorm:"column:id;primaryKey"`
	Content string `gorm:"column:content;not null"`
}

func (networkSettingsRecord) TableName() string { return "network_settings" }

type networkSegmentRecord struct {
	ID         string `gorm:"column:id;primaryKey"`
	Kind       string `gorm:"column:kind;not null"`
	BridgeName string `gorm:"column:bridge_name;not null;unique"`
	Content    string `gorm:"column:content;not null"`
}

func (networkSegmentRecord) TableName() string { return "network_segments" }

type wireGuardTunnelRecord struct {
	ID               string `gorm:"column:id;primaryKey"`
	InterfaceName    string `gorm:"column:interface_name;not null;unique"`
	ListenPort       uint16 `gorm:"column:listen_port;not null;unique"`
	Content          string `gorm:"column:content;not null"`
	SecretKeyID      string `gorm:"column:secret_key_id;not null"`
	SecretCiphertext []byte `gorm:"column:secret_ciphertext;not null"`
}

func (wireGuardTunnelRecord) TableName() string { return "wireguard_tunnels" }

type ipv6ConfigRecord struct {
	ID      int    `gorm:"column:id;primaryKey"`
	Content string `gorm:"column:content;not null"`
}

func (ipv6ConfigRecord) TableName() string { return "network_ipv6" }

type uplinkRecord struct {
	ID               string `gorm:"column:id;primaryKey"`
	Type             string `gorm:"column:type;not null"`
	InterfaceID      string `gorm:"column:interface_id;not null"`
	Content          string `gorm:"column:content;not null"`
	SecretKeyID      string `gorm:"column:secret_key_id;not null"`
	SecretCiphertext []byte `gorm:"column:secret_ciphertext;not null"`
}

func (uplinkRecord) TableName() string { return "uplinks" }

type wanGroupRecord struct {
	ID      string `gorm:"column:id;primaryKey"`
	Content string `gorm:"column:content;not null"`
}

func (wanGroupRecord) TableName() string { return "wan_groups" }

type routingPolicyRecord struct {
	ID       string `gorm:"column:id;primaryKey"`
	Priority int    `gorm:"column:priority;not null;unique"`
	Content  string `gorm:"column:content;not null"`
}

func (routingPolicyRecord) TableName() string { return "routing_policies" }

type qosPolicyRecord struct {
	ID       string `gorm:"column:id;primaryKey"`
	UplinkID string `gorm:"column:uplink_id;not null;unique"`
	Content  string `gorm:"column:content;not null"`
}

func (qosPolicyRecord) TableName() string { return "qos_policies" }

type managedInterfaceRecord struct {
	ID            string `gorm:"column:id;primaryKey"`
	DisplayName   string `gorm:"column:display_name;not null"`
	PermanentMAC  string `gorm:"column:permanent_mac;not null;unique"`
	Purpose       string `gorm:"column:purpose;not null"`
	IPv4Method    string `gorm:"column:ipv4_method;not null"`
	IPv4CIDR      string `gorm:"column:ipv4_cidr;not null"`
	IPv4Gateway   string `gorm:"column:ipv4_gateway;not null"`
	IPv4DNS       string `gorm:"column:ipv4_dns;not null"`
	DefaultRoute  bool   `gorm:"column:default_route;not null"`
	MTU           int    `gorm:"column:mtu;not null"`
	CreatedAtText string `gorm:"column:created_at;not null"`
	UpdatedAtText string `gorm:"column:updated_at;not null"`
}

func (managedInterfaceRecord) TableName() string { return "managed_interfaces" }

type portForwardRecord struct {
	ID             string `gorm:"column:id;primaryKey"`
	Name           string `gorm:"column:name;not null"`
	WANInterfaceID string `gorm:"column:wan_interface_id;not null"`
	Protocol       string `gorm:"column:protocol;not null"`
	ExternalPort   uint16 `gorm:"column:external_port;not null"`
	TargetZone     string `gorm:"column:target_zone;not null"`
	TargetIP       string `gorm:"column:target_ip;not null"`
	TargetPort     uint16 `gorm:"column:target_port;not null"`
	CreatedAtText  string `gorm:"column:created_at;not null"`
	UpdatedAtText  string `gorm:"column:updated_at;not null"`
}

func (portForwardRecord) TableName() string { return "port_forwards" }

type trafficRuleRecord struct {
	ID       string `gorm:"column:id;primaryKey"`
	Priority int    `gorm:"column:priority;not null"`
	Content  string `gorm:"column:content;not null"`
}

func (trafficRuleRecord) TableName() string { return "traffic_rules" }

func portForwardRecordFromDomain(item domain.PortForward) portForwardRecord {
	return portForwardRecord{
		ID: item.ID, Name: item.Name, WANInterfaceID: item.WANInterfaceID, Protocol: string(item.Protocol),
		ExternalPort: item.ExternalPort, TargetZone: string(item.TargetZone), TargetIP: item.TargetIP, TargetPort: item.TargetPort,
		CreatedAtText: item.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAtText: item.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (r portForwardRecord) toDomain() (domain.PortForward, error) {
	createdAt, err := parseTime(r.CreatedAtText)
	if err != nil {
		return domain.PortForward{}, err
	}
	updatedAt, err := parseTime(r.UpdatedAtText)
	if err != nil {
		return domain.PortForward{}, err
	}
	return domain.PortForward{
		ID: r.ID, Name: r.Name, WANInterfaceID: r.WANInterfaceID, Protocol: domain.TransportProtocol(r.Protocol),
		ExternalPort: r.ExternalPort, TargetZone: domain.ZoneID(r.TargetZone), TargetIP: r.TargetIP, TargetPort: r.TargetPort,
		CreatedAt: createdAt, UpdatedAt: updatedAt,
	}, nil
}

func managedInterfaceRecordFromDomain(item domain.ManagedInterface) (managedInterfaceRecord, error) {
	dns, err := json.Marshal(item.IPv4.DNS)
	if err != nil {
		return managedInterfaceRecord{}, err
	}
	return managedInterfaceRecord{
		ID:            item.ID,
		DisplayName:   item.DisplayName,
		PermanentMAC:  strings.ToLower(item.PermanentMAC),
		Purpose:       string(item.Purpose),
		IPv4Method:    string(item.IPv4.Method),
		IPv4CIDR:      item.IPv4.CIDR,
		IPv4Gateway:   item.IPv4.Gateway,
		IPv4DNS:       string(dns),
		DefaultRoute:  item.DefaultRoute,
		MTU:           item.MTU,
		CreatedAtText: item.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAtText: item.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}, nil
}

func (r managedInterfaceRecord) toDomain() (domain.ManagedInterface, error) {
	item := domain.ManagedInterface{
		ID:           r.ID,
		DisplayName:  r.DisplayName,
		PermanentMAC: r.PermanentMAC,
		Purpose:      domain.InterfacePurpose(r.Purpose),
		IPv4: domain.IPv4Config{
			Method:  domain.IPv4Method(r.IPv4Method),
			CIDR:    r.IPv4CIDR,
			Gateway: r.IPv4Gateway,
		},
		DefaultRoute: r.DefaultRoute,
		MTU:          r.MTU,
	}
	if err := json.Unmarshal([]byte(r.IPv4DNS), &item.IPv4.DNS); err != nil {
		return item, err
	}
	createdAt, err := parseTime(r.CreatedAtText)
	if err != nil {
		return item, err
	}
	updatedAt, err := parseTime(r.UpdatedAtText)
	if err != nil {
		return item, err
	}
	item.CreatedAt, item.UpdatedAt = createdAt, updatedAt
	return item, nil
}

type changeSetRecord struct {
	ID                   string  `gorm:"column:id;primaryKey"`
	BaseGeneration       int64   `gorm:"column:base_generation;not null"`
	State                string  `gorm:"column:state;not null"`
	Plan                 string  `gorm:"column:plan;not null"`
	Config               string  `gorm:"column:config;not null"`
	WarningsAcknowledged bool    `gorm:"column:warnings_acknowledged;not null;default:false"`
	Actor                string  `gorm:"column:actor;not null;default:system"`
	SessionID            string  `gorm:"column:session_id;not null;default:''"`
	CreatedAtText        string  `gorm:"column:created_at;not null"`
	ConfirmationDeadline *string `gorm:"column:confirmation_deadline"`
	Failure              string  `gorm:"column:failure;not null"`
}

func (changeSetRecord) TableName() string { return "changesets" }

func changeSetRecordFromDomain(item domain.ChangeSet) changeSetRecord {
	return changeSetRecord{
		ID:                   item.ID,
		BaseGeneration:       item.BaseGeneration,
		State:                string(item.State),
		Plan:                 string(item.Plan),
		Config:               string(item.Config),
		WarningsAcknowledged: item.WarningsAcknowledged,
		Actor:                item.Actor,
		SessionID:            item.SessionID,
		CreatedAtText:        item.CreatedAt.UTC().Format(time.RFC3339Nano),
		ConfirmationDeadline: formatNullableTime(item.ConfirmationDeadline),
		Failure:              item.Failure,
	}
}

func (r changeSetRecord) toDomain() (domain.ChangeSet, error) {
	createdAt, err := parseTime(r.CreatedAtText)
	if err != nil {
		return domain.ChangeSet{}, err
	}
	item := domain.ChangeSet{
		ID:                   r.ID,
		BaseGeneration:       r.BaseGeneration,
		State:                domain.ChangeSetState(r.State),
		Plan:                 json.RawMessage(r.Plan),
		Config:               json.RawMessage(r.Config),
		WarningsAcknowledged: r.WarningsAcknowledged,
		Actor:                r.Actor,
		SessionID:            r.SessionID,
		CreatedAt:            createdAt,
		Failure:              r.Failure,
	}
	if r.ConfirmationDeadline != nil {
		deadline, err := parseTime(*r.ConfirmationDeadline)
		if err != nil {
			return domain.ChangeSet{}, err
		}
		item.ConfirmationDeadline = &deadline
	}
	return item, nil
}

type snapshotRecord struct {
	ChangeSetID string `gorm:"column:changeset_id;primaryKey"`
	Position    int    `gorm:"column:position;primaryKey"`
	Participant string `gorm:"column:participant;not null"`
	Content     string `gorm:"column:content;not null"`
	CreatedAt   string `gorm:"column:created_at;not null"`
}

func (snapshotRecord) TableName() string { return "snapshots" }

func (r snapshotRecord) toDomain() (domain.ChangeSetSnapshot, error) {
	createdAt, err := parseTime(r.CreatedAt)
	if err != nil {
		return domain.ChangeSetSnapshot{}, err
	}
	return domain.ChangeSetSnapshot{
		ChangeSetID: r.ChangeSetID,
		Position:    r.Position,
		Participant: r.Participant,
		Content:     json.RawMessage(r.Content),
		CreatedAt:   createdAt,
	}, nil
}

func formatNullableTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339Nano)
	return &formatted
}

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}
