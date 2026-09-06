package daemon

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"routeforge/internal/backend/command"
	"routeforge/internal/discovery"
	"routeforge/internal/domain"
)

const dynamicAddressProtocol = "186"

type IPv6Controller struct {
	mu                 sync.Mutex
	repository         WANConfigReader
	discoverer         discovery.Discoverer
	runner             command.Runner
	audit              WANHealthAudit
	temporaryDirectory string
	logger             *slog.Logger
	interval           time.Duration
	lastPrefix         string
	initialized        bool
}

type ipv6RouteDocument struct {
	Destination string `json:"dst"`
}

type ipv6AddressDocument struct {
	AddressInfo []struct {
		Local     string `json:"local"`
		PrefixLen int    `json:"prefixlen"`
		Protocol  any    `json:"protocol"`
	} `json:"addr_info"`
}

func NewIPv6Controller(repository WANConfigReader, discoverer discovery.Discoverer, runner command.Runner, audit WANHealthAudit, temporaryDirectory string, logger *slog.Logger) *IPv6Controller {
	return &IPv6Controller{repository: repository, discoverer: discoverer, runner: runner, audit: audit, temporaryDirectory: temporaryDirectory, logger: logger, interval: 5 * time.Second}
}

func (c *IPv6Controller) Start(ctx context.Context) error {
	if c.repository == nil || c.discoverer == nil || c.runner == nil {
		return fmt.Errorf("IPv6 controller dependencies are required")
	}
	go c.run(ctx)
	return nil
}

func (c *IPv6Controller) run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			reconcileContext, cancel := context.WithTimeout(ctx, 4*time.Second)
			if err := c.reconcile(reconcileContext); err != nil && c.logger != nil {
				c.logger.Error("reconcile delegated IPv6 prefix", "error", err)
			}
			cancel()
		}
	}
}

func (c *IPv6Controller) reconcile(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	config, enabled, err := c.repository.RuntimeConfiguration(ctx)
	if err != nil || !enabled {
		return err
	}
	observed, err := c.discoverer.Interfaces(ctx)
	if err != nil {
		return err
	}
	interfaceNames := observedNames(config.Interfaces, observed)
	wanName := delegatedWANName(config, interfaceNames)
	var delegated netip.Prefix
	if config.IPv6.WAN.Mode == domain.IPv6WANDHCPv6PD && wanName != "" {
		delegated, err = c.delegatedPrefix(ctx, wanName)
		if err != nil {
			return err
		}
	}
	desired, err := desiredSegmentPrefixes(config, delegated)
	if err != nil {
		return err
	}
	prefixes := make([]string, 0, len(desired))
	for _, address := range desired {
		prefix, parseErr := netip.ParsePrefix(address)
		if parseErr == nil {
			prefixes = append(prefixes, prefix.Masked().String())
		}
	}
	sort.Strings(prefixes)
	prefixText := strings.Join(prefixes, ",")
	managePrefixSet := config.IPv6.WAN.Mode == domain.IPv6WANDHCPv6PD || c.initialized
	prefixChanged := managePrefixSet && (!c.initialized || prefixText != c.lastPrefix)
	if prefixChanged {
		if err := c.replacePrefixSet(ctx, prefixes); err != nil {
			return err
		}
	}
	changed := false
	for _, segment := range config.Segments {
		current, readErr := c.managedAddresses(ctx, segment.BridgeName)
		if readErr != nil {
			return readErr
		}
		want := desired[segment.ID]
		if want != "" && !containsString(current, want) {
			if _, err := c.runner.Run(ctx, "ip", "-6", "address", "replace", want, "dev", segment.BridgeName, "proto", dynamicAddressProtocol); err != nil {
				return err
			}
			changed = true
		}
		for _, address := range current {
			if address == want {
				continue
			}
			if _, err := c.runner.Run(ctx, "ip", "-6", "address", "del", address, "dev", segment.BridgeName); err != nil && !missingCommandObject(err) {
				return err
			}
			changed = true
		}
	}
	if changed || prefixChanged {
		if _, err := c.runner.Run(ctx, "systemctl", "reload", "dnsmasq.service"); err != nil {
			return fmt.Errorf("reload dnsmasq after delegated prefix change: %w", err)
		}
	}
	if prefixChanged {
		c.recordPrefixChange(ctx, c.lastPrefix, prefixText)
		c.lastPrefix = prefixText
		c.initialized = true
	}
	return nil
}

func (c *IPv6Controller) delegatedPrefix(ctx context.Context, wanName string) (netip.Prefix, error) {
	raw, err := c.runner.Run(ctx, "ip", "-j", "-6", "route", "show", "dev", wanName, "protocol", "dhcp")
	if err != nil {
		return netip.Prefix{}, err
	}
	var routes []ipv6RouteDocument
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &routes); err != nil {
			return netip.Prefix{}, fmt.Errorf("decode delegated IPv6 routes: %w", err)
		}
	}
	candidates := make([]netip.Prefix, 0, len(routes))
	for _, route := range routes {
		prefix, parseErr := netip.ParsePrefix(route.Destination)
		if parseErr == nil && prefix.Addr().Is6() && prefix.Addr().IsGlobalUnicast() && prefix.Bits() <= 64 {
			candidates = append(candidates, prefix.Masked())
		}
	}
	if len(candidates) == 0 {
		return netip.Prefix{}, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Bits() == candidates[j].Bits() {
			return candidates[i].Addr().Less(candidates[j].Addr())
		}
		return candidates[i].Bits() < candidates[j].Bits()
	})
	return candidates[0], nil
}

