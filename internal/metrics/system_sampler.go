package metrics

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"routeforge/internal/backend/command"
	"routeforge/internal/domain"
)

type ChangeSetReader interface {
	LatestActiveChangeSet(context.Context) (*domain.ChangeSet, error)
}

type WANLatencyProvider interface{ WANLatencies() map[string]float64 }

type interfaceCounters struct {
	receiveBytes  uint64
	transmitBytes uint64
	receiveDrops  uint64
	transmitDrops uint64
}

type SystemSampler struct {
	mu            sync.Mutex
	runner        command.Runner
	changesets    ChangeSetReader
	previousCPU   uint64
	previousIdle  uint64
	previousNet   map[string]interfaceCounters
	previousNetAt time.Time
	wanLatency    WANLatencyProvider
}

func NewSystemSampler(runner command.Runner, changesets ChangeSetReader, providers ...WANLatencyProvider) *SystemSampler {
	sampler := &SystemSampler{runner: runner, changesets: changesets, previousNet: make(map[string]interfaceCounters)}
	if len(providers) > 0 {
		sampler.wanLatency = providers[0]
	}
	return sampler
}

func (s *SystemSampler) Sample(ctx context.Context, now time.Time) (Sample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total, idle, err := readCPU()
	if err != nil {
		return Sample{}, err
	}
	memoryUsed, memoryTotal, err := readMemory()
	if err != nil {
		return Sample{}, err
	}
	load, err := readLoad()
	if err != nil {
		return Sample{}, err
	}
	network, err := readNetwork()
	if err != nil {
		return Sample{}, err
	}
	result := Sample{
		Timestamp: now.UTC(), CPUPercent: cpuPercent(total, idle, s.previousCPU, s.previousIdle),
		MemoryUsedBytes: memoryUsed, MemoryTotalBytes: memoryTotal, Load1: load,
		Interfaces:         rates(network, s.previousNet, now.Sub(s.previousNetAt)),
		WireGuardHandshake: map[string]int64{}, WANLatencyMillis: map[string]float64{},
	}
	s.previousCPU, s.previousIdle, s.previousNet, s.previousNetAt = total, idle, network, now
	result.ConntrackEntries = readUintFile("/proc/sys/net/netfilter/nf_conntrack_count")
	s.collectCommandMetrics(ctx, &result)
	if s.wanLatency != nil {
		result.WANLatencyMillis = s.wanLatency.WANLatencies()
	}
	if s.changesets != nil {
		if active, stateErr := s.changesets.LatestActiveChangeSet(ctx); stateErr == nil && active != nil {
			result.ChangeSetState = string(active.State)
		}
	}
	return result, nil
}

func readCPU() (uint64, uint64, error) {
	file, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return 0, 0, fmt.Errorf("/proc/stat has no CPU line")
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, fmt.Errorf("invalid /proc/stat CPU line")
	}
	var total uint64
	for _, field := range fields[1:] {
		value, parseErr := strconv.ParseUint(field, 10, 64)
		if parseErr != nil {
			return 0, 0, parseErr
		}
		total += value
	}
	idle, _ := strconv.ParseUint(fields[4], 10, 64)
	if len(fields) > 5 {
		wait, _ := strconv.ParseUint(fields[5], 10, 64)
		idle += wait
	}
	return total, idle, nil
}

func readMemory() (uint64, uint64, error) {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	var total, available uint64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		value, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = value * 1024
		case "MemAvailable:":
			available = value * 1024
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, err
	}
	if total == 0 || available > total {
		return 0, 0, fmt.Errorf("invalid /proc/meminfo")
	}
	return total - available, total, nil
}

func readLoad() (float64, error) {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0, fmt.Errorf("invalid /proc/loadavg")
	}
	return strconv.ParseFloat(fields[0], 64)
}

func readNetwork() (map[string]interfaceCounters, error) {
	file, err := os.Open("/proc/net/dev")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result := map[string]interfaceCounters{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		separator := strings.IndexByte(line, ':')
		if separator < 0 {
			continue
		}
		name, fields := strings.TrimSpace(line[:separator]), strings.Fields(line[separator+1:])
		if len(fields) < 12 {
			continue
		}
		value := func(index int) uint64 { parsed, _ := strconv.ParseUint(fields[index], 10, 64); return parsed }
		result[name] = interfaceCounters{receiveBytes: value(0), receiveDrops: value(3), transmitBytes: value(8), transmitDrops: value(11)}
	}
	return result, scanner.Err()
}

func rates(current, previous map[string]interfaceCounters, elapsed time.Duration) map[string]InterfaceSample {
	result := make(map[string]InterfaceSample, len(current))
	seconds := elapsed.Seconds()
	for name, counters := range current {
		sample := InterfaceSample{ReceiveDrops: counters.receiveDrops, TransmitDrops: counters.transmitDrops}
		if before, exists := previous[name]; exists && seconds > 0 {
			if counters.receiveBytes >= before.receiveBytes {
				sample.ReceiveBytesPerSecond = float64(counters.receiveBytes-before.receiveBytes) / seconds
			}
			if counters.transmitBytes >= before.transmitBytes {
				sample.TransmitBytesPerSecond = float64(counters.transmitBytes-before.transmitBytes) / seconds
			}
		}
		result[name] = sample
	}
	return result
}

func cpuPercent(total, idle, previousTotal, previousIdle uint64) float64 {
	if previousTotal == 0 || total <= previousTotal {
		return 0
	}
	delta, idleDelta := total-previousTotal, idle-previousIdle
	if idleDelta > delta {
		return 0
	}
	return float64(delta-idleDelta) * 100 / float64(delta)
}
func readUintFile(path string) uint64 {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	value, _ := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	return value
}

func (s *SystemSampler) collectCommandMetrics(ctx context.Context, sample *Sample) {
	if s.runner == nil {
		return
	}
	if raw, err := s.runner.Run(ctx, "nft", "-j", "list", "table", "inet", "routeforge_filter"); err == nil {
		sample.NftPackets = sumJSONNumber(raw, "packets")
	}
	if raw, err := s.runner.Run(ctx, "wg", "show", "all", "latest-handshakes"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 3 {
				value, _ := strconv.ParseInt(fields[2], 10, 64)
				if value > sample.WireGuardHandshake[fields[0]] {
					sample.WireGuardHandshake[fields[0]] = value
				}
			}
		}
	}
	if raw, err := s.runner.Run(ctx, "tc", "-s", "-j", "qdisc", "show"); err == nil {
		sample.CAKEDrops = sumJSONNumber(raw, "drops")
		sample.CAKEBacklogBytes = sumJSONNumber(raw, "backlog")
	}
}

func sumJSONNumber(raw []byte, key string) uint64 {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return 0
	}
	return walkJSON(value, key)
}
func walkJSON(value any, key string) uint64 {
	var result uint64
	switch typed := value.(type) {
	case map[string]any:
		for name, child := range typed {
			if name == key {
				switch number := child.(type) {
				case float64:
					if number > 0 {
						result += uint64(number)
					}
				case string:
					parsed, _ := strconv.ParseUint(strings.TrimSuffix(number, "b"), 10, 64)
					result += parsed
				}
			}
			result += walkJSON(child, key)
		}
	case []any:
		for _, child := range typed {
			result += walkJSON(child, key)
		}
	}
	return result
}
