import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'

import { APIError, api } from '../api'
import { usePortForwards } from '../composables/usePortForwards'
import { useTrafficRules } from '../composables/useTrafficRules'
import type { BridgeAdoptionRequest, BridgeCandidate, ChangeSet, DockerInventory, InterfaceView, IPv6Config, ManageRequest, NetworkSegment, NetworkSettings, StatusResponse, ValidationResult, WireGuardTunnel, WireGuardTunnelRequest, ZoneOverview } from '../types'
import { cloneModel } from '../utils/clone'
import { useAuthStore } from './auth'

const defaultSettings = (): NetworkSettings => ({
  lan: { bridgeName: 'br-lan', cidr: '10.10.1.1/24', portInterfaceIds: [] },
  dhcp: { enabled: true, rangeStart: '10.10.1.100', rangeEnd: '10.10.1.200', lease: '12h', domain: 'lan', upstreamDns: [] },
  forwarding: { enabled: true },
})

export const useNetworkStore = defineStore('network', () => {
  const auth = useAuthStore()
  const interfaces = ref<InterfaceView[]>([])
  const status = ref<StatusResponse | null>(null)
  const generation = ref(0)
  const loading = ref(false)
  const submitting = ref(false)
  const message = ref('')
  const dockerInventory = ref<DockerInventory | null>(null)
  const zoneOverview = ref<ZoneOverview | null>(null)
  const settings = ref<NetworkSettings>(defaultSettings())
  const segments = ref<NetworkSegment[]>([])
  const bridges = ref<BridgeCandidate[]>([])
  const wireGuardTunnels = ref<WireGuardTunnel[]>([])
  const ipv6 = ref<IPv6Config>({ wan: { mode: 'disabled' }, segments: [] })
  const validation = ref<ValidationResult | null>(null)
  const frozenChangeSet = ref<ChangeSet | null>(null)

  function invalidatePlan(): void {
    validation.value = null
    frozenChangeSet.value = null
  }

  const portForwardState = usePortForwards(generation, submitting, message, invalidatePlan)
  const trafficRuleState = useTrafficRules(generation, submitting, message, invalidatePlan)
  const managed = computed(() => interfaces.value.filter((item) => item.bindingState === 'managed'))
  const available = computed(() => interfaces.value.filter((item) => item.bindingState === 'unmanaged' && (item.allowedActions ?? []).includes('manage')))
  const needsAttention = computed(() => interfaces.value.filter((item) => item.bindingState === 'missing' || item.bindingState === 'identity_mismatch'))
  const lanPortCandidates = computed(() => managed.value.filter((item) => ['lan_bridge_port', 'segment_port'].includes(item.managed?.purpose ?? '')))

  watch(settings, invalidatePlan, { deep: true })

  async function discoverDocker(): Promise<DockerInventory> {
    try {
      return await api.dockerServices()
    } catch {
      return {
        available: false, diagnostic: 'Docker 发现请求失败', observedAt: new Date().toISOString(),
        engine: { version: '', apiVersion: '', os: '', arch: '' }, networks: [], containers: [], publishedPorts: [],
      }
    }
  }

  async function load(): Promise<void> {
    loading.value = true
    message.value = ''
    try {
      const [nextStatus, nextInterfaces, nextSettings, nextSegments, nextBridges, nextWireGuard, nextIPv6, nextDocker, nextZones] = await Promise.all([
        api.status(), api.interfaces(), api.networkSettings(), api.networkSegments(), api.bridges(), api.wireGuardTunnels(), api.ipv6(), discoverDocker(), api.zones().catch(() => null), portForwardState.load(), trafficRuleState.load(),
      ])
      status.value = nextStatus
      interfaces.value = nextInterfaces.items.map((item) => ({
        ...item,
        flags: item.flags ?? [],
        addresses: item.addresses ?? [],
        allowedActions: item.allowedActions ?? [],
      }))
      generation.value = nextInterfaces.generation
      settings.value = { lan: nextSettings.lan, dhcp: nextSettings.dhcp, forwarding: nextSettings.forwarding }
      segments.value = nextSegments.items
      bridges.value = nextBridges.items ?? []
      wireGuardTunnels.value = nextWireGuard.items
      ipv6.value = nextIPv6.ipv6
      dockerInventory.value = nextDocker
      zoneOverview.value = nextZones
      invalidatePlan()
    } catch (error) {
      if (error instanceof APIError && error.status === 401) auth.markExpired()
      message.value = error instanceof Error ? error.message : '无法连接 RouteForge API'
    } finally {
      loading.value = false
    }
  }

  async function saveNetwork(): Promise<void> {
    submitting.value = true
    message.value = ''
    try {
      const response = await api.saveNetworkSettings(generation.value, settings.value)
      generation.value = response.generation
      invalidatePlan()
      message.value = 'LAN 与 DHCP 草稿已保存，尚未修改主机网络。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '保存失败'
    } finally {
      submitting.value = false
    }
  }

  async function saveSegment(segment: NetworkSegment, create: boolean): Promise<void> {
    submitting.value = true
    message.value = ''
    try {
      const response = create
        ? await api.createNetworkSegment(generation.value, segment)
        : await api.updateNetworkSegment(segment.id, generation.value, segment)
      generation.value = response.generation
      const index = segments.value.findIndex((item) => item.id === response.segment.id)
      if (index < 0) segments.value.push(response.segment)
      else segments.value[index] = response.segment
      invalidatePlan()
      message.value = '网段草稿已保存；创建 ChangeSet 后才会应用到主机。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '保存网段失败'
      throw error
    } finally {
      submitting.value = false
    }
  }

  async function removeSegment(segment: NetworkSegment): Promise<void> {
    if (segment.id === 'lan' || !confirm(`删除网段“${segment.name}”？此操作只修改草稿。`)) return
    submitting.value = true
    try {
      const response = await api.deleteNetworkSegment(segment.id, generation.value)
      generation.value = response.generation
      segments.value = segments.value.filter((item) => item.id !== segment.id)
      invalidatePlan()
      message.value = '网段已从草稿删除。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '删除网段失败'
    } finally {
      submitting.value = false
    }
  }

  async function adoptBridge(ifname: string, request: BridgeAdoptionRequest): Promise<void> {
    submitting.value = true
    message.value = ''
    try {
      const response = await api.adoptBridge(ifname, generation.value, request)
      generation.value = response.generation
      await load()
      message.value = `网桥 ${ifname} 已反向生成 RouteForge 草稿；创建并应用 ChangeSet 后才会接管 NetworkManager 配置。`
    } catch (error) {
      message.value = error instanceof Error ? error.message : '导入网桥失败'
      throw error
    } finally {
      submitting.value = false
    }
  }

  async function saveWireGuard(request: WireGuardTunnelRequest, create: boolean): Promise<void> {
    submitting.value = true
    try {
      const response = create ? await api.createWireGuardTunnel(generation.value, request) : await api.updateWireGuardTunnel(request.id, generation.value, request)
      generation.value = response.generation
      const index = wireGuardTunnels.value.findIndex((item) => item.id === response.tunnel.id)
      if (index < 0) wireGuardTunnels.value.push(response.tunnel)
      else wireGuardTunnels.value[index] = response.tunnel
      invalidatePlan()
      message.value = 'WireGuard 草稿已加密保存；ChangeSet 应用前不会修改主机。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '保存 WireGuard 隧道失败'
      throw error
    } finally { submitting.value = false }
  }

  async function removeWireGuard(tunnel: WireGuardTunnel): Promise<void> {
    if (!confirm(`删除 WireGuard 隧道“${tunnel.name}”？`)) return
    submitting.value = true
    try {
      const response = await api.deleteWireGuardTunnel(tunnel.id, generation.value)
      generation.value = response.generation
      wireGuardTunnels.value = wireGuardTunnels.value.filter((item) => item.id !== tunnel.id)
      invalidatePlan()
    } catch (error) { message.value = error instanceof Error ? error.message : '删除 WireGuard 隧道失败' }
    finally { submitting.value = false }
  }

  async function saveIPv6(config: IPv6Config): Promise<void> {
    submitting.value = true
    try { const response = await api.saveIPv6(generation.value, config); generation.value = response.generation; ipv6.value = cloneModel(config); invalidatePlan(); message.value = 'IPv6 PD/RA 草稿已保存。' }
    catch (error) { message.value = error instanceof Error ? error.message : '保存 IPv6 配置失败'; throw error }
    finally { submitting.value = false }
  }

  async function previewPlan(): Promise<void> {
    try {
      validation.value = await api.validate()
      frozenChangeSet.value = null
      message.value = validation.value.valid ? '校验通过：以下步骤只作预览，尚未执行。' : '草稿存在错误，无法创建变更计划。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '校验失败'
    }
  }

  async function freezeChangeSet(): Promise<void> {
    if (!validation.value?.valid) return
    const hasWarnings = validation.value.diagnostics.some((diagnostic) => diagnostic.severity === 'warning')
    if (hasWarnings && !confirm('计划包含警告。确认已阅读风险并继续冻结 ChangeSet？')) return
    submitting.value = true
    try {
      frozenChangeSet.value = await api.createChangeSet(generation.value, hasWarnings)
      message.value = 'ChangeSet 已冻结，尚未执行主机网络变更。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '冻结 ChangeSet 失败'
    } finally {
      submitting.value = false
    }
  }

  async function executeChangeSet(action: 'apply' | 'confirm' | 'rollback', item: ChangeSet): Promise<void> {
    submitting.value = true
    try {
      const next = action === 'apply' ? await api.applyChangeSet(item.id) : action === 'confirm' ? await api.confirmChangeSet(item.id) : await api.rollbackChangeSet(item.id)
      frozenChangeSet.value = next
      if (status.value) status.value.activeChangeSet = next.state === 'pending_confirmation' ? next : null
      message.value = action === 'apply' ? '主机变更已应用；请在截止时间前确认，否则系统将自动回滚。' : action === 'confirm' ? 'ChangeSet 已确认。' : 'ChangeSet 已回滚。'
    } catch (error) {
      const failedChangeSet = error instanceof APIError ? error.body?.changeSet : undefined
      const failureMessage = failedChangeSet?.failure
        ? `ChangeSet 操作失败：${failedChangeSet.failure}`
        : error instanceof Error ? error.message : 'ChangeSet 操作失败'
      await load()
      if (failedChangeSet) {
        frozenChangeSet.value = failedChangeSet
        if (status.value) status.value.activeChangeSet = failedChangeSet.state === 'pending_confirmation' ? failedChangeSet : null
      }
      message.value = failureMessage
    } finally { submitting.value = false }
  }

  async function manage(observedID: string, request: ManageRequest): Promise<void> {
    submitting.value = true
    try {
      await api.manage(observedID, generation.value, request)
      await load()
      message.value = '接口已加入草稿配置，尚未修改主机网络。'
    } catch (error) {
      message.value = error instanceof Error ? error.message : '保存失败'
    } finally {
      submitting.value = false
    }
  }

  async function unmanage(item: InterfaceView): Promise<void> {
    if (!item.managed || !confirm(`解除“${item.managed.displayName}”的 RouteForge 管理？这不会修改主机网络。`)) return
    try {
      await api.unmanage(item.managed.id, generation.value)
      await load()
    } catch (error) {
      message.value = error instanceof Error ? error.message : '操作失败'
    }
  }

  function clear(): void {
    interfaces.value = []
    status.value = null
    dockerInventory.value = null
    zoneOverview.value = null
    segments.value = []
    bridges.value = []
    wireGuardTunnels.value = []
    ipv6.value = { wan: { mode: 'disabled' }, segments: [] }
    portForwardState.clear()
    trafficRuleState.clear()
  }

  return {
    interfaces, status, generation, loading, submitting, message, dockerInventory, zoneOverview, settings, segments, bridges, wireGuardTunnels, ipv6,
    validation, frozenChangeSet, managed, available, needsAttention, lanPortCandidates,
    portForwards: portForwardState.items, portForwardManager: portForwardState.manager,
    trafficRules: trafficRuleState.items, trafficRuleManager: trafficRuleState.manager,
    load, saveNetwork, saveSegment, removeSegment, adoptBridge, saveWireGuard, removeWireGuard, saveIPv6, previewPlan, freezeChangeSet, executeChangeSet, manage, unmanage, clear,
    savePortForward: portForwardState.save, removePortForward: portForwardState.remove,
    saveTrafficRule: trafficRuleState.save, removeTrafficRule: trafficRuleState.remove,
  }
})
