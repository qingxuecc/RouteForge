<script setup lang="ts">
import { NButton, NCard, NModal } from 'naive-ui'

import type { InterfaceView, ManageRequest } from '../types'

const selected = defineModel<InterfaceView | null>('selected', { required: true })
const staticDNS = defineModel<string>('staticDNS', { required: true })

defineProps<{ form: ManageRequest; submitting: boolean }>()
defineEmits<{ submit: [] }>()

function close(): void {
  selected.value = null
}
</script>

<template>
  <NModal :show="selected !== null" @update:show="(show) => { if (!show) close() }">
    <NCard class="manage-interface-dialog" title="添加接口" role="dialog" aria-label="添加接口" aria-modal="true" closable @close="close">
      <form @submit.prevent="$emit('submit')">
        <p>正在纳管 <strong>{{ selected?.ifname }}</strong>（{{ selected?.mac }}）。此操作只写入草稿。</p>
        <label>显示名称<input v-model.trim="form.displayName" required maxlength="80" /></label>
        <label>用途<select v-model="form.purpose"><option value="wan">WAN</option><option value="segment_port">网段 / VLAN 端口</option><option value="unassigned">未分配</option></select></label>
        <label>IPv4 获取方式<select v-model="form.ipv4.method"><option value="dhcp">DHCP</option><option value="static">静态 IPv4</option><option value="none">不配置</option></select></label>
        <template v-if="form.ipv4.method === 'static'">
          <label>静态 IPv4 CIDR<input v-model.trim="form.ipv4.cidr" required placeholder="192.168.1.2/24" /></label>
          <label>默认网关<input v-model.trim="form.ipv4.gateway" required placeholder="192.168.1.1" /></label>
          <label>DNS 服务器（逗号分隔）<input v-model.trim="staticDNS" placeholder="1.1.1.1, 8.8.8.8" /></label>
        </template>
        <label>MTU<input v-model.number="form.mtu" type="number" min="576" max="9216" /></label>
        <label class="checkbox"><input v-model="form.defaultRoute" type="checkbox" :disabled="form.purpose !== 'wan'" />作为默认路由</label>
        <div class="actions">
          <NButton @click="close">取消</NButton>
          <NButton attr-type="submit" type="primary" :loading="submitting">保存草稿</NButton>
        </div>
      </form>
    </NCard>
  </NModal>
</template>
