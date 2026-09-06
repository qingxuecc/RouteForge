package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServiceBoundsRawHistoryAndAggregatesMinutes(t *testing.T) {
	service := NewService(nil)
	start := time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC)
	for index := 0; index < rawLimit+1; index++ {
		service.Add(Sample{Timestamp: start.Add(time.Duration(index) * 5 * time.Second), CPUPercent: float64(index), Interfaces: map[string]InterfaceSample{"eth0": {ReceiveBytesPerSecond: float64(index)}}})
	}
	raw := service.History("raw", time.Time{})
	if len(raw.Samples) != rawLimit || !raw.Samples[0].Timestamp.Equal(start.Add(5*time.Second)) {
		t.Fatalf("raw history len=%d first=%s", len(raw.Samples), raw.Samples[0].Timestamp)
	}
	minute := service.History("minute", time.Time{})
	if len(minute.Samples) < 2 || minute.Resolution != "minute" {
		t.Fatalf("minute history=%#v", minute)
	}
}

func TestPrometheusHandlerExportsLatestSample(t *testing.T) {
	service := NewService(nil)
	service.Add(Sample{Timestamp: time.Now(), CPUPercent: 12.5, Interfaces: map[string]InterfaceSample{"wan0": {ReceiveBytesPerSecond: 42}}})
	request := httptest.NewRequest("GET", "/metrics", nil)
	response := httptest.NewRecorder()
	service.PrometheusHandler().ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "routeforge_cpu_usage_percent 12.5") || !strings.Contains(response.Body.String(), `interface="wan0"`) {
		t.Fatalf("response=%d %s", response.Code, response.Body.String())
	}
}
