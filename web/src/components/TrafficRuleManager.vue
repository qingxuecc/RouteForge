<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { NTag } from 'naive-ui'

import type { TrafficRule, TrafficRuleAction, TrafficRuleRequest, ZoneID } from '../types'

const props = defineProps<{ items: TrafficRule[]; submitting: boolean }>()
const emit = defineEmits<{
  save: [id: string | null, request: TrafficRuleRequest]
  remove: [item: TrafficRule]
}>()

const editingID = ref<string | null>(null)
const form = reactive<TrafficRuleRequest>(emptyRequest())
const portsEnabled = computed(() => form.protocol === 'tcp' || form.protocol === 'udp')
const zones: { value: ZoneID; label: string }[] = [
  { value: 'lan', label: 'LAN' }, { value: 'guest', label: 'Guest' }, { value: 'docker', label: 'Docker' },
  { value: 'wan', label: 'WAN' }, { value: 'vpn', label: 'VPN' },
]

function emptyRequest(): TrafficRuleRequest {
  return {
    name: '', enabled: true, priority: 100, family: 'any', protocol: 'tcp', sourceZone: 'lan', sourceCidr: '', sourcePort: 0,
    destinationZone: 'device', destinationCidr: '', destinationPort: 0, action: 'accept',
  }
}

function edit(item: TrafficRule): void {
  editingID.value = item.id
  Object.assign(form, item)
}

function reset(): void {
  editingID.value = null
  Object.assign(form, emptyRequest())
}

function submit(): void {
  const request = { ...form }
  if (!portsEnabled.value) request.sourcePort = request.destinationPort = 0
  emit('save', editingID.value, request)
}

function zoneLabel(value: string): string {
  return value === 'device' ? '本机' : zones.find((zone) => zone.value === value)?.label ?? value
}

function actionType(action: TrafficRuleAction): 'success' | 'error' | 'warning' {
  return action === 'accept' ? 'success' : action === 'drop' ? 'error' : 'warning'
}

function actionLabel(action: TrafficRuleAction): string {
  return action === 'accept' ? '接受' : action === 'drop' ? '丢弃' : '拒绝'
}

defineExpose({ reset })
</script>

<template>
  <section class="firewall-section">
    <div class="section-heading"><h2>通信规则</h2><span>按优先级从小到大匹配</span></div>
    <p>控制区域之间或访问路由器本机的流量。来源与目标方向不同会被视为不同规则。</p>

    <div class="rule-table-wrap" role="region" aria-label="通信规则列表" tabindex="0">
      <table class="rule-table">
        <thead><tr><th>状态</th><th>名称</th><th>来源</th><th>目标</th><th>协议</th><th>动作</th><th><span class="sr-only">操作</span></th></tr></thead>
        <tbody>
          <tr v-for="item in props.items" :key="item.id" :class="{ disabled: !item.enabled }">
            <td><NTag :type="item.enabled ? 'success' : 'default'" size="small">{{ item.enabled ? '启用' : '停用' }}</NTag></td>
            <td><strong>{{ item.name }}</strong><small>优先级 {{ item.priority }}</small></td>
            <td>{{ zoneLabel(item.sourceZone) }}<small>{{ item.sourceCidr || '任意地址' }}{{ item.sourcePort ? ` · 端口 ${item.sourcePort}` : '' }}</small></td>
            <td>{{ zoneLabel(item.destinationZone) }}<small>{{ item.destinationCidr || '任意地址' }}{{ item.destinationPort ? ` · 端口 ${item.destinationPort}` : '' }}</small></td>
            <td>{{ item.family }} / {{ item.protocol }}</td>
            <td><NTag :type="actionType(item.action)" size="small">{{ actionLabel(item.action) }}</NTag></td>
            <td><div class="actions"><button type="button" class="secondary" @click="edit(item)">编辑</button><button type="button" class="danger" @click="$emit('remove', item)">删除</button></div></td>
          </tr>
          <tr v-if="props.items.length === 0"><td colspan="7" class="empty-cell">尚未配置自定义通信规则，将使用系统默认区域策略。</td></tr>
        </tbody>
      </table>
    </div>

    <form class="traffic-rule-form" @submit.prevent="submit">
      <div class="form-heading"><div><h3>{{ editingID ? '编辑通信规则' : '添加通信规则' }}</h3><p>保存到草稿后，需要创建并应用 ChangeSet 才会生效。</p></div><label class="checkbox"><input v-model="form.enabled" type="checkbox" />启用规则</label></div>
      <div class="field-grid">
        <label>名称<input v-model.trim="form.name" required maxlength="80" placeholder="允许访客使用 DNS" /></label>
        <label>优先级<input v-model.number="form.priority" type="number" required min="1" max="9999" /><small>数值越小越先匹配</small></label>
        <label>地址族<select v-model="form.family"><option value="any">IPv4 + IPv6</option><option value="ipv4">仅 IPv4</option><option value="ipv6">仅 IPv6</option></select></label>
        <label>协议<select v-model="form.protocol"><option value="any">任意</option><option value="tcp">TCP</option><option value="udp">UDP</option><option value="icmp">ICMP / ICMPv6</option></select></label>
        <label>来源区域<select v-model="form.sourceZone"><option v-for="zone in zones" :key="zone.value" :value="zone.value">{{ zone.label }}</option></select></label>
        <label>来源地址<input v-model.trim="form.sourceCidr" placeholder="任意，或 192.0.2.0/24" /></label>
        <label>来源端口<input v-model.number="form.sourcePort" type="number" min="0" max="65535" :disabled="!portsEnabled" placeholder="任意" /></label>
        <label>目标区域<select v-model="form.destinationZone"><option value="device">本机（路由器）</option><option v-for="zone in zones" :key="zone.value" :value="zone.value">{{ zone.label }}</option></select></label>
        <label>目标地址<input v-model.trim="form.destinationCidr" placeholder="任意，或 10.10.1.50/32" /></label>
        <label>目标端口<input v-model.number="form.destinationPort" type="number" min="0" max="65535" :disabled="!portsEnabled" placeholder="任意" /></label>
        <label>动作<select v-model="form.action"><option value="accept">接受</option><option value="drop">丢弃</option><option value="reject">拒绝并回应</option></select></label>
      </div>
      <p v-if="form.sourceZone === 'wan' && form.action === 'accept'" class="warning">该规则会允许来自 WAN 的新连接，请尽量限制来源地址和目标端口。</p>
      <div class="actions"><button :disabled="submitting">{{ editingID ? '更新草稿' : '添加到草稿' }}</button><button v-if="editingID" type="button" class="secondary" @click="reset">取消编辑</button></div>
    </form>
  </section>
</template>
