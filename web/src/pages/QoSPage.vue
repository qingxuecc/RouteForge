<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NAlert, NButton, NCard, NModal, NTag } from 'naive-ui'

import { useUplinkStore } from '../features/uplinks/store'
import type { QoSClass, QoSPolicy } from '../features/uplinks/types'
import { cloneModel } from '../utils/clone'

const store = useUplinkStore()
const { uplinks, qos, error } = storeToRefs(store)
const visible = ref(false)
const creating = ref(false)
const form = reactive<QoSPolicy>({ id: '', name: '', uplinkId: '', uploadKbit: 100000, downloadKbit: 500000, diffserv: 'diffserv4', rttMillis: 100, linkOverhead: 0, nat: true, ackFilter: false, classification: [], enabled: true })

function open(item?: QoSPolicy): void {
  Object.assign(form, item ? cloneModel(item) : { id: '', name: '', uplinkId: uplinks.value[0]?.id ?? '', uploadKbit: 100000, downloadKbit: 500000, diffserv: 'diffserv4', rttMillis: 100, linkOverhead: 0, nat: true, ackFilter: false, classification: [], enabled: true })
  creating.value = !item
  visible.value = true
}
function addClass(): void { form.classification.push({ id: `class-${form.classification.length + 1}`, name: '新分类' }) }
function removeClass(index: number): void { form.classification.splice(index, 1) }
async function save(): Promise<void> { await store.saveQoS(cloneModel(form), creating.value); visible.value = false }
async function remove(item: QoSPolicy): Promise<void> { if (confirm(`删除 QoS 策略“${item.name}”？`)) await store.removeQoS(item.id) }
onMounted(() => store.load())
</script>

<template>
  <section><div class="section-heading"><div><h2>QoS / CAKE</h2><p>每个 WAN 独立整形；已有非 RouteForge qdisc 时应用会安全阻断。</p></div><NButton type="primary" :disabled="!uplinks.length" @click="open()">新增 QoS 策略</NButton></div>
    <NAlert v-if="error" type="error" :title="error" />
    <div class="segment-grid"><NCard v-for="item in qos" :key="item.id" size="small"><template #header><div class="card-title"><strong>{{ item.name }}</strong><NTag :type="item.enabled ? 'success' : 'default'">{{ item.diffserv }}</NTag></div></template><dl><div><dt>WAN</dt><dd>{{ item.uplinkId }}</dd></div><div><dt>上行</dt><dd>{{ item.uploadKbit }} kbit/s</dd></div><div><dt>下行</dt><dd>{{ item.downloadKbit }} kbit/s</dd></div><div><dt>RTT / 开销</dt><dd>{{ item.rttMillis }} ms / {{ item.linkOverhead }}</dd></div></dl><p>{{ item.classification.length }} 条 DSCP / 网段 / 主机分类</p><div class="actions"><NButton size="small" @click="open(item)">编辑</NButton><NButton size="small" type="error" ghost @click="remove(item)">删除</NButton></div></NCard></div>
    <p v-if="!qos.length" class="empty">尚未配置 QoS 策略。</p>
  </section>
  <NModal v-model:show="visible"><NCard class="segment-editor" title="CAKE 策略" closable @close="visible = false"><form class="segment-form" @submit.prevent="save"><div class="field-grid"><label>标识<input v-model.trim="form.id" required :disabled="!creating" pattern="[a-z0-9][a-z0-9-]{0,31}" /></label><label>名称<input v-model.trim="form.name" required /></label><label>WAN<select v-model="form.uplinkId" required><option v-for="item in uplinks" :key="item.id" :value="item.id">{{ item.name }}</option></select></label><label>Diffserv<select v-model="form.diffserv"><option value="besteffort">Best effort</option><option value="diffserv3">Diffserv 3</option><option value="diffserv4">Diffserv 4</option><option value="diffserv8">Diffserv 8</option></select></label><label>上行 kbit/s<input v-model.number="form.uploadKbit" type="number" min="64" max="10000000" /></label><label>下行 kbit/s<input v-model.number="form.downloadKbit" type="number" min="64" max="10000000" /></label><label>RTT ms<input v-model.number="form.rttMillis" type="number" min="1" max="1000" /></label><label>链路开销<input v-model.number="form.linkOverhead" type="number" min="-64" max="256" /></label></div><div class="chips"><label class="checkbox"><input v-model="form.nat" type="checkbox" />NAT 感知</label><label class="checkbox"><input v-model="form.ackFilter" type="checkbox" />ACK filter</label><label class="checkbox"><input v-model="form.enabled" type="checkbox" />启用</label></div><fieldset><legend>流量分类</legend><div v-for="(item, index) in form.classification" :key="index" class="qos-class-row"><label>标识<input v-model.trim="item.id" required /></label><label>名称<input v-model.trim="item.name" required /></label><label>DSCP<input v-model.trim="item.dscp" placeholder="EF" /></label><label>网段 ID<input v-model.trim="item.segmentId" /></label><label>主机 CIDR<input v-model.trim="item.hostCidr" placeholder="192.0.2.10/32" /></label><NButton type="error" ghost @click="removeClass(index)">移除</NButton></div><NButton dashed @click="addClass">添加分类</NButton></fieldset><div class="actions"><NButton @click="visible = false">取消</NButton><NButton attr-type="submit" type="primary">保存草稿</NButton></div></form></NCard></NModal>
</template>
