package dnsmasq

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"routeforge/internal/backend/command"
	"routeforge/internal/backend/filetxn"
)

const participantName = "dnsmasq"

type Participant struct {
	runner  command.Runner
	applier Applier
	config  string
	health  HealthConfig
}

type HealthConfig struct {
	DNSAddress string
	ProbeName  string
	Timeout    time.Duration
}

func NewParticipant(runner command.Runner, includePath, config string) *Participant {
	return NewParticipantWithHealth(runner, includePath, config, HealthConfig{})
}

func NewParticipantWithHealth(runner command.Runner, includePath, config string, health HealthConfig) *Participant {
	return &Participant{runner: runner, applier: NewApplier(runner, includePath), config: config, health: health}
}

func (p *Participant) Name() string { return participantName }

func (p *Participant) Snapshot(context.Context) (json.RawMessage, error) {
	snapshot, err := filetxn.Capture(p.applier.includePath)
	if err != nil {
		return nil, fmt.Errorf("snapshot dnsmasq include: %w", err)
	}
	if err := validateManagedConfig(snapshot); err != nil {
		return nil, fmt.Errorf("snapshot dnsmasq include: %w", err)
	}
	return json.Marshal(snapshot)
}

func (p *Participant) Apply(ctx context.Context) error {
	return p.applier.Apply(ctx, p.config)
}

func (p *Participant) Health(ctx context.Context) error {
	content, err := os.ReadFile(p.applier.includePath)
	if err != nil {
		return fmt.Errorf("read dnsmasq include: %w", err)
	}
	if !bytes.Equal(content, []byte(p.config)) {
		return fmt.Errorf("dnsmasq include does not match the applied configuration")
	}
	if _, err := p.runner.Run(ctx, "systemctl", "is-active", "--quiet", "dnsmasq"); err != nil {
		return fmt.Errorf("dnsmasq is not active: %w", err)
	}
	if p.health.DNSAddress != "" {
		name := p.health.ProbeName
		if name == "" {
			name = "localhost."
		}
		timeout := p.health.Timeout
		if timeout <= 0 {
			timeout = 2 * time.Second
		}
		if err := probeDNS(ctx, p.health.DNSAddress, name, timeout); err != nil {
			return fmt.Errorf("query dnsmasq at %s: %w", p.health.DNSAddress, err)
		}
	}
	return nil
}

func (p *Participant) Restore(ctx context.Context, raw json.RawMessage) error {
	var snapshot filetxn.Snapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return fmt.Errorf("decode dnsmasq snapshot: %w", err)
	}
	if err := validateManagedConfig(snapshot); err != nil {
		return fmt.Errorf("snapshot contains invalid dnsmasq include: %w", err)
	}
	if snapshot.Exists {
		if err := p.validate(ctx, snapshot.Content); err != nil {
			return fmt.Errorf("validate dnsmasq snapshot: %w", err)
		}
	}
	if err := filetxn.Restore(p.applier.includePath, snapshot); err != nil {
		return fmt.Errorf("restore dnsmasq include: %w", err)
	}
	if _, err := p.runner.Run(ctx, "systemctl", "restart", "dnsmasq"); err != nil {
		return fmt.Errorf("restart restored dnsmasq configuration: %w", err)
	}
	return nil
}

func validateManagedConfig(snapshot filetxn.Snapshot) error {
	if !snapshot.Exists {
		return nil
	}
	allowedExact := map[string]bool{
		"bind-dynamic":  true,
		"domain-needed": true,
		"bogus-priv":    true,
	}
	allowedPrefixes := []string{
		"interface=",
		"dhcp-range=",
		"dhcp-option=",
		"domain=",
		"local=/",
		"server=",
	}
	for lineNumber, rawLine := range strings.Split(string(snapshot.Content), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || allowedExact[line] {
			continue
		}
		allowed := false
		for _, prefix := range allowedPrefixes {
			if strings.HasPrefix(line, prefix) && len(line) > len(prefix) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("unexpected directive on line %d", lineNumber+1)
		}
	}
	return nil
}

func (p *Participant) validate(ctx context.Context, content []byte) error {
	directory := filepath.Dir(p.applier.includePath)
	staged, err := os.CreateTemp(directory, ".routeforge-dnsmasq-restore-*.conf")
	if err != nil {
		return err
	}
	path := staged.Name()
	defer os.Remove(path)
	if _, err := staged.Write(content); err != nil {
		_ = staged.Close()
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	_, err = p.runner.Run(ctx, "dnsmasq", "--test", "--conf-file="+path)
	return err
}
