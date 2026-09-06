<script setup lang="ts">
import { reactive, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { NButton, NCard, NModal, NTag } from 'naive-ui'
import { useNetworkStore } from '../stores/network'
import type { WireGuardPeerRequest, WireGuardTunnel, WireGuardTunnelRequest, ZoneID } from '../types'
import { cloneModel } from '../utils/clone'

const network = useNetworkStore()
const { wireGuardTunnels, submitting } = storeToRefs(network)
const visible = ref(false)
const creating = ref(false)
const addressText = ref('')
const form = reactive<WireGuardTunnelRequest>({ id: '', name: '', mode: 'remote_access', interfaceName: 'wg-rf0', addresses: [], listenPort: 51820, allowedZones: [], peers: [] })

function open(tunnel?: WireGuardTunnel): void {
  const source: WireGuardTunnelRequest = tunnel ? {
    id: tunnel.id, name: tunnel.name, mode: tunnel.mode, interfaceName: tunnel.interfaceName,
    addresses: [...tunnel.addresses], listenPort: tunnel.listenPort, allowedZones: [...tunnel.allowedZones],
    peers: tunnel.peers.map(({ presharedKeyConfigured: _, ...peer }) => ({ ...peer, allowedIps: [...peer.allowedIps] })),
  } : { id: '', name: '', mode: 'remote_access', interfaceName: `wg-rf${wireGuardTunnels.value.length}`, addresses: ['10.99.0.1/24'], listenPort: 51820, allowedZones: [], peers: [] }
  Object.assign(form, source)
  form.addresses = [...source.addresses]
  form.allowedZones = [...source.allowedZones]
  form.peers = source.peers.map((peer) => ({ ...peer }))
  addressText.value = form.addresses.join(', ')
  creating.value = !tunnel
  visible.value = true
}

function addPeer(): void { form.peers.push({ id: '', name: '', publicKey: '', allowedIps: [], persistentKeepalive: 25 }) }
function toggleZone(zone: ZoneID, checked: boolean): void { form.allowedZones = checked ? [...new Set([...form.allowedZones, zone])] : form.allowedZones.filter((item) => item !== zone) }
function allowedIPs(peer: WireGuardPeerRequest): string { return peer.allowedIps.join(', ') }
function setAllowedIPs(peer: WireGuardPeerRequest, value: string): void { peer.allowedIps = value.split(',').map((item) => item.trim()).filter(Boolean) }
async function save(): Promise<void> {
  form.addresses = addressText.value.split(',').map((item) => item.trim()).filter(Boolean)
  try { await network.saveWireGuard(cloneModel(form), creating.value); visible.value = false } catch { /* shell displays validation */ }
}
</script>

<template>
  <section>
    <div class="section-heading"><div><h2>WireGuard 隧道</h2><p>远程接入与站点互联共享加密 SecretStore，API 只返回配置状态。</p></div><NButton type="primary" @click="open()">新增隧道</NButton></div>
    <div class="segment-grid">
      <NCard v-for="tunnel in wireGuardTunnels" :key="tunnel.id" class="segment-card" size="small">
        <template #header><div class="card-title"><strong>{{ tunnel.name }}</strong><NTag size="small">{{ tunnel.mode === 'remote_access' ? '远程接入' : '站点互联' }}</NTag></div></template>
        <dl><div><dt>接口</dt><dd>{{ tunnel.interfaceName }}</dd></div><div><dt>监听</dt><dd>UDP {{ tunnel.listenPort }}</dd></div><div><dt>地址</dt><dd>{{ tunnel.addresses.join(', ') }}</dd></div><div><dt>对端</dt><dd>{{ tunnel.peers.length }}</dd></div></dl>
        <div class="chips"><span v-if="tunnel.privateKeyConfigured">私钥已配置</span><span v-for="zone in tunnel.allowedZones" :key="zone">可访问 {{ zone }}</span></div>
        <div class="actions"><NButton size="small" @click="open(tunnel)">编辑</NButton><NButton size="small" type="error" ghost @click="network.removeWireGuard(tunnel)">删除</NButton></div>
      </NCard>
    </div>
  </section>

  <NModal v-model:show="visible"><NCard class="segment-editor" :title="creating ? '新增 WireGuard 隧道' : `编辑 ${form.name}`" closable @close="visible = false">
    <form class="segment-form" @submit.prevent="save">
      <div class="field-grid">
        <label>标识<input v-model.trim="form.id" required :disabled="!creating" /></label><label>名称<input v-model.trim="form.name" required /></label>
        <label>模式<select v-model="form.mode"><option value="remote_access">远程接入</option><option value="site_to_site">站点互联</option></select></label><label>接口名<input v-model.trim="form.interfaceName" required maxlength="15" /></label>
        <label>监听 UDP 端口<input v-model.number="form.listenPort" type="number" min="1" max="65535" required /></label><label>隧道地址<input v-model="addressText" required placeholder="10.99.0.1/24" /></label>
        <label>私钥（留空自动生成或保留）<input v-model="form.privateKey" type="password" autocomplete="off" /></label>
      </div>
      <fieldset><legend>允许访问的内部 Zone</legend><label v-for="zone in (['lan', 'guest', 'docker'] as ZoneID[])" :key="zone" class="checkbox"><input type="checkbox" :checked="form.allowedZones.includes(zone)" @change="toggleZone(zone, ($event.target as HTMLInputElement).checked)" />{{ zone }}</label></fieldset>
      <div class="attachment-heading"><h3>对端</h3><NButton size="small" @click="addPeer">添加对端</NButton></div>
      <div v-for="(peer, index) in form.peers" :key="index" class="peer-editor">
        <div class="field-grid"><label>标识<input v-model.trim="peer.id" required /></label><label>名称<input v-model.trim="peer.name" required /></label><label>公钥<input v-model.trim="peer.publicKey" required /></label><label>AllowedIPs<input :value="allowedIPs(peer)" required @input="setAllowedIPs(peer, ($event.target as HTMLInputElement).value)" /></label><label>Endpoint<input v-model.trim="peer.endpoint" /></label><label>Keepalive<input v-model.number="peer.persistentKeepalive" type="number" min="0" max="65535" /></label><label>PSK（留空保留）<input v-model="peer.presharedKey" type="password" autocomplete="off" /></label></div>
        <NButton type="error" quaternary size="small" @click="form.peers.splice(index, 1)">移除对端</NButton>
      </div>
      <p class="ownership-note">默认不允许访问任何内部 Zone。AllowedIPs 与授权 Zone 会在服务端交叉校验。</p>
      <div class="actions"><NButton @click="visible = false">取消</NButton><NButton attr-type="submit" type="primary" :loading="submitting">保存草稿</NButton></div>
    </form>
  </NCard></NModal>
</template>
