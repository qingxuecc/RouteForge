export type UplinkType = 'ethernet' | 'pppoe'

export interface Uplink {
  id: string
  name: string
  type: UplinkType
  interfaceId: string
  vlanId?: number
  username?: string
  passwordConfigured: boolean
  serviceName?: string
  usePeerDns: boolean
  dns?: string[]
  mtu: number
  mru: number
  enabled: boolean
  healthTarget: string
}

export interface UplinkRequest extends Omit<Uplink, 'passwordConfigured'> { password?: string }
export interface WANGroupMember { uplinkId: string; priority: number; weight: number }
export interface WANGroup { id: string; name: string; mode: 'failover' | 'weighted'; members: WANGroupMember[] }
export interface PortRange { start: number; end: number }
export interface RoutingPolicy {
  id: string
  name: string
  priority: number
  sourceCidr?: string
  destinationCidr?: string
  protocol: 'any' | 'tcp' | 'udp' | 'icmp'
  sourcePort?: PortRange
  destinationPort?: PortRange
  uplinkId?: string
  wanGroupId?: string
  enabled: boolean
}

export interface QoSClass { id: string; name: string; dscp?: string; segmentId?: string; hostCidr?: string }
export interface QoSPolicy {
  id: string
  name: string
  uplinkId: string
  uploadKbit: number
  downloadKbit: number
  diffserv: 'besteffort' | 'diffserv3' | 'diffserv4' | 'diffserv8'
  rttMillis: number
  linkOverhead: number
  nat: boolean
  ackFilter: boolean
  classification: QoSClass[]
  enabled: boolean
}
