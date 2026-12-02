export type InterfacePurpose = 'unassigned' | 'wan' | 'lan_bridge_port' | 'segment_port'
export type IPv4Method = 'dhcp' | 'static' | 'none'

export interface IPv4Config {
  method: IPv4Method
  cidr?: string
  gateway?: string
  dns?: string[]
}

export interface ManagedInterface {
  id: string
  displayName: string
  permanentMac: string
  purpose: InterfacePurpose
  ipv4: IPv4Config
  defaultRoute: boolean
  mtu: number
}

export interface InterfaceView {
  observedId: string
  ifname: string
  mac: string
  mtu: number
  flags: string[]
  addresses: string[]
  isLoopback: boolean
  bindingState: 'unmanaged' | 'managed' | 'missing' | 'identity_mismatch'
  allowedActions: string[]
  managed?: ManagedInterface
}

export interface InterfacesResponse {
  generation: number
  items: InterfaceView[]
}

export interface StatusResponse {
  status: 'healthy' | 'degraded' | 'failed' | 'unknown'
  generation: number
  interfaces: number
  missingBindings: number
  activeChangeSet?: ChangeSet | null
}

export interface SessionResponse {
  actor: string
  csrfToken?: string
  expiresAt: string
}

export interface SetupStatusResponse {
  initialized: boolean
  setupAllowed: boolean
}

export interface AdminAccountResponse {
  username: string
  createdAt?: string
  updatedAt?: string
}

export interface DockerInventory {
  available: boolean
  diagnostic?: string
  observedAt: string
  engine: { version: string; apiVersion: string; os: string; arch: string }
  networks: DockerNetwork[]
  containers: DockerContainer[]
  publishedPorts: DockerPublishedPort[]
}

export interface DockerNetwork {
  id: string
  name: string
  driver: string
  interfaceName?: string
  scope: string
  internal: boolean
  attachable: boolean
  ipv4Subnets: string[]
  ipv4Gateways: string[]
}

export type ZoneID = 'lan' | 'guest' | 'docker' | 'wan' | 'vpn'
export type ZoneAction = 'accept' | 'drop'

export interface ZoneOverview {
  generation: number
  dockerAvailable: boolean
  dockerDiagnostic?: string
  zones: {
    id: ZoneID
    name: string
    inputPolicy: 'accept' | 'restricted' | 'host_default' | 'drop'
    members: { kind: 'interface' | 'docker_network'; resourceId: string; name: string; interfaceName?: string; cidrs: string[] }[]
  }[]
  forwardPolicies: { source: ZoneID; destination: ZoneID; action: ZoneAction; reason: string }[]
  ownership: { ownedTables: string[]; dockerMode: string; prohibitedOperations: string[] }
}

export interface DockerContainer {
  id: string
  names: string[]
  image: string
  state: string
  status: string
  networks: { networkId: string; name: string; ipv4Address?: string; ipv6Address?: string }[]
}

export interface DockerPublishedPort {
  containerId: string
  containerName: string
  hostIp: string
  hostPort: number
  containerPort: number
  protocol: string
  exposure: 'all_interfaces' | 'loopback' | 'specific_address'
}

export type TransportProtocol = 'tcp' | 'udp'

export interface PortForwardRequest {
  name: string
  wanInterfaceId: string
  protocol: TransportProtocol
  externalPort: number
  targetZone: 'lan' | 'docker'
  targetIp: string
  targetPort: number
}

export interface PortForward extends PortForwardRequest {
  id: string
  createdAt: string
  updatedAt: string
}

export interface PortForwardsResponse {
  generation: number
  items: PortForward[]
}

export type TrafficRuleFamily = 'any' | 'ipv4' | 'ipv6'
export type TrafficRuleProtocol = 'any' | 'tcp' | 'udp' | 'icmp'
export type TrafficRuleAction = 'accept' | 'drop' | 'reject'

export interface TrafficRuleRequest {
  name: string
  enabled: boolean
  priority: number
  family: TrafficRuleFamily
  protocol: TrafficRuleProtocol
  sourceZone: ZoneID
  sourceCidr: string
  sourcePort: number
  destinationZone: ZoneID | 'device'
  destinationCidr: string
  destinationPort: number
  action: TrafficRuleAction
}

export interface TrafficRule extends TrafficRuleRequest {
  id: string
  createdAt: string
  updatedAt: string
}

export interface TrafficRulesResponse {
  generation: number
  items: TrafficRule[]
}

export interface ManageRequest {
  displayName: string
  purpose: InterfacePurpose
  ipv4: IPv4Config
  defaultRoute: boolean
  mtu: number
}

export interface LANConfig {
  bridgeName: string
  cidr: string
  portInterfaceIds: string[]
}

