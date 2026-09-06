import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { uplinkClient } from './client'
import { useUplinkStore } from './store'

vi.mock('./client', () => ({
  uplinkClient: {
    uplinks: vi.fn(async () => ({ generation: 1, items: [] })),
    groups: vi.fn(async () => ({ generation: 1, items: [] })),
    policies: vi.fn(async () => ({ generation: 1, items: [] })),
    qos: vi.fn(async () => ({ generation: 1, items: [] })),
  },
}))

describe('uplink store loading', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('reuses loaded data while navigating between WAN pages', async () => {
    const store = useUplinkStore()

    await store.load()
    await store.load()

    expect(uplinkClient.uplinks).toHaveBeenCalledTimes(1)
    expect(uplinkClient.groups).toHaveBeenCalledTimes(1)
    expect(uplinkClient.policies).toHaveBeenCalledTimes(1)
    expect(uplinkClient.qos).toHaveBeenCalledTimes(1)

    await store.load(true)
    expect(uplinkClient.uplinks).toHaveBeenCalledTimes(2)
  })
})
