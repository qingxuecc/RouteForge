package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"routeforge/internal/backend/command"
	"routeforge/internal/discovery"
	"routeforge/internal/domain"
)

type WANConfigReader interface {
	RuntimeConfiguration(context.Context) (domain.ConfigSnapshot, bool, error)
}
type WANHealthAudit interface {
	Record(context.Context, domain.AuditEvent)
}

type uplinkHealth struct {
	Healthy       bool
	Failures      int
	Successes     int
	LatencyMillis float64
}

type WANController struct {
	mu                 sync.RWMutex
	repository         WANConfigReader
	discoverer         discovery.Discoverer
	runner             command.Runner
	audit              WANHealthAudit
	logger             *slog.Logger
	temporaryDirectory string
	states             map[string]uplinkHealth
	interval           time.Duration
}

func NewWANController(repository WANConfigReader, discoverer discovery.Discoverer, runner command.Runner, audit WANHealthAudit, temporaryDirectory string, logger *slog.Logger) *WANController {
	return &WANController{repository: repository, discoverer: discoverer, runner: runner, audit: audit, temporaryDirectory: temporaryDirectory, logger: logger, states: make(map[string]uplinkHealth), interval: 5 * time.Second}
}

func (c *WANController) Start(ctx context.Context) error {
	if c.repository == nil || c.discoverer == nil || c.runner == nil {
		return fmt.Errorf("WAN controller dependencies are required")
	}
	go c.run(ctx)
	return nil
}

func (c *WANController) run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sampleContext, cancel := context.WithTimeout(ctx, 4*time.Second)
			if err := c.reconcile(sampleContext); err != nil && c.logger != nil {
				c.logger.Error("reconcile WAN health", "error", err)
			}
			cancel()
		}
	}
}

func (c *WANController) reconcile(ctx context.Context) error {
	config, enabled, err := c.repository.RuntimeConfiguration(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	if len(config.WANGroups) == 0 {
		return nil
	}
	observed, err := c.discoverer.Interfaces(ctx)
	if err != nil {
		return err
	}
	byMAC := map[string]string{}
	for _, item := range observed {
		if item.MAC != "" {
			byMAC[strings.ToLower(item.MAC)] = item.IfName
		}
	}
	managed := map[string]string{}
	for _, item := range config.Interfaces {
		managed[item.ID] = byMAC[strings.ToLower(item.PermanentMAC)]
	}
	changed := false
	for _, uplink := range config.Uplinks {
		if !uplink.Enabled {
			continue
		}
		ifname := domain.UplinkInterfaceName(uplink, managed[uplink.InterfaceID])
		healthy, latency := c.probe(ctx, ifname, uplink.HealthTarget)
		transition, state := c.updateState(uplink.ID, healthy, latency)
		if transition {
			changed = true
			c.recordTransition(ctx, uplink.ID, state)
		}
	}
	if changed {
		return c.updateGroupMaps(ctx, config)
	}
	return nil
}

func (c *WANController) probe(ctx context.Context, ifname, target string) (bool, float64) {
	if ifname == "" || target == "" {
		return false, 0
	}
	output, err := c.runner.Run(ctx, "ping", "-n", "-c", "1", "-W", "2", "-I", ifname, target)
	if err != nil {
		return false, 0
	}
	match := pingTime.FindStringSubmatch(string(output))
	if len(match) != 2 {
		return true, 0
	}
	value, _ := strconv.ParseFloat(match[1], 64)
	return true, value
}

var pingTime = regexp.MustCompile(`time[=<]([0-9.]+)\s*ms`)

func (c *WANController) updateState(id string, probeHealthy bool, latency float64) (bool, uplinkHealth) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, exists := c.states[id]
	if !exists {
		state.Healthy = true
	}
	previous := state.Healthy
	if probeHealthy {
		state.Failures = 0
		state.Successes++
		state.LatencyMillis = latency
		if !state.Healthy && state.Successes >= 2 {
			state.Healthy = true
		}
	} else {
		state.Successes = 0
		state.Failures++
		if state.Healthy && state.Failures >= 3 {
			state.Healthy = false
		}
	}
	c.states[id] = state
	return previous != state.Healthy, state
}

func (c *WANController) updateGroupMaps(ctx context.Context, config domain.ConfigSnapshot) error {
	marks := map[string]int{}
	active := map[string]bool{}
	c.mu.RLock()
	for _, uplink := range config.Uplinks {
		if uplink.Enabled {
			marks[uplink.ID] = 0x10000 + domain.UplinkRoutingSlot(uplink.ID)
			state, exists := c.states[uplink.ID]
			active[uplink.ID] = !exists || state.Healthy
		}
	}
	c.mu.RUnlock()
	groups := append([]domain.WANGroup(nil), config.WANGroups...)
	sort.Slice(groups, func(i, j int) bool { return groups[i].ID < groups[j].ID })
	for _, group := range groups {
		if _, err := c.runner.Run(ctx, "nft", "list", "map", "inet", "routeforge_policy", domain.WANGroupMapName(group.ID)); err != nil {
			return fmt.Errorf("managed WAN map %s is unavailable: %w", group.ID, err)
		}
	}
	var script strings.Builder
	for _, group := range groups {
		name := domain.WANGroupMapName(group.ID)
		script.WriteString("flush map inet routeforge_policy " + name + "\n")
		buckets := domain.WANGroupBuckets(group, active)
		elements := make([]string, 0, len(buckets))
		for _, bucket := range buckets {
			if mark := marks[bucket.UplinkID]; mark != 0 {
				elements = append(elements, fmt.Sprintf("%d-%d : 0x%x", bucket.Start, bucket.End, mark))
			}
		}
		if len(elements) > 0 {
			script.WriteString("add element inet routeforge_policy " + name + " { " + strings.Join(elements, ", ") + " }\n")
		}
	}
	file, err := os.CreateTemp(c.temporaryDirectory, ".routeforge-wan-health-*.nft")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.WriteString(script.String()); err != nil {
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

func (c *WANController) recordTransition(ctx context.Context, id string, state uplinkHealth) {
	if c.audit == nil {
		return
	}
	details, _ := json.Marshal(map[string]any{"healthy": state.Healthy, "failures": state.Failures, "successes": state.Successes, "latencyMillis": state.LatencyMillis})
	c.audit.Record(ctx, domain.AuditEvent{Actor: "system", Source: "wan-health-controller", Action: "wan.health_transition", ObjectType: "uplink", ObjectID: id, Result: "success", Details: details})
}

func (c *WANController) WANLatencies() map[string]float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := make(map[string]float64, len(c.states))
	for id, state := range c.states {
		result[id] = state.LatencyMillis
	}
	return result
}
