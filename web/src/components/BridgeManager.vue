<script setup lang="ts">
import { reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NAlert, NButton, NCard, NModal, NTag } from 'naive-ui'

import { useNetworkStore } from '../stores/network'
import type { BridgeAdoptionRequest, BridgeCandidate } from '../types'
import { cloneModel } from '../utils/clone'

const network = useNetworkStore()
const { bridges, submitting } = storeToRefs(network)
const showEditor = ref(false)
const selected = ref<BridgeCandidate | null>(null)
const upstreamDNS = ref('')
const form = reactive<BridgeAdoptionRequest>({
  segmentId: '', name: '', kind: 'guest', ipv4Cidr: '',
  dhcp: { enabled: false, rangeStart: '', rangeEnd: '', lease: '12h', domain: '', upstreamDns: [] },
})

function openAdoption(candidate: BridgeCandidate): void {
  const suggested = cloneModel(candidate.suggestedSegment)
  selected.value = candidate
  Object.assign(form, {
    segmentId: suggested.id,
    name: suggested.name,
    kind: suggested.kind,
    ipv4Cidr: suggested.ipv4Cidr,
    dhcp: { ...suggested.dhcp, upstreamDns: [...(suggested.dhcp.upstreamDns ?? [])] },
  })
  upstreamDNS.value = form.dhcp.upstreamDns.join(', ')
  showEditor.value = true
}

async function adopt(): Promise<void> {
  if (!selected.value) return
  form.dhcp.upstreamDns = upstreamDNS.value.split(',').map((value) => value.trim()).filter(Boolean)
  try {
    await network.adoptBridge(selected.value.observed.ifname, cloneModel(form))
    showEditor.value = false
  } catch {
    // The application shell displays the server-side conflict or validation message.
  }
}
</script>

<template>
  <section class="bridge-section">
    <div class="section-heading">
      <div>
        <h2>现有网桥</h2>
        <p>读取 Linux 与 NetworkManager 现状；导入只生成草稿，应用 ChangeSet 后才会接管。</p>
      </div>
      <NButton secondary @click="network.load">重新检测</NButton>
    </div>
    <p v-if="bridges.length === 0" class="empty">未发现 Linux 网桥。</p>
    <div v-else class="bridge-grid">
      <NCard v-for="candidate in bridges" :key="candidate.observed.ifname" size="small">
        <template #header>
          <div class="card-title">
            <strong>{{ candidate.observed.ifname }}</strong>
            <NTag :type="candidate.ownership === 'routeforge' ? 'success' : 'warning'" size="small">
              {{ candidate.ownership === 'routeforge' ? 'RouteForge 管理' : candidate.ownership === 'pending_takeover' ? '等待 ChangeSet' : '外部配置' }}
            </NTag>
          </div>
        </template>
        <dl>
          <div><dt>地址</dt><dd>{{ candidate.observed.addresses.join('、') || '无' }}</dd></div>
          <div><dt>物理端口</dt><dd>{{ candidate.observed.ports.map((port) => port.ifname).join('、') || '无' }}</dd></div>
          <div><dt>连接配置</dt><dd>{{ candidate.observed.connections.map((item) => item.id).join('、') || '无' }}</dd></div>
        </dl>
        <NAlert v-for="conflict in candidate.conflicts" :key="`${conflict.code}:${conflict.resource}`" :type="conflict.severity" :show-icon="false" class="conflict">
          {{ conflict.message }}<span v-if="conflict.resource">（{{ conflict.resource }}）</span>
        </NAlert>
        <div class="actions">
          <NButton v-if="candidate.ownership === 'external'" type="primary" size="small" :disabled="!candidate.adoptable" @click="openAdoption(candidate)">导入配置</NButton>
        </div>
      </NCard>
    </div>
  </section>

  <NModal v-model:show="showEditor">
    <NCard class="bridge-editor" :title="`导入 ${selected?.observed.ifname ?? ''}`" role="dialog" :aria-label="`导入 ${selected?.observed.ifname ?? ''}`" closable @close="showEditor = false">
      <form class="segment-form" @submit.prevent="adopt">
        <NAlert type="warning" :show-icon="false">
          将反向创建网段与物理端口对象。原 NetworkManager 配置会在应用前快照，并可随 ChangeSet 回滚。
        </NAlert>
        <div class="field-grid">
          <label>网段标识<input v-model.trim="form.segmentId" required pattern="[a-z0-9][a-z0-9-]{0,31}" :disabled="Boolean(selected?.configuredSegmentId)" /></label>
          <label>显示名称<input v-model.trim="form.name" required maxlength="64" /></label>
          <label>类型<select v-model="form.kind" :disabled="form.segmentId === 'lan'"><option value="lan">LAN</option><option value="guest">Guest</option></select></label>
          <label>LAN IPv4/CIDR<input v-model.trim="form.ipv4Cidr" required placeholder="10.10.1.1/24" /></label>
          <label>本地域<input v-model.trim="form.dhcp.domain" required /></label>
          <label>租期<input v-model.trim="form.dhcp.lease" required placeholder="12h" /></label>
        </div>
        <label class="checkbox"><input v-model="form.dhcp.enabled" type="checkbox" />启用 DHCP/DNS</label>
        <div v-if="form.dhcp.enabled" class="field-grid">
          <label>地址池起点<input v-model.trim="form.dhcp.rangeStart" required /></label>
          <label>地址池终点<input v-model.trim="form.dhcp.rangeEnd" required /></label>
          <label>上游 DNS<input v-model="upstreamDNS" placeholder="1.1.1.1, 8.8.8.8" /></label>
        </div>
        <p class="ownership-note">导入端口：{{ selected?.observed.ports.map((port) => port.ifname).join('、') || '无' }}</p>
        <div class="actions"><NButton @click="showEditor = false">取消</NButton><NButton attr-type="submit" type="primary" :loading="submitting">保存导入草稿</NButton></div>
      </form>
    </NCard>
  </NModal>
</template>

<style scoped>
.bridge-section { margin-bottom: 24px; }
.bridge-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr)); gap: 12px; }
.card-title { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
dl { display: grid; gap: 8px; margin: 0 0 12px; }
dl div { display: grid; grid-template-columns: 88px minmax(0, 1fr); gap: 8px; }
dt { color: var(--rf-text-muted); }
dd { margin: 0; overflow-wrap: anywhere; }
.conflict { margin-top: 8px; }
.bridge-editor { width: min(760px, calc(100vw - 32px)); }
</style>
