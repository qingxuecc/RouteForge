<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api } from './api'
import type { ChangeSet, InterfacePurpose, InterfaceView, ManageRequest, NetworkSettings, StatusResponse, ValidationResult } from './types'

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

function purposeLabel(value: InterfacePurpose): string {
  return { wan: 'WAN', lan_bridge_port: 'LAN Bridge 端口', unassigned: '未分配' }[value]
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

    <section>
      <div class="section-heading"><h2>已纳管</h2><span>{{ managed.length }}</span></div>
      <p v-if="managed.length === 0" class="empty">尚未纳管任何接口。添加接口只保存草稿，不会立即改动网络。</p>
      <article v-for="item in managed" :key="item.observedId" class="interface-card">
        <div><h3>{{ item.managed?.displayName }}</h3><p>{{ item.ifname }} · {{ item.mac }}</p></div>
        <div class="chips"><span>{{ purposeLabel(item.managed!.purpose) }}</span><span>{{ item.managed?.ipv4.method }}</span></div>
        <button class="danger" @click="unmanage(item)">解除管理</button>
      </article>
    </section>

    <section>
      <div class="section-heading"><h2>可纳管接口</h2><span>{{ available.length }}</span></div>
      <article v-for="item in available" :key="item.observedId" class="interface-card">
        <div><h3>{{ item.ifname }}</h3><p>{{ item.mac }} · MTU {{ item.mtu }} · {{ item.flags.join(', ') || 'unknown' }}</p></div>
        <button @click="openManage(item)">添加接口</button>
      </article>
    </section>

    <section v-if="needsAttention.length">
      <div class="section-heading"><h2>需要处理</h2><span class="warning">{{ needsAttention.length }}</span></div>
      <article v-for="item in needsAttention" :key="item.observedId" class="interface-card attention">
        <div><h3>{{ item.managed?.displayName }}</h3><p>绑定网卡未找到或身份不一致。为避免误绑，系统不会自动切换接口。</p></div>
        <span class="warning">{{ item.bindingState }}</span>
      </article>
    </section>

    <section class="network-form">
      <div class="section-heading"><h2>LAN Bridge 与 DHCP 草稿</h2><span>M2</span></div>
      <p>该表单保存期望配置。安全应用、60 秒确认和回滚将在 ChangeSet 阶段启用。</p>
      <form @submit.prevent="saveNetwork">
        <div class="field-grid">
          <label>Bridge 名称<input v-model.trim="settings.lan.bridgeName" required maxlength="15" /></label>
          <label>LAN IPv4 CIDR<input v-model.trim="settings.lan.cidr" required placeholder="10.10.1.1/24" /></label>
          <label>DHCP 起始地址<input v-model.trim="settings.dhcp.rangeStart" :disabled="!settings.dhcp.enabled" required /></label>
          <label>DHCP 结束地址<input v-model.trim="settings.dhcp.rangeEnd" :disabled="!settings.dhcp.enabled" required /></label>
          <label>租约时长<input v-model.trim="settings.dhcp.lease" :disabled="!settings.dhcp.enabled" required /></label>
          <label>本地域名<input v-model.trim="settings.dhcp.domain" :disabled="!settings.dhcp.enabled" required /></label>
        </div>
        <label class="checkbox"><input v-model="settings.dhcp.enabled" type="checkbox" />启用 dnsmasq DHCP/DNS</label>
        <label class="checkbox"><input v-model="settings.forwarding.enabled" type="checkbox" />启用 IPv4 转发</label>
        <fieldset v-if="lanPortCandidates.length"><legend>Bridge 端口</legend><label v-for="item in lanPortCandidates" :key="item.managed!.id" class="checkbox"><input v-model="settings.lan.portInterfaceIds" type="checkbox" :value="item.managed!.id" />{{ item.managed!.displayName }}（{{ item.ifname }}）</label></fieldset>
        <div class="actions"><button type="submit" :disabled="submitting">保存网络草稿</button><button type="button" class="secondary" @click="previewPlan">校验并预览计划</button></div>
      </form>
      <div v-if="validation" class="plan-result">
        <h3>{{ validation.valid ? '计划预览' : '校验问题' }}</h3>
        <p v-for="diagnostic in validation.diagnostics" :key="diagnostic.code + diagnostic.path" :class="diagnostic.severity">{{ diagnostic.path }}：{{ diagnostic.message }}</p>
        <ol v-if="validation.valid"><li v-for="step in validation.steps" :key="step.id"><strong>{{ step.kind }}</strong> · {{ step.summary }} <small>风险：{{ step.risk }}</small></li></ol>
        <div v-if="validation.valid" class="actions">
          <button type="button" :disabled="submitting || frozenChangeSet !== null" @click="freezeChangeSet">{{ frozenChangeSet ? '已冻结' : '冻结 ChangeSet' }}</button>
        </div>
        <p v-if="frozenChangeSet" class="notice">ChangeSet {{ frozenChangeSet.id }} · {{ frozenChangeSet.state }}。未执行任何系统变更。</p>
      </div>
    </section>

    <dialog :open="selected !== null">
      <form @submit.prevent="manage">
        <div class="dialog-heading"><h2>添加接口</h2><button type="button" class="icon" @click="selected = null">×</button></div>
        <p>正在纳管 <strong>{{ selected?.ifname }}</strong>（{{ selected?.mac }}）。此操作只写入草稿。</p>
        <label>显示名称<input v-model.trim="form.displayName" required maxlength="80" /></label>
        <label>用途<select v-model="form.purpose"><option value="wan">WAN</option><option value="lan_bridge_port">LAN Bridge 端口</option><option value="unassigned">未分配</option></select></label>
        <label>IPv4 获取方式<select v-model="form.ipv4.method"><option value="dhcp">DHCP</option><option value="static">静态 IPv4</option><option value="none">不配置</option></select></label>
        <template v-if="form.ipv4.method === 'static'">
          <label>静态 IPv4 CIDR<input v-model.trim="form.ipv4.cidr" required placeholder="192.168.1.2/24" /></label>
          <label>默认网关<input v-model.trim="form.ipv4.gateway" required placeholder="192.168.1.1" /></label>
          <label>DNS 服务器（逗号分隔）<input v-model.trim="staticDNS" placeholder="1.1.1.1, 8.8.8.8" /></label>
        </template>
        <label>MTU<input v-model.number="form.mtu" type="number" min="576" max="9216" /></label>
        <label class="checkbox"><input v-model="form.defaultRoute" type="checkbox" :disabled="form.purpose !== 'wan'" />作为默认路由</label>
        <div class="actions"><button type="button" class="secondary" @click="selected = null">取消</button><button :disabled="submitting">{{ submitting ? '保存中…' : '保存草稿' }}</button></div>
      </form>
    </dialog>
  </main>
</template>
