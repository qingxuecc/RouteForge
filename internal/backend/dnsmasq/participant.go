package dnsmasq

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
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
	if _, err := p.runner.Run(ctx, "systemctl", "reload", "dnsmasq"); err != nil {
		return fmt.Errorf("reload restored dnsmasq configuration: %w", err)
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

func probeDNS(ctx context.Context, address, name string, timeout time.Duration) error {
	return probeDNSWithDialer(ctx, &net.Dialer{}, address, name, timeout)
}

type dnsDialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

func probeDNSWithDialer(ctx context.Context, dialer dnsDialer, address, name string, timeout time.Duration) error {
	query, id, err := dnsQuery(name)
	if err != nil {
		return err
	}
	connection, err := dialer.DialContext(ctx, "udp4", address)
	if err != nil {
		return err
	}
	defer connection.Close()
	deadline := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return err
	}
	if _, err := connection.Write(query); err != nil {
		return err
	}
	response := make([]byte, 4096)
	length, err := connection.Read(response)
	if err != nil {
		return err
	}
	if length < 12 || binary.BigEndian.Uint16(response[:2]) != id {
		return fmt.Errorf("invalid DNS response")
	}
	flags := binary.BigEndian.Uint16(response[2:4])
	if flags&0x8000 == 0 {
		return fmt.Errorf("packet is not a DNS response")
	}
	if code := flags & 0x000f; code != 0 && code != 3 {
		return fmt.Errorf("DNS response code %d", code)
	}
	return nil
}

func dnsQuery(name string) ([]byte, uint16, error) {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".")
	if name == "" {
		return nil, 0, fmt.Errorf("DNS probe name is empty")
	}
	var random [2]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, 0, err
	}
	id := binary.BigEndian.Uint16(random[:])
	message := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(message[0:2], id)
	binary.BigEndian.PutUint16(message[2:4], 0x0100)
	binary.BigEndian.PutUint16(message[4:6], 1)
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 {
			return nil, 0, fmt.Errorf("invalid DNS probe name %q", name)
		}
		message = append(message, byte(len(label)))
		message = append(message, label...)
	}
	message = append(message, 0, 0, 1, 0, 1)
	return message, id, nil
}
