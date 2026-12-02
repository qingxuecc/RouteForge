import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('../api', async (importOriginal) => {
  const original = await importOriginal<typeof import('../api')>()
  return {
    ...original,
    api: {
      ...original.api,
      applyChangeSet: vi.fn(),
      status: vi.fn(),
      interfaces: vi.fn(),
      networkSettings: vi.fn(),
      networkSegments: vi.fn(),
      bridges: vi.fn(),
      wireGuardTunnels: vi.fn(),
      ipv6: vi.fn(),
      dockerServices: vi.fn(),
      zones: vi.fn(),
      portForwards: vi.fn(),
      trafficRules: vi.fn(),
    },
  }
})

import { APIError, api } from '../api'
import type { ChangeSet, InterfaceView } from '../types'
import { useNetworkStore } from './network'

describe('network store compatibility', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
  })

  it('treats a null allowedActions field from an older daemon as no actions', () => {
    const store = useNetworkStore()
    store.interfaces = [{
      observedId: 'eth0', ifname: 'eth0', mac: '02:00:00:00:00:01', mtu: 1500,
      flags: [], addresses: [], isLoopback: false, bindingState: 'unmanaged', allowedActions: null,
    } as unknown as InterfaceView]

    expect(store.available).toEqual([])
  })

  it('keeps ChangeSet failure details visible after refreshing state', async () => {
    const failed: ChangeSet = {
      id: 'change-1', baseGeneration: 1, state: 'failed', plan: { valid: true, diagnostics: [], steps: [] }, config: {},
      warningsAcknowledged: true, createdAt: '2026-09-06T12:00:00Z', failure: 'snapshot networkmanager: invalid field GENERAL.FILENAME',
    }
    const error = new APIError(422, 'ChangeSet operation failed', { changeSet: failed })
    vi.mocked(api.applyChangeSet).mockRejectedValueOnce(error)
    vi.mocked(api.status).mockResolvedValue({ status: 'failed', generation: 1, interfaces: 1, missingBindings: 0, activeChangeSet: null })
    vi.mocked(api.interfaces).mockResolvedValue({ generation: 1, items: [] })
    vi.mocked(api.networkSettings).mockResolvedValue({ generation: 1, lan: { bridgeName: 'br-lan', cidr: '10.10.1.1/24', portInterfaceIds: [] }, dhcp: { enabled: true, rangeStart: '10.10.1.100', rangeEnd: '10.10.1.200', lease: '12h', domain: 'lan', upstreamDns: [] }, forwarding: { enabled: true } })
    vi.mocked(api.networkSegments).mockResolvedValue({ generation: 1, items: [] })
    vi.mocked(api.bridges).mockResolvedValue({ generation: 1, items: [] })
    vi.mocked(api.wireGuardTunnels).mockResolvedValue({ generation: 1, items: [] })
    vi.mocked(api.ipv6).mockResolvedValue({ generation: 1, ipv6: { wan: { mode: 'disabled' }, segments: [] } })
    vi.mocked(api.dockerServices).mockResolvedValue({ available: false, observedAt: '', engine: { version: '', apiVersion: '', os: '', arch: '' }, networks: [], containers: [], publishedPorts: [] })
    vi.mocked(api.zones).mockResolvedValue({ generation: 1, dockerAvailable: false, zones: [], forwardPolicies: [], ownership: { ownedTables: [], dockerMode: 'observe_only', prohibitedOperations: [] } })
    vi.mocked(api.portForwards).mockResolvedValue({ generation: 1, items: [] })
    vi.mocked(api.trafficRules).mockResolvedValue({ generation: 1, items: [] })

    const store = useNetworkStore()
    await store.executeChangeSet('apply', { ...failed, state: 'validated', failure: undefined })

    expect(store.message).toContain('snapshot networkmanager: invalid field GENERAL.FILENAME')
    expect(store.frozenChangeSet?.state).toBe('failed')
  })
})
