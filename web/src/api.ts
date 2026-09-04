import type { ChangeSet, DockerInventory, InterfacesResponse, ManageRequest, NetworkSettings, NetworkSettingsResponse, PortForward, PortForwardRequest, PortForwardsResponse, SessionResponse, StatusResponse, ValidationResult, ZoneOverview } from './types'

export class APIError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message)
  }
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers)
  const method = options?.method?.toUpperCase() ?? 'GET'
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    const csrfToken = cookie('routeforge_csrf')
    if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  }
  const response = await fetch(path, { ...options, credentials: 'same-origin', headers })
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { message?: string } | null
    throw new APIError(response.status, body?.message ?? `请求失败 (${response.status})`)
  }
  return response.status === 204 ? (undefined as T) : (response.json() as Promise<T>)
}

function cookie(name: string): string {
  const prefix = `${encodeURIComponent(name)}=`
  const match = document.cookie.split(';').map((value) => value.trim()).find((value) => value.startsWith(prefix))
  return match ? decodeURIComponent(match.slice(prefix.length)) : ''
}

export const api = {
  createSession: (bootstrapToken: string) => request<SessionResponse>('/api/v1/session', {
    method: 'POST',
    headers: { Authorization: `Bearer ${bootstrapToken}` },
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
}
