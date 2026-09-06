<script setup lang="ts">
import type { InterfacePurpose, InterfaceView } from '../types'

defineProps<{
  managed: InterfaceView[]
  available: InterfaceView[]
  needsAttention: InterfaceView[]
}>()

defineEmits<{
  manage: [item: InterfaceView]
  unmanage: [item: InterfaceView]
}>()

function purposeLabel(value: InterfacePurpose): string {
  return { wan: 'WAN', lan_bridge_port: 'LAN Bridge 端口（兼容）', segment_port: '网段 / VLAN 端口', unassigned: '未分配' }[value]
}
</script>

<template>
  <section>
    <div class="section-heading"><h2>已纳管</h2><span>{{ managed.length }}</span></div>
    <p v-if="managed.length === 0" class="empty">尚未纳管任何接口。添加接口只保存草稿，不会立即改动网络。</p>
    <article v-for="item in managed" :key="item.observedId" class="interface-card">
      <div><h3>{{ item.managed?.displayName }}</h3><p>{{ item.ifname }} · {{ item.mac }}</p></div>
      <div class="chips"><span>{{ purposeLabel(item.managed!.purpose) }}</span><span>{{ item.managed?.ipv4.method }}</span></div>
      <button class="danger" @click="$emit('unmanage', item)">解除管理</button>
    </article>
  </section>

  <section>
    <div class="section-heading"><h2>可纳管接口</h2><span>{{ available.length }}</span></div>
    <article v-for="item in available" :key="item.observedId" class="interface-card">
      <div><h3>{{ item.ifname }}</h3><p>{{ item.mac }} · MTU {{ item.mtu }} · {{ item.flags.join(', ') || 'unknown' }}</p></div>
      <button @click="$emit('manage', item)">添加接口</button>
    </article>
  </section>

  <section v-if="needsAttention.length">
    <div class="section-heading"><h2>需要处理</h2><span class="warning">{{ needsAttention.length }}</span></div>
    <article v-for="item in needsAttention" :key="item.observedId" class="interface-card attention">
      <div><h3>{{ item.managed?.displayName }}</h3><p>绑定网卡未找到或身份不一致。为避免误绑，系统不会自动切换接口。</p></div>
      <span class="warning">{{ item.bindingState }}</span>
    </article>
  </section>
</template>
