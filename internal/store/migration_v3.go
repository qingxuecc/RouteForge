package store

import (
	"encoding/json"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"routeforge/internal/domain"
)

// migrateV3 introduces the common LAN/Guest segment model and imports the
// legacy LAN settings as the immutable default segment.
func migrateV3(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE TABLE IF NOT EXISTS network_segments (
		id TEXT PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('lan', 'guest')),
		bridge_name TEXT NOT NULL UNIQUE, content TEXT NOT NULL
	)`).Error; err != nil {
		return err
	}
	settings, err := readNetworkSettings(tx)
	if err != nil {
		return err
	}
	segment := defaultLANSegment(settings)
	content, err := json.Marshal(segment)
	if err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&networkSegmentRecord{
		ID: segment.ID, Kind: string(segment.Kind), BridgeName: segment.BridgeName, Content: string(content),
	}).Error
}

func defaultLANSegment(settings domain.NetworkSettings) domain.NetworkSegment {
	attachments := make([]domain.SegmentAttachment, 0, len(settings.LAN.PortInterfaceIDs))
	for _, id := range settings.LAN.PortInterfaceIDs {
		attachments = append(attachments, domain.SegmentAttachment{InterfaceID: id, Mode: domain.AttachmentAccess})
	}
	return domain.NetworkSegment{
		ID: "lan", Name: "LAN", Kind: domain.SegmentLAN, BridgeName: settings.LAN.BridgeName,
		IPv4CIDR: settings.LAN.CIDR, DHCP: settings.DHCP, Attachments: attachments,
	}
}