func desiredSegmentPrefixes(config domain.ConfigSnapshot, delegated netip.Prefix) (map[string]string, error) {
	result := make(map[string]string)
	if !delegated.IsValid() {
		return result, nil
	}
	for _, segment := range config.IPv6.Segments {
		if segment.Mode != domain.IPv6SegmentDelegated {
			continue
		}
		prefix, err := delegated64(delegated, segment.SubnetID)
		if err != nil {
			return nil, fmt.Errorf("segment %s: %w", segment.SegmentID, err)
		}
		bytes := prefix.Addr().As16()
		binary.BigEndian.PutUint64(bytes[8:], 1)
		result[segment.SegmentID] = netip.PrefixFrom(netip.AddrFrom16(bytes), 64).String()
	}
	return result, nil
}

func delegated64(prefix netip.Prefix, subnetID uint16) (netip.Prefix, error) {
	if !prefix.IsValid() || !prefix.Addr().Is6() || prefix.Bits() > 64 {
		return netip.Prefix{}, fmt.Errorf("delegated prefix must be IPv6 /64 or shorter")
	}
	available := 64 - prefix.Bits()
	if available < 16 && uint32(subnetID) >= uint32(1)<<available {
		return netip.Prefix{}, fmt.Errorf("subnet ID %d does not fit delegated /%d", subnetID, prefix.Bits())
	}
	bytes := prefix.Masked().Addr().As16()
	hi := binary.BigEndian.Uint64(bytes[:8]) | uint64(subnetID)
	binary.BigEndian.PutUint64(bytes[:8], hi)
	for index := 8; index < len(bytes); index++ {
		bytes[index] = 0
	}
	return netip.PrefixFrom(netip.AddrFrom16(bytes), 64), nil
}

func (c *IPv6Controller) managedAddresses(ctx context.Context, bridge string) ([]string, error) {
	raw, err := c.runner.Run(ctx, "ip", "-j", "-6", "address", "show", "dev", bridge)
	if err != nil {
		if missingCommandObject(err) {
			return nil, nil
		}
		return nil, err
	}
	var documents []ipv6AddressDocument
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &documents); err != nil {
			return nil, err
		}
	}
	var result []string
	for _, document := range documents {
		for _, address := range document.AddressInfo {
			if fmt.Sprint(address.Protocol) == dynamicAddressProtocol {
				result = append(result, fmt.Sprintf("%s/%d", address.Local, address.PrefixLen))
			}
		}
	}
	return result, nil
}

func (c *IPv6Controller) replacePrefixSet(ctx context.Context, prefixes []string) error {
	var content strings.Builder
	content.WriteString("flush set inet routeforge_policy delegated_prefixes\n")
	if len(prefixes) > 0 {
		content.WriteString("add element inet routeforge_policy delegated_prefixes { " + strings.Join(prefixes, ", ") + " }\n")
	}
	directory := c.temporaryDirectory
	if directory == "" {
		directory = os.TempDir()
	}
	file, err := os.CreateTemp(directory, "routeforge-ipv6-*.nft")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.WriteString(content.String()); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := c.runner.Run(ctx, "nft", "-c", "-f", filepath.Clean(path)); err != nil {
		return err
	}
	_, err = c.runner.Run(ctx, "nft", "-f", filepath.Clean(path))
	return err
}

func (c *IPv6Controller) recordPrefixChange(ctx context.Context, before, after string) {
	if c.audit == nil {
		return
	}
	details, _ := json.Marshal(map[string]string{"before": before, "after": after})
	c.audit.Record(ctx, domain.AuditEvent{Actor: "system", Source: "ipv6_pd_controller", Action: "ipv6.prefix.change", ObjectType: "ipv6_prefix", ObjectID: "delegated", Result: "success", Details: details})
}

func observedNames(managed []domain.ManagedInterface, observed []domain.ObservedInterface) map[string]string {
	byMAC := make(map[string]string, len(observed))
	for _, item := range observed {
		byMAC[strings.ToLower(item.MAC)] = item.IfName
	}
	result := make(map[string]string, len(managed))
	for _, item := range managed {
		result[item.ID] = byMAC[strings.ToLower(item.PermanentMAC)]
	}
	return result
}

func delegatedWANName(config domain.ConfigSnapshot, names map[string]string) string {
	uplinks := append([]domain.Uplink(nil), config.Uplinks...)
	sort.Slice(uplinks, func(i, j int) bool { return uplinks[i].ID < uplinks[j].ID })
	for _, uplink := range uplinks {
		if uplink.Enabled {
			if name := domain.UplinkInterfaceName(uplink, names[uplink.InterfaceID]); name != "" {
				return name
			}
		}
	}
	ids := make([]string, 0)
	for _, item := range config.Interfaces {
		if item.Purpose == domain.PurposeWAN && names[item.ID] != "" {
			ids = append(ids, item.ID)
		}
	}
	sort.Strings(ids)
	if len(ids) > 0 {
		return names[ids[0]]
	}
	return ""
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func missingCommandObject(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return errors.Is(err, os.ErrNotExist) || strings.Contains(text, "not found") || strings.Contains(text, "does not exist") || strings.Contains(text, "cannot find")
}
