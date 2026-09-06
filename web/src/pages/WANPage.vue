<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NAlert, NButton, NCard, NModal, NTag } from 'naive-ui'

import { useUplinkStore } from '../features/uplinks/store'
import type { Uplink, UplinkRequest } from '../features/uplinks/types'
import { useNetworkStore } from '../stores/network'
import { cloneModel } from '../utils/clone'

const network = useNetworkStore()
const uplinkStore = useUplinkStore()
const { uplinks, loading, error } = storeToRefs(uplinkStore)
const visible = ref(false)
const creating = ref(false)
const dnsText = ref('')
const form = reactive<UplinkRequest>({ id: '', name: '', type: 'pppoe', interfaceId: '', username: '', password: '', usePeerDns: true, dns: [], mtu: 1492, mru: 1492, enabled: true, healthTarget: '1.1.1.1' })
const wanInterfaces = computed(() => network.managed.filter((item) => item.managed?.purpose === 'wan'))

function open(item?: Uplink): void {
  const source: UplinkRequest = item ? { ...cloneModel(item), password: '' } : { id: '', name: '', type: 'pppoe', interfaceId: wanInterfaces.value[0]?.managed?.id ?? '', username: '', password: '', usePeerDns: true, dns: [], mtu: 1492, mru: 1492, enabled: true, healthTarget: '1.1.1.1' }
  Object.assign(form, source); dnsText.value = source.dns?.join(', ') ?? ''; creating.value = !item; visible.value = true
}

async function save(): Promise<void> { form.dns = dnsText.value.split(',').map((item) => item.trim()).filter(Boolean); await uplinkStore.saveUplink(cloneModel(form), creating.value); visible.value = false }
async function remove(item: Uplink): Promise<void> { if (confirm(`删除 WAN“${item.name}”？`)) await uplinkStore.removeUplink(item.id) }
onMounted(async () => { if (!network.status) await network.load(); await uplinkStore.load() })
</script>

<template>
  <section>
    <div class="section-heading"><div><h2>WAN 与 PPPoE</h2><p>密码只写入加密 SecretStore；配置应用、检查与回滚仍由 ChangeSet 统一控制。</p></div><NButton type="primary" @click="open()">新增 WAN</NButton></div>
    <NAlert v-if="error" type="error" :title="error" />
    <div class="segment-grid">
      <NCard v-for="item in uplinks" :key="item.id" size="small">
        <template #header><div class="card-title"><strong>{{ item.name }}</strong><NTag :type="item.enabled ? 'success' : 'default'">{{ item.type.toUpperCase() }}</NTag></div></template>
        <dl><div><dt>父接口</dt><dd>{{ item.interfaceId }}<span v-if="item.vlanId"> · VLAN {{ item.vlanId }}</span></dd></div><div><dt>MTU / MRU</dt><dd>{{ item.mtu }} / {{ item.mru }}</dd></div><div><dt>健康目标</dt><dd>{{ item.healthTarget }}</dd></div><div><dt>凭据</dt><dd>{{ item.passwordConfigured ? '已加密配置' : '不需要' }}</dd></div></dl>
        <div class="actions"><NButton size="small" @click="open(item)">编辑</NButton><NButton size="small" type="error" ghost @click="remove(item)">删除</NButton></div>
      </NCard>
    </div>
    <p v-if="!loading && uplinks.length === 0" class="empty">尚未配置显式 uplink；先将物理接口设为 WAN。</p>
  </section>

  <NModal v-model:show="visible"><NCard class="segment-editor" :title="creating ? '新增 WAN' : `编辑 ${form.name}`" closable @close="visible = false">
    <form class="segment-form" @submit.prevent="save">
      <div class="field-grid">
        <label>标识<input v-model.trim="form.id" required :disabled="!creating" pattern="[a-z0-9][a-z0-9-]{0,31}" /></label><label>名称<input v-model.trim="form.name" required /></label>
        <label>类型<select v-model="form.type"><option value="ethernet">Ethernet</option><option value="pppoe">PPPoE</option></select></label>
        <label>父接口<select v-model="form.interfaceId" required><option v-for="item in wanInterfaces" :key="item.managed!.id" :value="item.managed!.id">{{ item.managed!.displayName }} · {{ item.ifname }}</option></select></label>
        <label>VLAN ID<input v-model.number="form.vlanId" type="number" min="0" max="4094" /></label><label>健康探针目标<input v-model.trim="form.healthTarget" required /></label>
        <template v-if="form.type === 'pppoe'"><label>用户名<input v-model.trim="form.username" required autocomplete="off" /></label><label>密码<input v-model="form.password" type="password" :required="creating" autocomplete="new-password" /></label><label>Service name<input v-model.trim="form.serviceName" /></label><label>MTU<input v-model.number="form.mtu" type="number" min="576" max="1492" /></label><label>MRU<input v-model.number="form.mru" type="number" min="576" max="1492" /></label></template>
        <label>静态 DNS<input v-model="dnsText" placeholder="1.1.1.1, 8.8.8.8" /></label>
      </div>
      <label class="checkbox"><input v-model="form.usePeerDns" type="checkbox" />使用运营商 DNS</label><label class="checkbox"><input v-model="form.enabled" type="checkbox" />启用 uplink</label>
      <p class="ownership-note">编辑时密码留空会保留原密文，API 不会回传密码。</p>
      <div class="actions"><NButton @click="visible = false">取消</NButton><NButton attr-type="submit" type="primary">保存草稿</NButton></div>
    </form>
  </NCard></NModal>
</template>
