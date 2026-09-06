import { ref } from 'vue'
import { defineStore } from 'pinia'

import { uplinkClient } from './client'
import type { QoSPolicy, RoutingPolicy, Uplink, UplinkRequest, WANGroup } from './types'
import { useNetworkStore } from '../../stores/network'

export const useUplinkStore = defineStore('uplinks', () => {
  const network = useNetworkStore()
  const uplinks = ref<Uplink[]>([])
  const groups = ref<WANGroup[]>([])
  const policies = ref<RoutingPolicy[]>([])
  const qos = ref<QoSPolicy[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')
  let inFlight: Promise<void> | undefined

  async function fetchAll(): Promise<void> {
    loading.value = true
    try {
      const [nextUplinks, nextGroups, nextPolicies, nextQoS] = await Promise.all([uplinkClient.uplinks(), uplinkClient.groups(), uplinkClient.policies(), uplinkClient.qos()])
      uplinks.value = nextUplinks.items; groups.value = nextGroups.items; policies.value = nextPolicies.items; qos.value = nextQoS.items
      network.generation = Math.max(nextUplinks.generation, nextGroups.generation, nextPolicies.generation, nextQoS.generation)
      loaded.value = true
      error.value = ''
    } catch (cause) { error.value = cause instanceof Error ? cause.message : '无法加载 WAN 配置' }
    finally { loading.value = false }
  }

  async function load(force = false): Promise<void> {
    if (!force && loaded.value) return
    if (inFlight) return inFlight
    inFlight = fetchAll().finally(() => { inFlight = undefined })
    return inFlight
  }

  async function saveUplink(item: UplinkRequest, create: boolean): Promise<void> { const response = create ? await uplinkClient.createUplink(network.generation, item) : await uplinkClient.updateUplink(network.generation, item); network.generation = response.generation; await load(true) }
  async function removeUplink(id: string): Promise<void> { const response = await uplinkClient.deleteUplink(network.generation, id); network.generation = response.generation; await load(true) }
  async function saveGroup(item: WANGroup, create: boolean): Promise<void> { const response = create ? await uplinkClient.createGroup(network.generation, item) : await uplinkClient.updateGroup(network.generation, item); network.generation = response.generation; await load(true) }
  async function removeGroup(id: string): Promise<void> { const response = await uplinkClient.deleteGroup(network.generation, id); network.generation = response.generation; await load(true) }
  async function savePolicy(item: RoutingPolicy, create: boolean): Promise<void> { const response = create ? await uplinkClient.createPolicy(network.generation, item) : await uplinkClient.updatePolicy(network.generation, item); network.generation = response.generation; await load(true) }
  async function removePolicy(id: string): Promise<void> { const response = await uplinkClient.deletePolicy(network.generation, id); network.generation = response.generation; await load(true) }
  async function saveQoS(item: QoSPolicy, create: boolean): Promise<void> { const response = create ? await uplinkClient.createQoS(network.generation, item) : await uplinkClient.updateQoS(network.generation, item); network.generation = response.generation; await load(true) }
  async function removeQoS(id: string): Promise<void> { const response = await uplinkClient.deleteQoS(network.generation, id); network.generation = response.generation; await load(true) }

  return { uplinks, groups, policies, qos, loading, loaded, error, load, saveUplink, removeUplink, saveGroup, removeGroup, savePolicy, removePolicy, saveQoS, removeQoS }
})
