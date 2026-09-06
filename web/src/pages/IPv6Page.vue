<script setup lang="ts">
import { reactive, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { NButton, NCard } from 'naive-ui'
import { useNetworkStore } from '../stores/network'
import type { IPv6Config } from '../types'
import { cloneModel } from '../utils/clone'

const network = useNetworkStore()
const { ipv6, segments, submitting } = storeToRefs(network)
const form = reactive<IPv6Config>(cloneModel(ipv6.value))
watch(ipv6, (value) => Object.assign(form, cloneModel(value)))
function segmentConfig(id: string) {
  let config = form.segments.find((item) => item.segmentId === id)
  if (!config) { config = { segmentId: id, mode: 'disabled', subnetId: form.segments.length, addressMode: 'slaac', rdnss: [] }; form.segments.push(config) }
  return config
}
function save(): void { void network.saveIPv6(cloneModel(form)) }
</script>

<template>
  <NCard title="WAN IPv6">
    <div class="field-grid"><label>模式<select v-model="form.wan.mode"><option value="disabled">关闭</option><option value="dhcpv6_pd">DHCPv6-PD</option><option value="static">静态前缀</option></select></label><label v-if="form.wan.mode === 'dhcpv6_pd'">Prefix hint<input v-model.trim="form.wan.prefixHint" placeholder="2001:db8::/56" /></label><label v-if="form.wan.mode === 'static'">静态前缀<input v-model.trim="form.wan.staticPrefix" required placeholder="2001:db8::1/64" /></label></div>
  </NCard>
  <section><div class="section-heading"><div><h2>网段 RA / DHCPv6</h2><p>每个委派网段使用稳定且唯一的 subnet ID；不生成 NAT66。</p></div></div>
    <NCard v-for="segment in segments" :key="segment.id" :title="segment.name" size="small" class="ipv6-segment">
      <div class="field-grid"><label>模式<select v-model="segmentConfig(segment.id).mode"><option value="disabled">关闭</option><option value="delegated">委派 /64</option><option value="static">静态 /64</option></select></label><label>地址分配<select v-model="segmentConfig(segment.id).addressMode"><option value="slaac">SLAAC</option><option value="stateless_dhcpv6">无状态 DHCPv6</option><option value="stateful_dhcpv6">有状态 DHCPv6</option></select></label><label v-if="segmentConfig(segment.id).mode === 'delegated'">Subnet ID<input v-model.number="segmentConfig(segment.id).subnetId" type="number" min="0" max="65535" /></label><label v-if="segmentConfig(segment.id).mode === 'static'">静态 /64<input v-model.trim="segmentConfig(segment.id).staticPrefix" /></label></div>
    </NCard>
    <div class="actions"><NButton type="primary" :loading="submitting" @click="save">保存 IPv6 草稿</NButton></div>
  </section>
</template>
