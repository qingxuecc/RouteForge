import type { ChangeSet, InterfacesResponse, ManageRequest, NetworkSettings, NetworkSettingsResponse, StatusResponse, ValidationResult } from './types'

export class APIError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message)
  }
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(path, options)
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { message?: string } | null
    throw new APIError(response.status, body?.message ?? `请求失败 (${response.status})`)
  }
  return response.status === 204 ? (undefined as T) : (response.json() as Promise<T>)
}

export const api = {
  status: () => request<StatusResponse>('/api/v1/status'),
  interfaces: () => request<InterfacesResponse>('/api/v1/interfaces'),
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
