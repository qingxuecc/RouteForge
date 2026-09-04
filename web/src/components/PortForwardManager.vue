<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type { InterfaceView, PortForward, PortForwardRequest } from '../types'

const props = defineProps<{
  items: PortForward[]
  interfaces: InterfaceView[]
  submitting: boolean
}>()

const emit = defineEmits<{
  save: [id: string | null, request: PortForwardRequest]
  remove: [item: PortForward]
}>()

const editingID = ref<string | null>(null)
const form = reactive<PortForwardRequest>(emptyRequest())
const wanInterfaces = computed(() => props.interfaces.filter((item) => item.managed?.purpose === 'wan'))

watch(wanInterfaces, (items) => {
  if (!form.wanInterfaceId && items[0]?.managed) form.wanInterfaceId = items[0].managed.id
}, { immediate: true })

function emptyRequest(): PortForwardRequest {
  return { name: '', wanInterfaceId: '', protocol: 'tcp', externalPort: 8080, targetZone: 'lan', targetIp: '', targetPort: 80 }
}

function edit(item: PortForward): void {
  editingID.value = item.id
  Object.assign(form, {
    name: item.name, wanInterfaceId: item.wanInterfaceId, protocol: item.protocol, externalPort: item.externalPort,
    targetZone: item.targetZone, targetIp: item.targetIp, targetPort: item.targetPort,
  })
}

function reset(): void {
  editingID.value = null
  Object.assign(form, emptyRequest())
  if (wanInterfaces.value[0]?.managed) form.wanInterfaceId = wanInterfaces.value[0].managed.id
}

function submit(): void {
  emit('save', editingID.value, { ...form })
}

defineExpose({ reset })
</script>

<template>
  <section>
    <div class="section-heading"><h2>显式端口转发</h2><span>M4.3 · WAN 入站唯一例外</span></div>
    <p>保存只修改草稿。校验、应用、确认和超时回滚继续由 ChangeSet 管理；Docker 目标端口必须已由 Docker 发布。</p>

    <article v-for="item in items" :key="item.id" class="port-forward-row">
      <div>
        <strong>{{ item.name }}</strong>
        <p>WAN {{ item.protocol }}/{{ item.externalPort }} → {{ item.targetZone }} {{ item.targetIp }}:{{ item.targetPort }}</p>
      </div>
      <div class="actions">
        <button type="button" class="secondary" @click="edit(item)">编辑</button>
        <button type="button" class="danger" @click="$emit('remove', item)">删除</button>
      </div>
    </article>
    <p v-if="items.length === 0" class="empty">尚未配置 WAN 端口转发，WAN→LAN/Docker 保持默认拒绝。</p>

    <form class="port-forward-form" @submit.prevent="submit">
      <div class="field-grid">
        <label>名称<input v-model.trim="form.name" required maxlength="80" placeholder="Public HTTPS" /></label>
        <label>WAN 接口
          <select v-model="form.wanInterfaceId" required>
            <option disabled value="">选择 WAN</option>
            <option v-for="item in wanInterfaces" :key="item.managed!.id" :value="item.managed!.id">{{ item.managed!.displayName }}（{{ item.ifname }}）</option>
          </select>
        </label>
        <label>协议<select v-model="form.protocol"><option value="tcp">TCP</option><option value="udp">UDP</option></select></label>
        <label>WAN 端口<input v-model.number="form.externalPort" type="number" required min="1" max="65535" /></label>
        <label>目标 Zone<select v-model="form.targetZone"><option value="lan">LAN</option><option value="docker">Docker</option></select></label>
        <label>目标 IPv4<input v-model.trim="form.targetIp" required placeholder="10.10.1.50" /></label>
        <label>目标端口<input v-model.number="form.targetPort" type="number" required min="1" max="65535" /></label>
      </div>
      <p class="warning">创建 PortForward 会开放 WAN 入站，冻结 ChangeSet 时必须显式确认风险。</p>
      <div class="actions">
        <button :disabled="submitting || wanInterfaces.length === 0">{{ editingID ? '更新草稿' : '添加到草稿' }}</button>
        <button v-if="editingID" type="button" class="secondary" @click="reset">取消编辑</button>
      </div>
    </form>
  </section>
</template>
