import type { AdminAccountResponse, AuditEvent, BridgeAdoptionRequest, BridgesResponse, ChangeSet, DockerInventory, InterfacesResponse, IPv6Config, ManageRequest, NetworkSegment, NetworkSegmentsResponse, NetworkSettings, NetworkSettingsResponse, PortForward, PortForwardRequest, PortForwardsResponse, SessionResponse, SetupStatusResponse, StatusResponse, TrafficRule, TrafficRuleRequest, TrafficRulesResponse, ValidationResult, WireGuardTunnel, WireGuardTunnelRequest, WireGuardTunnelsResponse, ZoneOverview } from './types'

export class APIError extends Error {
  constructor(public readonly status: number, message: string, public readonly body: APIErrorBody | null = null) {
    super(message)
  }
}

export interface APIErrorBody {
  code?: string
  message?: string
  changeSet?: ChangeSet
}

export async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers)
  const method = options?.method?.toUpperCase() ?? 'GET'
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    const csrfToken = cookie('routeforge_csrf')
    if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  }
  const response = await fetch(path, { ...options, credentials: 'same-origin', headers })
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as APIErrorBody | null
    if (response.status === 401 && typeof window !== 'undefined') window.dispatchEvent(new Event('routeforge:unauthorized'))
    throw new APIError(response.status, body?.message ?? `请求失败 (${response.status})`, body)
  }
  return response.status === 204 ? (undefined as T) : (response.json() as Promise<T>)
}

function cookie(name: string): string {
  const prefix = `${encodeURIComponent(name)}=`
  const match = document.cookie.split(';').map((value) => value.trim()).find((value) => value.startsWith(prefix))
  return match ? decodeURIComponent(match.slice(prefix.length)) : ''
}

