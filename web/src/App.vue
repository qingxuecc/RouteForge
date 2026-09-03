<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api } from './api'
import InterfaceSections from './components/InterfaceSections.vue'
import ManageInterfaceDialog from './components/ManageInterfaceDialog.vue'
import NetworkSettingsForm from './components/NetworkSettingsForm.vue'
import type { ChangeSet, InterfaceView, ManageRequest, NetworkSettings, StatusResponse, ValidationResult } from './types'

const interfaces = ref<InterfaceView[]>([])
const status = ref<StatusResponse | null>(null)
const generation = ref(0)
const loading = ref(true)
const submitting = ref(false)
const message = ref('')
const selected = ref<InterfaceView | null>(null)
const staticDNS = ref('')
const settings = ref<NetworkSettings>({ lan: { bridgeName: 'br-lan', cidr: '10.10.1.1/24', portInterfaceIds: [] }, dhcp: { enabled: true, rangeStart: '10.10.1.100', rangeEnd: '10.10.1.200', lease: '12h', domain: 'lan', upstreamDns: [] }, forwarding: { enabled: true } })
const validation = ref<ValidationResult | null>(null)
const frozenChangeSet = ref<ChangeSet | null>(null)
const form = reactive<ManageRequest>({
  displayName: '',
  purpose: 'wan',
  ipv4: { method: 'dhcp' },
  defaultRoute: true,
  mtu: 1500,
})

const managed = computed(() => interfaces.value.filter((item) => item.bindingState === 'managed'))
const available = computed(() => interfaces.value.filter((item) => item.bindingState === 'unmanaged' && item.allowedActions.includes('manage')))
const needsAttention = computed(() => interfaces.value.filter((item) => item.bindingState === 'missing' || item.bindingState === 'identity_mismatch'))
const lanPortCandidates = computed(() => managed.value.filter((item) => item.managed?.purpose === 'lan_bridge_port'))

watch(() => form.purpose, (purpose) => {
  if (purpose === 'lan_bridge_port') {
    form.ipv4 = { method: 'none' }
    form.defaultRoute = false
  } else if (purpose === 'wan' && form.ipv4.method === 'none') {
    form.ipv4 = { method: 'dhcp' }
    form.defaultRoute = true
  }
})

watch(settings, () => {
  validation.value = null
  frozenChangeSet.value = null
}, { deep: true })

async function load(): Promise<void> {
  loading.value = true
  message.value = ''
  try {
    const [nextStatus, nextInterfaces, nextSettings] = await Promise.all([api.status(), api.interfaces(), api.networkSettings()])
    status.value = nextStatus
    interfaces.value = nextInterfaces.items
    generation.value = nextInterfaces.generation
    settings.value = { lan: nextSettings.lan, dhcp: nextSettings.dhcp, forwarding: nextSettings.forwarding }
    validation.value = null
    frozenChangeSet.value = null
  } catch (error) {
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
    validation.value = null
    frozenChangeSet.value = null
    message.value = 'LAN 与 DHCP 草稿已保存，尚未修改主机网络。'
  } catch (error) {
    message.value = error instanceof Error ? error.message : '保存失败'
  } finally {
    submitting.value = false
  }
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
  message.value = ''
  try {
    frozenChangeSet.value = await api.createChangeSet(generation.value, hasWarnings)
    message.value = 'ChangeSet 已冻结；当前版本只保存配置与计划，不会执行主机网络变更。'
  } catch (error) {
    message.value = error instanceof Error ? error.message : '冻结 ChangeSet 失败'
  } finally {
    submitting.value = false
  }
}

function openManage(item: InterfaceView): void {
  selected.value = item
  form.displayName = item.ifname || item.mac
  form.purpose = 'wan'
  form.ipv4 = { method: 'dhcp' }
  staticDNS.value = ''
  form.defaultRoute = true
  form.mtu = item.mtu || 1500
}

async function manage(): Promise<void> {
  if (!selected.value) return
  submitting.value = true
  message.value = ''
  try {
    const payload: ManageRequest = {
      ...form,
      ipv4: {
        ...form.ipv4,
        dns: staticDNS.value.split(',').map((value) => value.trim()).filter(Boolean),
      },
    }
    await api.manage(selected.value.observedId, generation.value, payload)
    selected.value = null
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

onMounted(load)
</script>

<template>
  <main>
    <header>
      <div>
        <p class="eyebrow">RouteForge · M1 只读发现与草稿管理</p>
        <h1>接口管理</h1>
      </div>
      <button class="secondary" :disabled="loading" @click="load">刷新发现结果</button>
    </header>

    <p v-if="message" class="notice" role="status">{{ message }}</p>
    <section class="status-card">
      <span class="status-dot" :class="status?.status ?? 'unknown'" />
      <div><strong>{{ status?.status ?? 'loading' }}</strong><small>配置版本 {{ generation }} · 已发现 {{ status?.interfaces ?? 0 }} 个接口</small></div>
      <div v-if="status?.missingBindings" class="warning">{{ status.missingBindings }} 个已纳管接口需要处理</div>
    </section>

    <InterfaceSections :managed="managed" :available="available" :needs-attention="needsAttention" @manage="openManage" @unmanage="unmanage" />
    <NetworkSettingsForm v-model:settings="settings" :validation="validation" :frozen-change-set="frozenChangeSet" :submitting="submitting" :lan-port-candidates="lanPortCandidates" @save="saveNetwork" @preview="previewPlan" @freeze="freezeChangeSet" />
    <ManageInterfaceDialog v-model:selected="selected" v-model:form="form" v-model:static-d-n-s="staticDNS" :submitting="submitting" @submit="manage" />
  </main>
</template>
