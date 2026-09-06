package metrics

import "time"

type InterfaceSample struct {
	ReceiveBytesPerSecond  float64 `json:"receiveBytesPerSecond"`
	TransmitBytesPerSecond float64 `json:"transmitBytesPerSecond"`
	ReceiveDrops           uint64  `json:"receiveDrops"`
	TransmitDrops          uint64  `json:"transmitDrops"`
}

type Sample struct {
	Timestamp          time.Time                  `json:"timestamp"`
	CPUPercent         float64                    `json:"cpuPercent"`
	MemoryUsedBytes    uint64                     `json:"memoryUsedBytes"`
	MemoryTotalBytes   uint64                     `json:"memoryTotalBytes"`
	Load1              float64                    `json:"load1"`
	Interfaces         map[string]InterfaceSample `json:"interfaces"`
	ConntrackEntries   uint64                     `json:"conntrackEntries"`
	NftPackets         uint64                     `json:"nftPackets"`
	WireGuardHandshake map[string]int64           `json:"wireGuardHandshake"`
	CAKEBacklogBytes   uint64                     `json:"cakeBacklogBytes"`
	CAKEDrops          uint64                     `json:"cakeDrops"`
	WANLatencyMillis   map[string]float64         `json:"wanLatencyMillis"`
	ChangeSetState     string                     `json:"changeSetState,omitempty"`
}

type History struct {
	Resolution string   `json:"resolution"`
	Samples    []Sample `json:"samples"`
}
