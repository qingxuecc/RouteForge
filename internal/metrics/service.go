package metrics

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

const rawLimit = 15 * 60 / 5
const minuteLimit = 24 * 60
const memoryLimit = 64 << 20

type Sampler interface {
	Sample(context.Context, time.Time) (Sample, error)
}

type Service struct {
	mu          sync.RWMutex
	sampler     Sampler
	raw         []Sample
	minute      []Sample
	minuteCount []int
	subscribers map[chan Sample]struct{}
	interval    time.Duration
}

func NewService(sampler Sampler) *Service {
	return &Service{sampler: sampler, interval: 5 * time.Second, subscribers: make(map[chan Sample]struct{})}
}

func (s *Service) Start(ctx context.Context) {
	go func() {
		s.collect(ctx)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				sampleContext, cancel := context.WithTimeout(ctx, 3*time.Second)
				s.collect(sampleContext, now)
				cancel()
			}
		}
	}()
}

func (s *Service) collect(ctx context.Context, times ...time.Time) {
	if s.sampler == nil {
		return
	}
	now := time.Now().UTC()
	if len(times) > 0 {
		now = times[0].UTC()
	}
	sample, err := s.sampler.Sample(ctx, now)
	if err != nil {
		return
	}
	if sample.Timestamp.IsZero() {
		sample.Timestamp = now
	}
	s.Add(sample)
}

func (s *Service) Add(sample Sample) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.raw = append(s.raw, cloneSample(sample))
	if len(s.raw) > rawLimit {
		s.raw = append([]Sample(nil), s.raw[len(s.raw)-rawLimit:]...)
	}
	s.updateMinute(sample)
	for channel := range s.subscribers {
		select {
		case channel <- cloneSample(sample):
		default:
		}
	}
	s.enforceMemoryLimit()
}

func (s *Service) History(resolution string, since time.Time) History {
	s.mu.RLock()
	defer s.mu.RUnlock()
	source := s.raw
	if resolution == "minute" {
		source = s.minute
	}
	result := make([]Sample, 0, len(source))
	for _, sample := range source {
		if since.IsZero() || !sample.Timestamp.Before(since) {
			result = append(result, cloneSample(sample))
		}
	}
	return History{Resolution: resolution, Samples: result}
}

func (s *Service) Latest() (Sample, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.raw) == 0 {
		return Sample{}, false
	}
	return cloneSample(s.raw[len(s.raw)-1]), true
}

func (s *Service) Subscribe() (<-chan Sample, func()) {
	channel := make(chan Sample, 1)
	s.mu.Lock()
	s.subscribers[channel] = struct{}{}
	s.mu.Unlock()
	return channel, func() {
		s.mu.Lock()
		if _, ok := s.subscribers[channel]; ok {
			delete(s.subscribers, channel)
			close(channel)
		}
		s.mu.Unlock()
	}
}

func (s *Service) updateMinute(sample Sample) {
	bucket := sample.Timestamp.UTC().Truncate(time.Minute)
	if len(s.minute) == 0 || !s.minute[len(s.minute)-1].Timestamp.Equal(bucket) {
		aggregated := cloneSample(sample)
		aggregated.Timestamp = bucket
		s.minute = append(s.minute, aggregated)
		s.minuteCount = append(s.minuteCount, 1)
		if len(s.minute) > minuteLimit {
			s.minute = append([]Sample(nil), s.minute[len(s.minute)-minuteLimit:]...)
			s.minuteCount = append([]int(nil), s.minuteCount[len(s.minuteCount)-minuteLimit:]...)
		}
		return
	}
	current := &s.minute[len(s.minute)-1]
	count := s.minuteCount[len(s.minuteCount)-1]
	current.CPUPercent = (current.CPUPercent*float64(count) + sample.CPUPercent) / float64(count+1)
	current.MemoryUsedBytes, current.MemoryTotalBytes = sample.MemoryUsedBytes, sample.MemoryTotalBytes
	current.Load1 = (current.Load1*float64(count) + sample.Load1) / float64(count+1)
	current.Interfaces, current.ConntrackEntries, current.NftPackets = cloneInterfaces(sample.Interfaces), sample.ConntrackEntries, sample.NftPackets
	current.WireGuardHandshake, current.CAKEBacklogBytes, current.CAKEDrops = cloneIntMap(sample.WireGuardHandshake), sample.CAKEBacklogBytes, sample.CAKEDrops
	current.WANLatencyMillis, current.ChangeSetState = cloneFloatMap(sample.WANLatencyMillis), sample.ChangeSetState
	s.minuteCount[len(s.minuteCount)-1]++
}

func (s *Service) enforceMemoryLimit() {
	for len(s.minute) > 1 || len(s.raw) > 1 {
		raw, _ := json.Marshal(struct{ Raw, Minute []Sample }{s.raw, s.minute})
		if len(raw) <= memoryLimit {
			return
		}
		if len(s.minute) > 1 {
			s.minute = s.minute[1:]
			s.minuteCount = s.minuteCount[1:]
		} else {
			s.raw = s.raw[1:]
		}
	}
}

func cloneSample(value Sample) Sample {
	value.Interfaces = cloneInterfaces(value.Interfaces)
	value.WireGuardHandshake = cloneIntMap(value.WireGuardHandshake)
	value.WANLatencyMillis = cloneFloatMap(value.WANLatencyMillis)
	return value
}
func cloneInterfaces(values map[string]InterfaceSample) map[string]InterfaceSample {
	result := make(map[string]InterfaceSample, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}
func cloneIntMap(values map[string]int64) map[string]int64 {
	result := make(map[string]int64, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}
func cloneFloatMap(values map[string]float64) map[string]float64 {
	result := make(map[string]float64, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}
