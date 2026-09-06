export interface InterfaceSample {
  receiveBytesPerSecond: number
  transmitBytesPerSecond: number
  receiveDrops: number
  transmitDrops: number
}

export interface MetricSample {
  timestamp: string
  cpuPercent: number
  memoryUsedBytes: number
  memoryTotalBytes: number
  load1: number
  interfaces: Record<string, InterfaceSample>
  conntrackEntries: number
  nftPackets: number
  wireGuardHandshake: Record<string, number>
  cakeBacklogBytes: number
  cakeDrops: number
  wanLatencyMillis: Record<string, number>
  changeSetState?: string
}

export interface MetricHistory {
  resolution: 'raw' | 'minute'
  samples: MetricSample[]
}