export interface DHCPConfig {
  enabled: boolean
  rangeStart: string
  rangeEnd: string
  lease: string
  domain: string
  upstreamDns: string[]
}

export interface NetworkSettings {
  lan: LANConfig
  dhcp: DHCPConfig
  forwarding: { enabled: boolean }
}

export interface NetworkSettingsResponse extends NetworkSettings {
  generation: number
}

export type SegmentKind = 'lan' | 'guest'
export type AttachmentMode = 'access' | 'tagged'

export interface SegmentAttachment {
  interfaceId: string
  mode: AttachmentMode
  vlanId?: number
}

export interface NetworkSegment {
  id: string
  name: string
  kind: SegmentKind
  bridgeName: string
  ipv4Cidr: string
  dhcp: DHCPConfig
  attachments: SegmentAttachment[]
  takeoverConnectionIds?: string[]
}

export interface NetworkSegmentsResponse {
  generation: number
  items: NetworkSegment[]
}

export interface NetworkManagerConnection {
  id: string
  uuid: string
  type: string
  device?: string
}

export interface ObservedBridgePort { ifname: string; mac: string; mtu: number }
export interface ObservedBridge {
  ifname: string
  mac: string
  mtu: number
  addresses: string[]
  ports: ObservedBridgePort[]
  connections: NetworkManagerConnection[]
}
export interface BridgeConflict {
  severity: 'warning' | 'error'
  code: string
  resource?: string
  message: string
}
export interface BridgeCandidate {
  observed: ObservedBridge
  ownership: 'external' | 'pending_takeover' | 'routeforge'
  adoptable: boolean
  configuredSegmentId?: string
  suggestedSegment: NetworkSegment
  takeoverConnectionIds?: string[]
  conflicts: BridgeConflict[]
}
export interface BridgesResponse { generation: number; items: BridgeCandidate[] }
export interface BridgeAdoptionRequest {
  segmentId: string
  name: string
  kind: SegmentKind
  ipv4Cidr: string
  dhcp: DHCPConfig
}

export type WireGuardMode = 'remote_access' | 'site_to_site'

export interface WireGuardPeer {
  id: string
  name: string
  publicKey: string
  allowedIps: string[]
  endpoint?: string
  persistentKeepalive?: number
  presharedKeyConfigured: boolean
}

export interface WireGuardTunnel {
  id: string
  name: string
  mode: WireGuardMode
  interfaceName: string
  addresses: string[]
  listenPort: number
  publicKey: string
  privateKeyConfigured: boolean
  allowedZones: ZoneID[]
  peers: WireGuardPeer[]
}

export interface WireGuardPeerRequest extends Omit<WireGuardPeer, 'presharedKeyConfigured'> { presharedKey?: string }
export interface WireGuardTunnelRequest extends Omit<WireGuardTunnel, 'publicKey' | 'privateKeyConfigured' | 'peers'> {
  privateKey?: string
  peers: WireGuardPeerRequest[]
}
export interface WireGuardTunnelsResponse { generation: number; items: WireGuardTunnel[] }

export type IPv6WANMode = 'disabled' | 'dhcpv6_pd' | 'static'
export type IPv6SegmentMode = 'disabled' | 'delegated' | 'static'
export type IPv6AddressMode = 'slaac' | 'stateless_dhcpv6' | 'stateful_dhcpv6'
export interface IPv6Config {
  wan: { mode: IPv6WANMode; prefixHint?: string; staticPrefix?: string }
  segments: { segmentId: string; mode: IPv6SegmentMode; subnetId: number; staticPrefix?: string; addressMode: IPv6AddressMode; rdnss: string[] }[]
}

export interface PlanDiagnostic { severity: 'error' | 'warning'; code: string; path: string; message: string }
export interface PlanStep { id: string; kind: string; summary: string; risk: string; resourceIds: string[]; reversible: boolean }
export interface ValidationResult { valid: boolean; diagnostics: PlanDiagnostic[]; steps: PlanStep[] }

export type ChangeSetState = 'validated' | 'applying' | 'pending_confirmation' | 'confirmed' | 'rolling_back' | 'rolled_back' | 'failed'

export interface ChangeSet {
  id: string
  baseGeneration: number
  state: ChangeSetState
  plan: ValidationResult
  config: unknown
  warningsAcknowledged: boolean
  createdAt: string
  confirmationDeadline?: string
  failure?: string
}

export interface AuditEvent {
  id: string
  createdAt: string
  actor: string
  source: string
  requestId: string
  action: string
  objectType: string
  objectId: string
  changeSetId?: string
  beforeGeneration?: number
  afterGeneration?: number
  result: string
  details?: unknown
}
