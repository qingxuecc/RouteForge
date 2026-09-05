package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"time"

	"gorm.io/gorm"
	"routeforge/internal/store"
)

const backupFormat = 1

var excludedResources = []string{"host-network-state", "NetworkManager-profiles", "nftables-rules", "dnsmasq-config", "sysctl-config", "Docker-resources", "bootstrap-token", "service-config"}
var stateTables = []string{"config_state", "managed_interfaces", "network_settings", "port_forwards", "changesets", "snapshots", "management_sessions", "audit_events"}

// Manifest describes a SQLite-only backup, not a host or authentication backup.
// SHA256 detects corruption; it does not authenticate the backup's author.
type Manifest struct {
	FormatVersion int              `json:"format_version"`
	Application   string           `json:"application"`
	Scope         string           `json:"scope"`
	CreatedAt     time.Time        `json:"created_at"`
	SchemaVersion int              `json:"schema_version"`
	Generation    int64            `json:"generation"`
	Size          int64            `json:"size_bytes"`
	SHA256        string           `json:"sha256"`
	Tables        map[string]int64 `json:"tables"`
	Excluded      []string         `json:"excluded"`
}

func databaseMetadata(db *gorm.DB) (Manifest, error) {
	version, err := store.SchemaVersion(db)
	if err != nil {
		return Manifest{}, err
	}
	var states []struct{ ID, Generation int64 }
	if err := db.Raw("SELECT id, generation FROM config_state").Scan(&states).Error; err != nil {
		return Manifest{}, err
	}
	if len(states) != 1 || states[0].ID != 1 || states[0].Generation < 0 {
		return Manifest{}, fmt.Errorf("invalid configuration generation")
	}
	counts := make(map[string]int64, len(stateTables))
	for _, table := range stateTables {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil {
			return Manifest{}, err
		}
		counts[table] = count
	}
	return Manifest{SchemaVersion: version, Generation: states[0].Generation, Tables: counts}, nil
}

func writeManifest(ctx context.Context, path string) error {
	db, err := openDatabase(ctx, path, true)
	if err != nil {
		return err
	}
	metadata, err := databaseMetadata(db)
	closeErr := closeDatabase(db)
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	file, err := openPrivate(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	metadata.Size, err = io.Copy(hash, contextReader{ctx, file})
	file.Close()
	if err != nil {
		return err
	}
	metadata.FormatVersion = backupFormat
	metadata.Application = "routeforge"
	metadata.Scope = "sqlite-state-only"
	metadata.CreatedAt = time.Now().UTC()
	metadata.SHA256 = hex.EncodeToString(hash.Sum(nil))
	metadata.Excluded = excludedResources
	manifest, err := os.OpenFile(path+".json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer manifest.Close()
	encoder := json.NewEncoder(manifest)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(metadata); err != nil {
		return err
	}
	return manifest.Sync()
}

func readManifest(path string) (Manifest, error) {
	file, err := openPrivate(path + ".json")
	if err != nil {
		return Manifest{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Manifest{}, err
	}
	if info.Size() > 64*1024 {
		return Manifest{}, fmt.Errorf("backup manifest exceeds size limit")
	}
	decoder := json.NewDecoder(io.LimitReader(file, 64*1024+1))
	decoder.DisallowUnknownFields()
	var manifest Manifest
	// Zero is a valid legacy schema/generation, but missing or null is not.
	wire := struct {
		*Manifest
		SchemaVersion *int   `json:"schema_version"`
		Generation    *int64 `json:"generation"`
	}{Manifest: &manifest}
	if err := decoder.Decode(&wire); err != nil {
		return Manifest{}, err
	}
	if wire.SchemaVersion == nil || wire.Generation == nil {
		return Manifest{}, fmt.Errorf("backup manifest is missing schema or generation")
	}
	manifest.SchemaVersion, manifest.Generation = *wire.SchemaVersion, *wire.Generation
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Manifest{}, fmt.Errorf("trailing data in backup manifest")
	}
	digest, err := hex.DecodeString(manifest.SHA256)
	if err != nil || len(digest) != sha256.Size || manifest.Size <= 0 || manifest.CreatedAt.IsZero() ||
		manifest.FormatVersion != backupFormat || manifest.Application != "routeforge" || manifest.Scope != "sqlite-state-only" ||
		!reflect.DeepEqual(manifest.Excluded, excludedResources) {
		return Manifest{}, fmt.Errorf("invalid or unsupported backup manifest")
	}
	if manifest.SchemaVersion < 0 || manifest.SchemaVersion > store.CurrentSchemaVersion {
		return Manifest{}, store.ErrUnsupportedSchema
	}
	return manifest, nil
}
