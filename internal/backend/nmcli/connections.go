package nmcli

import (
	"context"
	"fmt"
	"strings"

	"routeforge/internal/backend/command"
)

// ConnectionFile is the persistent backing file reported by NetworkManager
// for one connection profile.
type ConnectionFile struct {
	ID   string
	Path string
}

// Connection is the stable, machine-readable metadata exposed by the
// NetworkManager connection list. Device is empty for inactive profiles.
type Connection struct {
	ID     string
	UUID   string
	Type   string
	Device string
	Path   string
}

// ListConnections returns connection metadata without parsing localized
// human-readable output. Callers use the device association to detect profiles
// which would conflict with a RouteForge-owned bridge or bridge port.
func ListConnections(ctx context.Context, runner command.Runner) ([]Connection, error) {
	output, err := runner.Run(ctx, "nmcli", "-t", "--escape", "yes", "-f", "NAME,UUID,TYPE,DEVICE,FILENAME", "connection", "show")
	if err != nil {
		return nil, fmt.Errorf("list NetworkManager connections: %w", err)
	}
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return nil, nil
	}
	lines := strings.Split(trimmed, "\n")
	connections := make([]Connection, 0, len(lines))
	for _, line := range lines {
		fields, err := splitTerseFields(strings.TrimSpace(line))
		if err != nil || len(fields) != 5 {
			return nil, fmt.Errorf("parse NetworkManager connection row %q", line)
		}
		device := fields[3]
		if device == "--" {
			device = ""
		}
		connections = append(connections, Connection{ID: fields[0], UUID: fields[1], Type: fields[2], Device: device, Path: fields[4]})
	}
	return connections, nil
}

// ListConnectionFiles uses the connection-list FILENAME metadata. FILENAME is
// not available as GENERAL.FILENAME in the detailed `connection show id`
// output on supported NetworkManager releases.
func ListConnectionFiles(ctx context.Context, runner command.Runner) ([]ConnectionFile, error) {
	output, err := runner.Run(ctx, "nmcli", "-t", "--escape", "yes", "-f", "NAME,FILENAME", "connection", "show")
	if err != nil {
		return nil, fmt.Errorf("list NetworkManager connection keyfiles: %w", err)
	}
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return nil, nil
	}
	lines := strings.Split(trimmed, "\n")
	connections := make([]ConnectionFile, 0, len(lines))
	for _, line := range lines {
		fields, err := splitTerseFields(strings.TrimSpace(line))
		if err != nil || len(fields) != 2 {
			return nil, fmt.Errorf("parse NetworkManager connection keyfile row %q", line)
		}
		connections = append(connections, ConnectionFile{ID: fields[0], Path: fields[1]})
	}
	return connections, nil
}

func splitTerseFields(line string) ([]string, error) {
	fields := make([]string, 0, 2)
	var field strings.Builder
	escaped := false
	for _, character := range line {
		if escaped {
			field.WriteRune(character)
			escaped = false
			continue
		}
		switch character {
		case '\\':
			escaped = true
		case ':':
			fields = append(fields, field.String())
			field.Reset()
		default:
			field.WriteRune(character)
		}
	}
	if escaped {
		return nil, fmt.Errorf("unterminated nmcli escape")
	}
	return append(fields, field.String()), nil
}
