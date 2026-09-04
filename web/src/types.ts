export type InterfacePurpose = 'unassigned' | 'wan' | 'lan_bridge_port'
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

export type ZoneID = 'lan' | 'docker' | 'wan'
export type ZoneAction = 'accept' | 'drop'

export interface ZoneOverview {
  generation: number
  dockerAvailable: boolean
  dockerDiagnostic?: string
  zones: {
    id: ZoneID
    name: string
    inputPolicy: 'restricted' | 'host_default' | 'drop'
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
