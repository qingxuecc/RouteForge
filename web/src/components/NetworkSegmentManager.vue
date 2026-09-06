<script setup lang="ts">
import { reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NButton, NCard, NModal, NTag } from 'naive-ui'

import { useNetworkStore } from '../stores/network'
import type { NetworkSegment, SegmentAttachment } from '../types'
import { cloneModel } from '../utils/clone'

const network = useNetworkStore()
const { segments, lanPortCandidates, submitting } = storeToRefs(network)
const showEditor = ref(false)
const creating = ref(false)

const emptySegment = (): NetworkSegment => ({
  id: '', name: '', kind: 'guest', bridgeName: 'br-guest', ipv4Cidr: '10.20.0.1/24',
  dhcp: { enabled: true, rangeStart: '10.20.0.100', rangeEnd: '10.20.0.200', lease: '4h', domain: 'guest', upstreamDns: [] },
  attachments: [],
})
const form = reactive<NetworkSegment>(emptySegment())
const upstreamDNS = ref('')

function edit(segment?: NetworkSegment): void {
  const source = segment ? cloneModel(segment) : emptySegment()
  Object.assign(form, source)
  form.dhcp = { ...source.dhcp }
  form.attachments = source.attachments.map((item) => ({ ...item }))
  upstreamDNS.value = source.dhcp.upstreamDns.join(', ')
  creating.value = !segment
  showEditor.value = true
}

function addAttachment(): void {
  const first = lanPortCandidates.value[0]?.managed?.id ?? ''
  form.attachments.push({ interfaceId: first, mode: 'access' })
}

function changeMode(attachment: SegmentAttachment): void {
  if (attachment.mode === 'tagged') attachment.vlanId = attachment.vlanId || 1
  else delete attachment.vlanId
}

async function save(): Promise<void> {
  form.dhcp.upstreamDns = upstreamDNS.value.split(',').map((value) => value.trim()).filter(Boolean)
  try {
    await network.saveSegment(cloneModel(form), creating.value)
    showEditor.value = false
  } catch {
    // The store displays the server validation message in the application shell.
  }
}
</script>

<template>
  <section class="segment-section">
    <div class="section-heading">
      <div><h2>网络网段</h2><p>LAN 与有线 Guest 共用同一模型；保存只修改草稿。</p></div>
      <NButton type="primary" @click="edit()">新增网段</NButton>
    </div>
    <div class="segment-grid">
      <NCard v-for="segment in segments" :key="segment.id" class="segment-card" size="small">
        <template #header><div class="card-title"><strong>{{ segment.name }}</strong><NTag :type="segment.kind === 'guest' ? 'warning' : 'success'" size="small">{{ segment.kind.toUpperCase() }}</NTag></div></template>
        <dl>
          <div><dt>网桥</dt><dd>{{ segment.bridgeName }}</dd></div>
          <div><dt>IPv4</dt><dd>{{ segment.ipv4Cidr }}</dd></div>
          <div><dt>DHCP</dt><dd>{{ segment.dhcp.enabled ? `${segment.dhcp.rangeStart} – ${segment.dhcp.rangeEnd}` : '关闭' }}</dd></div>
          <div><dt>端口</dt><dd>{{ segment.attachments.length }}</dd></div>
        </dl>
        <div class="actions"><NButton size="small" @click="edit(segment)">编辑</NButton><NButton v-if="segment.id !== 'lan'" size="small" type="error" ghost @click="network.removeSegment(segment)">删除</NButton></div>
      </NCard>
    </div>
  </section>

  <NModal v-model:show="showEditor">
    <NCard class="segment-editor" :title="creating ? '新增网络网段' : `编辑 ${form.name}`" closable @close="showEditor = false">
      <form class="segment-form" @submit.prevent="save">
        <div class="field-grid">
          <label>标识<input v-model.trim="form.id" required pattern="[a-z0-9][a-z0-9-]{0,31}" :disabled="!creating" placeholder="guest" /></label>
          <label>名称<input v-model.trim="form.name" required maxlength="64" placeholder="访客网络" /></label>
          <label>类型<select v-model="form.kind" :disabled="form.id === 'lan'"><option value="lan">LAN</option><option value="guest">Guest</option></select></label>
          <label>Linux 网桥<input v-model.trim="form.bridgeName" required maxlength="15" placeholder="br-guest" /></label>
          <label>路由器 IPv4/CIDR<input v-model.trim="form.ipv4Cidr" required placeholder="10.20.0.1/24" /></label>
          <label>本地域<input v-model.trim="form.dhcp.domain" required placeholder="guest" /></label>
        </div>
        <label class="checkbox"><input v-model="form.dhcp.enabled" type="checkbox" />启用独立 DHCP scope</label>
        <div v-if="form.dhcp.enabled" class="field-grid">
          <label>地址池起点<input v-model.trim="form.dhcp.rangeStart" required /></label>
          <label>地址池终点<input v-model.trim="form.dhcp.rangeEnd" required /></label>
          <label>租期<input v-model.trim="form.dhcp.lease" required placeholder="4h" /></label>
          <label>上游 DNS<input v-model="upstreamDNS" placeholder="1.1.1.1, 8.8.8.8" /></label>
        </div>
        <div class="attachment-heading"><h3>端口与 VLAN</h3><NButton size="small" :disabled="lanPortCandidates.length === 0" @click="addAttachment">添加</NButton></div>
        <p v-if="lanPortCandidates.length === 0" class="empty">请先在接口管理中将物理口设为“网段 / VLAN 端口”。</p>
        <div v-for="(attachment, index) in form.attachments" :key="index" class="attachment-row">
          <select v-model="attachment.interfaceId" aria-label="物理接口" required><option v-for="item in lanPortCandidates" :key="item.managed!.id" :value="item.managed!.id">{{ item.managed!.displayName }} · {{ item.ifname }}</option></select>
          <select v-model="attachment.mode" aria-label="连接模式" @change="changeMode(attachment)"><option value="access">Access</option><option value="tagged">Tagged VLAN</option></select>
          <input v-if="attachment.mode === 'tagged'" v-model.number="attachment.vlanId" aria-label="VLAN ID" type="number" min="1" max="4094" required />
          <NButton size="small" type="error" quaternary @click="form.attachments.splice(index, 1)">移除</NButton>
        </div>
        <p class="ownership-note">Guest 默认只能访问 WAN；到 LAN、Docker 与 VPN 的新连接会被拒绝，路由器仅开放 DHCP、DNS 和必要 ICMP。</p>
        <div class="actions"><NButton @click="showEditor = false">取消</NButton><NButton attr-type="submit" type="primary" :loading="submitting">保存草稿</NButton></div>
      </form>
    </NCard>
  </NModal>
</template>
