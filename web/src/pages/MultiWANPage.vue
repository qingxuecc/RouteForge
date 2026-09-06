<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NAlert, NButton, NCard, NModal, NTag } from 'naive-ui'

import { useUplinkStore } from '../features/uplinks/store'
import type { RoutingPolicy, WANGroup } from '../features/uplinks/types'
import { cloneModel } from '../utils/clone'

const store = useUplinkStore()
const { uplinks, groups, policies, error } = storeToRefs(store)
const groupVisible = ref(false); const groupCreating = ref(false)
const policyVisible = ref(false); const policyCreating = ref(false); const targetType = ref<'group' | 'uplink'>('group')
const groupForm = reactive<WANGroup>({ id: '', name: '', mode: 'failover', members: [] })
const policyForm = reactive<RoutingPolicy>({ id: '', name: '', priority: 100, sourceCidr: '', destinationCidr: '', protocol: 'any', wanGroupId: '', enabled: true })

function openGroup(item?: WANGroup): void { Object.assign(groupForm, item ? cloneModel(item) : { id: '', name: '', mode: 'failover', members: uplinks.value.map((uplink, index) => ({ uplinkId: uplink.id, priority: index + 1, weight: 1 })) }); groupCreating.value = !item; groupVisible.value = true }
function openPolicy(item?: RoutingPolicy): void { Object.assign(policyForm, item ? cloneModel(item) : { id: '', name: '', priority: 100 + policies.value.length, sourceCidr: '', destinationCidr: '', protocol: 'any', wanGroupId: groups.value[0]?.id ?? '', uplinkId: '', enabled: true }); targetType.value = policyForm.wanGroupId ? 'group' : 'uplink'; policyCreating.value = !item; policyVisible.value = true }
function member(id: string) { return groupForm.members.find((item) => item.uplinkId === id) }
function uplinkName(id: string): string { return uplinks.value.find((item) => item.id === id)?.name ?? id }
function toggleMember(id: string, checked: boolean): void { groupForm.members = checked ? [...groupForm.members, { uplinkId: id, priority: groupForm.members.length + 1, weight: 1 }] : groupForm.members.filter((item) => item.uplinkId !== id) }
async function saveGroup(): Promise<void> { await store.saveGroup(cloneModel(groupForm), groupCreating.value); groupVisible.value = false }
async function savePolicy(): Promise<void> { if (targetType.value === 'group') policyForm.uplinkId = ''; else policyForm.wanGroupId = ''; await store.savePolicy(cloneModel(policyForm), policyCreating.value); policyVisible.value = false }
onMounted(() => store.load())
</script>

<template>
  <NAlert v-if="error" type="error" :title="error" />
  <section><div class="section-heading"><div><h2>WAN 组</h2><p>主备模式按优先级选路；加权模式只影响新连接，conntrack mark 保持会话出口。</p></div><NButton type="primary" @click="openGroup()">新增 WAN 组</NButton></div>
    <div class="segment-grid"><NCard v-for="item in groups" :key="item.id" size="small"><template #header><div class="card-title"><strong>{{ item.name }}</strong><NTag>{{ item.mode === 'failover' ? '主备' : '加权' }}</NTag></div></template><div class="chips"><span v-for="entry in item.members" :key="entry.uplinkId">{{ entry.uplinkId }} · P{{ entry.priority }} · W{{ entry.weight }}</span></div><div class="actions"><NButton size="small" @click="openGroup(item)">编辑</NButton><NButton size="small" type="error" ghost @click="store.removeGroup(item.id)">删除</NButton></div></NCard></div>
  </section>
  <section><div class="section-heading"><div><h2>策略路由</h2><p>策略按唯一优先级匹配来源、目标、协议与端口。</p></div><NButton type="primary" :disabled="!groups.length && !uplinks.length" @click="openPolicy()">新增策略</NButton></div>
    <NCard v-for="item in policies" :key="item.id" size="small" class="settings-card"><div class="card-title"><strong>{{ item.priority }} · {{ item.name }}</strong><NTag :type="item.enabled ? 'success' : 'default'">{{ item.protocol }}</NTag></div><p>{{ item.sourceCidr || '任意来源' }} → {{ item.destinationCidr || '任意目标' }}，出口 {{ item.wanGroupId || item.uplinkId }}</p><div class="actions"><NButton size="small" @click="openPolicy(item)">编辑</NButton><NButton size="small" type="error" ghost @click="store.removePolicy(item.id)">删除</NButton></div></NCard>
  </section>

  <NModal v-model:show="groupVisible"><NCard class="segment-editor" title="WAN 组" closable @close="groupVisible = false"><form class="segment-form" @submit.prevent="saveGroup"><div class="field-grid"><label>标识<input v-model.trim="groupForm.id" required :disabled="!groupCreating" /></label><label>名称<input v-model.trim="groupForm.name" required /></label><label>模式<select v-model="groupForm.mode"><option value="failover">主备</option><option value="weighted">加权</option></select></label></div><fieldset><legend>成员</legend><div class="member-selector"><label v-for="uplink in uplinks" :key="uplink.id" class="checkbox"><input type="checkbox" :checked="!!member(uplink.id)" @change="toggleMember(uplink.id, ($event.target as HTMLInputElement).checked)" />{{ uplink.name }}</label></div><div v-for="entry in groupForm.members" :key="entry.uplinkId" class="member-row"><strong>{{ uplinkName(entry.uplinkId) }}</strong><label>优先级<input v-model.number="entry.priority" type="number" min="1" max="255" /></label><label>权重<input v-model.number="entry.weight" type="number" min="1" max="100" /></label></div></fieldset><div class="actions"><NButton @click="groupVisible = false">取消</NButton><NButton attr-type="submit" type="primary">保存</NButton></div></form></NCard></NModal>
  <NModal v-model:show="policyVisible"><NCard class="segment-editor" title="策略路由" closable @close="policyVisible = false"><form class="segment-form" @submit.prevent="savePolicy"><div class="field-grid"><label>标识<input v-model.trim="policyForm.id" required :disabled="!policyCreating" /></label><label>名称<input v-model.trim="policyForm.name" required /></label><label>优先级<input v-model.number="policyForm.priority" type="number" min="1" max="32765" /></label><label>来源 CIDR<input v-model.trim="policyForm.sourceCidr" placeholder="留空为任意" /></label><label>目标 CIDR<input v-model.trim="policyForm.destinationCidr" placeholder="留空为任意" /></label><label>协议<select v-model="policyForm.protocol"><option value="any">任意</option><option value="tcp">TCP</option><option value="udp">UDP</option><option value="icmp">ICMP</option></select></label><label>出口类型<select v-model="targetType"><option value="group">WAN 组</option><option value="uplink">单一 WAN</option></select></label><label v-if="targetType === 'group'">WAN 组<select v-model="policyForm.wanGroupId" required><option v-for="item in groups" :key="item.id" :value="item.id">{{ item.name }}</option></select></label><label v-else>WAN<select v-model="policyForm.uplinkId" required><option v-for="item in uplinks" :key="item.id" :value="item.id">{{ item.name }}</option></select></label></div><label class="checkbox"><input v-model="policyForm.enabled" type="checkbox" />启用策略</label><div class="actions"><NButton @click="policyVisible = false">取消</NButton><NButton attr-type="submit" type="primary">保存</NButton></div></form></NCard></NModal>
</template>