export const api = {
	setupStatus: () => request<SetupStatusResponse>('/api/v1/setup/status'),
	setupAdmin: (username: string, password: string) => request<AdminAccountResponse>('/api/v1/setup', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ username, password }),
	}),
	createSession: (username: string, password: string) => request<SessionResponse>('/api/v1/session', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ username, password }),
	}),
	changePassword: (currentPassword: string, newPassword: string) => request<void>('/api/v1/account/password', {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ currentPassword, newPassword }),
	}),
  keepAlive: () => request<SessionResponse>('/api/v1/session/keepalive', { method: 'POST' }),
  deleteSession: () => request<void>('/api/v1/session', { method: 'DELETE' }),
  status: () => request<StatusResponse>('/api/v1/status'),
  interfaces: () => request<InterfacesResponse>('/api/v1/interfaces'),
  dockerServices: () => request<DockerInventory>('/api/v1/docker/services'),
  zones: () => request<ZoneOverview>('/api/v1/zones'),
  portForwards: () => request<PortForwardsResponse>('/api/v1/port-forwards'),
  createPortForward: (generation: number, payload: PortForwardRequest) =>
    request<{ generation: number; portForward: PortForward }>('/api/v1/port-forwards', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) },
      body: JSON.stringify(payload),
    }),
  updatePortForward: (id: string, generation: number, payload: PortForwardRequest) =>
    request<{ generation: number; portForward: PortForward }>(`/api/v1/port-forwards/${encodeURIComponent(id)}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) },
      body: JSON.stringify(payload),
    }),
  deletePortForward: (id: string, generation: number) =>
    request<{ generation: number }>(`/api/v1/port-forwards/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      headers: { 'If-Match': String(generation) },
    }),
  trafficRules: () => request<TrafficRulesResponse>('/api/v1/firewall/rules'),
  createTrafficRule: (generation: number, payload: TrafficRuleRequest) =>
    request<{ generation: number; trafficRule: TrafficRule }>('/api/v1/firewall/rules', {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  updateTrafficRule: (id: string, generation: number, payload: TrafficRuleRequest) =>
    request<{ generation: number; trafficRule: TrafficRule }>(`/api/v1/firewall/rules/${encodeURIComponent(id)}`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  deleteTrafficRule: (id: string, generation: number) =>
    request<{ generation: number }>(`/api/v1/firewall/rules/${encodeURIComponent(id)}`, {
      method: 'DELETE', headers: { 'If-Match': String(generation) },
    }),
  manage: (observedID: string, generation: number, payload: ManageRequest) =>
    request(`/api/v1/interfaces/${encodeURIComponent(observedID)}/manage`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) },
      body: JSON.stringify(payload),
    }),
  unmanage: (id: string, generation: number) =>
    request<void>(`/api/v1/interfaces/${encodeURIComponent(id)}/unmanage`, {
      method: 'POST',
      headers: { 'If-Match': String(generation) },
    }),
  networkSettings: () => request<NetworkSettingsResponse>('/api/v1/network/settings'),
  networkSegments: () => request<NetworkSegmentsResponse>('/api/v1/network/segments'),
  bridges: () => request<BridgesResponse>('/api/v1/network/bridges'),
  adoptBridge: (ifname: string, generation: number, payload: BridgeAdoptionRequest) =>
    request<{ generation: number; segment: NetworkSegment }>(`/api/v1/network/bridges/${encodeURIComponent(ifname)}/adopt`, {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  createNetworkSegment: (generation: number, payload: NetworkSegment) =>
    request<{ generation: number; segment: NetworkSegment }>('/api/v1/network/segments', {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  updateNetworkSegment: (id: string, generation: number, payload: NetworkSegment) =>
    request<{ generation: number; segment: NetworkSegment }>(`/api/v1/network/segments/${encodeURIComponent(id)}`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  deleteNetworkSegment: (id: string, generation: number) =>
    request<{ generation: number }>(`/api/v1/network/segments/${encodeURIComponent(id)}`, {
      method: 'DELETE', headers: { 'If-Match': String(generation) },
    }),
  wireGuardTunnels: () => request<WireGuardTunnelsResponse>('/api/v1/wireguard/tunnels'),
  createWireGuardTunnel: (generation: number, payload: WireGuardTunnelRequest) =>
    request<{ generation: number; tunnel: WireGuardTunnel }>('/api/v1/wireguard/tunnels', {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  updateWireGuardTunnel: (id: string, generation: number, payload: WireGuardTunnelRequest) =>
    request<{ generation: number; tunnel: WireGuardTunnel }>(`/api/v1/wireguard/tunnels/${encodeURIComponent(id)}`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
    }),
  deleteWireGuardTunnel: (id: string, generation: number) =>
    request<{ generation: number }>(`/api/v1/wireguard/tunnels/${encodeURIComponent(id)}`, {
      method: 'DELETE', headers: { 'If-Match': String(generation) },
    }),
  ipv6: () => request<{ generation: number; ipv6: IPv6Config }>('/api/v1/network/ipv6'),
  saveIPv6: (generation: number, payload: IPv6Config) => request<{ generation: number }>('/api/v1/network/ipv6', {
    method: 'PUT', headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) }, body: JSON.stringify(payload),
  }),
  saveNetworkSettings: (generation: number, payload: NetworkSettings) =>
    request<{ generation: number }>('/api/v1/network/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) },
      body: JSON.stringify(payload),
    }),
  validate: () => request<ValidationResult>('/api/v1/changesets/validate', { method: 'POST' }),
  createChangeSet: (generation: number, acknowledgeWarnings: boolean) =>
    request<ChangeSet>('/api/v1/changesets', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'If-Match': String(generation) },
      body: JSON.stringify({ acknowledgeWarnings }),
    }),
  applyChangeSet: (id: string) => request<ChangeSet>(`/api/v1/changesets/${encodeURIComponent(id)}/apply`, { method: 'POST' }),
  confirmChangeSet: (id: string) => request<ChangeSet>(`/api/v1/changesets/${encodeURIComponent(id)}/confirm`, { method: 'POST' }),
  rollbackChangeSet: (id: string) => request<ChangeSet>(`/api/v1/changesets/${encodeURIComponent(id)}/rollback`, { method: 'POST' }),
  auditEvents: (limit = 50) => request<{ items: AuditEvent[] }>(`/api/v1/audit?limit=${limit}`),
}
