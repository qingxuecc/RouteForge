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
