package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func (s *Service) PrometheusHandler() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		sample, ok := s.Latest()
		if !ok {
			writer.WriteHeader(http.StatusServiceUnavailable)
			_, _ = writer.Write([]byte("# RouteForge has not collected a sample yet\n"))
			return
		}
		writeMetric(writer, "routeforge_cpu_usage_percent", sample.CPUPercent)
		writeMetric(writer, "routeforge_memory_used_bytes", float64(sample.MemoryUsedBytes))
		writeMetric(writer, "routeforge_memory_total_bytes", float64(sample.MemoryTotalBytes))
		writeMetric(writer, "routeforge_load1", sample.Load1)
		writeMetric(writer, "routeforge_conntrack_entries", float64(sample.ConntrackEntries))
		writeMetric(writer, "routeforge_nft_packets_total", float64(sample.NftPackets))
		writeMetric(writer, "routeforge_cake_backlog_bytes", float64(sample.CAKEBacklogBytes))
		writeMetric(writer, "routeforge_cake_drops_total", float64(sample.CAKEDrops))
		names := make([]string, 0, len(sample.Interfaces))
		for name := range sample.Interfaces {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			item := sample.Interfaces[name]
			label := `{interface="` + escapeLabel(name) + `"}`
			writeLabeledMetric(writer, "routeforge_interface_receive_bytes_per_second", label, item.ReceiveBytesPerSecond)
			writeLabeledMetric(writer, "routeforge_interface_transmit_bytes_per_second", label, item.TransmitBytesPerSecond)
			writeLabeledMetric(writer, "routeforge_interface_receive_drops_total", label, float64(item.ReceiveDrops))
			writeLabeledMetric(writer, "routeforge_interface_transmit_drops_total", label, float64(item.TransmitDrops))
		}
	})
}

func writeMetric(writer http.ResponseWriter, name string, value float64) {
	writeLabeledMetric(writer, name, "", value)
}
func writeLabeledMetric(writer http.ResponseWriter, name, labels string, value float64) {
	_, _ = fmt.Fprintf(writer, "%s%s %s\n", name, labels, strconv.FormatFloat(value, 'f', -1, 64))
}
func escapeLabel(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return strings.ReplaceAll(value, "\n", `\n`)
}
