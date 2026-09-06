import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'

import type { InterfaceView } from '../types'
import { useNetworkStore } from './network'

describe('network store compatibility', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('treats a null allowedActions field from an older daemon as no actions', () => {
    const store = useNetworkStore()
    store.interfaces = [{
      observedId: 'eth0', ifname: 'eth0', mac: '02:00:00:00:00:01', mtu: 1500,
      flags: [], addresses: [], isLoopback: false, bindingState: 'unmanaged', allowedActions: null,
    } as unknown as InterfaceView]

    expect(store.available).toEqual([])
  })
})
