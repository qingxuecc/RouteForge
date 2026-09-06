import { request } from '../../api'
import type { QoSPolicy, RoutingPolicy, Uplink, UplinkRequest, WANGroup } from './types'

const headers = (generation: number) => ({ 'Content-Type': 'application/json', 'If-Match': String(generation) })
const collection = <T>(path: string) => request<{ generation: number; items: T[] }>(path)

export const uplinkClient = {
  uplinks: () => collection<Uplink>('/api/v1/uplinks'),
  createUplink: (generation: number, item: UplinkRequest) => request<{ generation: number; uplink: Uplink }>('/api/v1/uplinks', { method: 'POST', headers: headers(generation), body: JSON.stringify(item) }),
  updateUplink: (generation: number, item: UplinkRequest) => request<{ generation: number; uplink: Uplink }>(`/api/v1/uplinks/${encodeURIComponent(item.id)}`, { method: 'PUT', headers: headers(generation), body: JSON.stringify(item) }),
  deleteUplink: (generation: number, id: string) => request<{ generation: number }>(`/api/v1/uplinks/${encodeURIComponent(id)}`, { method: 'DELETE', headers: { 'If-Match': String(generation) } }),
  groups: () => collection<WANGroup>('/api/v1/routing/wan-groups'),
  createGroup: (generation: number, item: WANGroup) => request<{ generation: number; wanGroup: WANGroup }>('/api/v1/routing/wan-groups', { method: 'POST', headers: headers(generation), body: JSON.stringify(item) }),
  updateGroup: (generation: number, item: WANGroup) => request<{ generation: number; wanGroup: WANGroup }>(`/api/v1/routing/wan-groups/${encodeURIComponent(item.id)}`, { method: 'PUT', headers: headers(generation), body: JSON.stringify(item) }),
  deleteGroup: (generation: number, id: string) => request<{ generation: number }>(`/api/v1/routing/wan-groups/${encodeURIComponent(id)}`, { method: 'DELETE', headers: { 'If-Match': String(generation) } }),
  policies: () => collection<RoutingPolicy>('/api/v1/routing/policies'),
  createPolicy: (generation: number, item: RoutingPolicy) => request<{ generation: number; policy: RoutingPolicy }>('/api/v1/routing/policies', { method: 'POST', headers: headers(generation), body: JSON.stringify(item) }),
  updatePolicy: (generation: number, item: RoutingPolicy) => request<{ generation: number; policy: RoutingPolicy }>(`/api/v1/routing/policies/${encodeURIComponent(item.id)}`, { method: 'PUT', headers: headers(generation), body: JSON.stringify(item) }),
  deletePolicy: (generation: number, id: string) => request<{ generation: number }>(`/api/v1/routing/policies/${encodeURIComponent(id)}`, { method: 'DELETE', headers: { 'If-Match': String(generation) } }),
  qos: () => collection<QoSPolicy>('/api/v1/qos/policies'),
  createQoS: (generation: number, item: QoSPolicy) => request<{ generation: number; policy: QoSPolicy }>('/api/v1/qos/policies', { method: 'POST', headers: headers(generation), body: JSON.stringify(item) }),
  updateQoS: (generation: number, item: QoSPolicy) => request<{ generation: number; policy: QoSPolicy }>(`/api/v1/qos/policies/${encodeURIComponent(item.id)}`, { method: 'PUT', headers: headers(generation), body: JSON.stringify(item) }),
  deleteQoS: (generation: number, id: string) => request<{ generation: number }>(`/api/v1/qos/policies/${encodeURIComponent(id)}`, { method: 'DELETE', headers: { 'If-Match': String(generation) } }),
}
