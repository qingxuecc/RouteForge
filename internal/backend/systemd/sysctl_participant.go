package systemd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"routeforge/internal/backend/command"
	"routeforge/internal/backend/filetxn"
)

const sysctlParticipantName = "sysctl"

type SysctlParticipant struct {
	runner  command.Runner
	applier SysctlApplier
	enabled bool
}

type sysctlSnapshot struct {
	File      filetxn.Snapshot `json:"file"`
	LiveValue string           `json:"liveValue"`
}

func NewSysctlParticipant(runner command.Runner, path string, enabled bool) *SysctlParticipant {
	return &SysctlParticipant{runner: runner, applier: NewSysctlApplier(runner, path), enabled: enabled}
}

func (p *SysctlParticipant) Name() string { return sysctlParticipantName }

func (p *SysctlParticipant) Snapshot(ctx context.Context) (json.RawMessage, error) {
	file, err := filetxn.Capture(p.applier.path)
	if err != nil {
		return nil, fmt.Errorf("snapshot sysctl drop-in: %w", err)
	}
	if err := validateSysctlFile(file); err != nil {
		return nil, fmt.Errorf("snapshot sysctl drop-in: %w", err)
	}
	output, err := p.runner.Run(ctx, "sysctl", "-n", "net.ipv4.ip_forward")
	if err != nil {
		return nil, err
	}
	live := strings.TrimSpace(string(output))
	if !validForwardingValue(live) {
		return nil, fmt.Errorf("unexpected net.ipv4.ip_forward value %q", live)
	}
	return json.Marshal(sysctlSnapshot{File: file, LiveValue: live})
}

func (p *SysctlParticipant) Apply(ctx context.Context) error {
	return p.applier.ApplyIPv4Forwarding(ctx, p.enabled)
}

func (p *SysctlParticipant) Health(ctx context.Context) error {
	output, err := p.runner.Run(ctx, "sysctl", "-n", "net.ipv4.ip_forward")
	if err != nil {
		return err
	}
	want := "0"
	if p.enabled {
		want = "1"
	}
	if got := strings.TrimSpace(string(output)); got != want {
		return fmt.Errorf("net.ipv4.ip_forward is %q, want %q", got, want)
	}
	return nil
}

func (p *SysctlParticipant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot sysctlSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode sysctl snapshot: %w", err)
	}
	if !validForwardingValue(snapshot.LiveValue) {
		return fmt.Errorf("snapshot contains invalid net.ipv4.ip_forward value %q", snapshot.LiveValue)
	}
	if err := validateSysctlFile(snapshot.File); err != nil {
		return fmt.Errorf("snapshot contains invalid sysctl drop-in: %w", err)
	}
	if err := filetxn.Restore(p.applier.path, snapshot.File); err != nil {
		return fmt.Errorf("restore sysctl drop-in: %w", err)
	}
	_, systemErr := p.runner.Run(ctx, "sysctl", "--system")
	_, liveErr := p.runner.Run(ctx, "sysctl", "-w", "net.ipv4.ip_forward="+snapshot.LiveValue)
	if systemErr != nil {
		systemErr = fmt.Errorf("reload restored sysctl configuration: %w", systemErr)
	}
	if liveErr != nil {
		liveErr = fmt.Errorf("restore live IPv4 forwarding value: %w", liveErr)
	}
	return errors.Join(systemErr, liveErr)
}

func validForwardingValue(value string) bool { return value == "0" || value == "1" }

func validateSysctlFile(file filetxn.Snapshot) error {
	if !file.Exists {
		return nil
	}
	found := false
	for lineNumber, rawLine := range strings.Split(string(file.Content), "\n") {
		line, _, _ := strings.Cut(rawLine, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "net.ipv4.ip_forward" || !validForwardingValue(strings.TrimSpace(value)) {
			return fmt.Errorf("unexpected directive on line %d", lineNumber+1)
		}
		if found {
			return fmt.Errorf("duplicate net.ipv4.ip_forward directive")
		}
		found = true
	}
	return nil
}
